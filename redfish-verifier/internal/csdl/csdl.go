package csdl

import (
	"encoding/xml"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ---- Raw XML structures matching the OData CSDL layout used by DMTF
// ---- Redfish/Swordfish schemas. We deliberately don't pin the "edm"/"edmx"
// ---- XML namespaces in the struct tags: encoding/xml matches by local name
// ---- when no namespace is given in the tag, which keeps this tolerant of
// ---- minor namespace-prefix differences between schema bundles.

type edmxXML struct {
	DataServices struct {
		Schemas []schemaXML `xml:"Schema"`
	} `xml:"DataServices"`
}

type schemaXML struct {
	Namespace    string    `xml:"Namespace,attr"`
	EntityTypes  []typeXML `xml:"EntityType"`
	ComplexTypes []typeXML `xml:"ComplexType"`
	EnumTypes    []enumXML `xml:"EnumType"`
}

type typeXML struct {
	Name          string    `xml:"Name,attr"`
	BaseType      string    `xml:"BaseType,attr"`
	Properties    []propXML `xml:"Property"`
	NavProperties []propXML `xml:"NavigationProperty"`
}

type propXML struct {
	Name        string   `xml:"Name,attr"`
	Type        string   `xml:"Type,attr"`
	Nullable    string   `xml:"Nullable,attr"`
	Annotations []annXML `xml:"Annotation"`
}

type annXML struct {
	Term string `xml:"Term,attr"`
}

type enumXML struct {
	Name    string          `xml:"Name,attr"`
	Members []enumMemberXML `xml:"Member"`
}

type enumMemberXML struct {
	Name string `xml:"Name,attr"`
}

// ---- Public, resolved model ----

type Kind int

const (
	KindEntity Kind = iota
	KindComplex
	KindEnum
)

type TypeDef struct {
	Namespace  string
	Name       string
	BaseType   string // fully-qualified, may be empty
	Kind       Kind
	Properties []PropertyDef
	EnumValues []string
}

func (t *TypeDef) FQN() string { return t.Namespace + "." + t.Name }

type PropertyDef struct {
	Name         string
	TypeName     string // raw Type= attribute, with Collection(...) stripped
	IsCollection bool
	IsNavigation bool
	Required     bool
	Nullable     bool
}

// Registry holds every type loaded from a directory of CSDL XML files, keyed
// by fully-qualified name ("Namespace.TypeName").
type Registry struct {
	Types      map[string]*TypeDef
	Namespaces map[string]bool
}

// Load walks dir recursively, parses every *.xml file it finds as CSDL, and
// merges all discovered types into a single Registry. Parse errors on
// individual files are collected and returned, but do not stop the walk.
func Load(dir string) (*Registry, []error) {
	reg := &Registry{
		Types:      map[string]*TypeDef{},
		Namespaces: map[string]bool{},
	}
	var errs []error

	var files []string
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries, keep walking
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".xml") {
			files = append(files, path)
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, fmt.Errorf("walking %s: %w", dir, walkErr))
	}

	var parsed []schemaXML
	for _, f := range files {
		schemas, err := parseFile(f)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f, err))
			continue
		}
		for _, s := range schemas {
			if s.Namespace == "" {
				continue
			}
			reg.Namespaces[s.Namespace] = true
			parsed = append(parsed, s)
		}
	}

	for _, s := range parsed {
		for _, et := range s.EntityTypes {
			reg.addType(s.Namespace, et, KindEntity)
		}
		for _, ct := range s.ComplexTypes {
			reg.addType(s.Namespace, ct, KindComplex)
		}
		for _, en := range s.EnumTypes {
			td := &TypeDef{Namespace: s.Namespace, Name: en.Name, Kind: KindEnum}
			for _, m := range en.Members {
				td.EnumValues = append(td.EnumValues, m.Name)
			}
			reg.Types[td.FQN()] = td
		}
	}

	return reg, errs
}

func (reg *Registry) addType(namespace string, t typeXML, kind Kind) {
	td := &TypeDef{
		Namespace: namespace,
		Name:      t.Name,
		Kind:      kind,
		BaseType:  t.BaseType,
	}
	for _, p := range t.Properties {
		td.Properties = append(td.Properties, buildPropertyDef(p, false))
	}
	for _, p := range t.NavProperties {
		td.Properties = append(td.Properties, buildPropertyDef(p, true))
	}
	reg.Types[td.FQN()] = td
}

func buildPropertyDef(p propXML, isNav bool) PropertyDef {
	pd := PropertyDef{Name: p.Name, TypeName: p.Type, IsNavigation: isNav}
	if strings.HasPrefix(p.Type, "Collection(") {
		pd.IsCollection = true
		pd.TypeName = strings.TrimSuffix(strings.TrimPrefix(p.Type, "Collection("), ")")
	}
	pd.Nullable = p.Nullable != "false"
	for _, a := range p.Annotations {
		if a.Term == "Redfish.Required" {
			pd.Required = true
		}
	}
	return pd
}

func parseFile(path string) ([]schemaXML, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var doc edmxXML
	dec := xml.NewDecoder(f)
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc.DataServices.Schemas, nil
}
