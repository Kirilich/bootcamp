package csdl

import "strings"

// Resolve looks up a type by its fully-qualified name, e.g.
// "Storage.v1_11_1.Storage" or "Resource.Status". It strips a leading '#' so
// callers can pass values straight out of an @odata.type field.
func (reg *Registry) Resolve(qualified string) *TypeDef {
	qualified = strings.TrimPrefix(qualified, "#")
	if td, ok := reg.Types[qualified]; ok {
		return td
	}
	return nil
}

// AllProperties walks the BaseType chain of fqn and returns the union of all
// properties found, with a type's own properties taking precedence over
// those inherited from a base type of the same name.
func (reg *Registry) AllProperties(fqn string) []PropertyDef {
	seen := map[string]bool{}
	var out []PropertyDef
	visited := map[string]bool{}

	var walk func(string)
	walk = func(name string) {
		if name == "" || visited[name] {
			return
		}
		visited[name] = true
		td := reg.Resolve(name)
		if td == nil {
			return
		}
		for _, p := range td.Properties {
			if !seen[p.Name] {
				seen[p.Name] = true
				out = append(out, p)
			}
		}
		walk(td.BaseType)
	}
	walk(fqn)
	return out
}
