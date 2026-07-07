package csdl

import (
	"os"
	"path/filepath"
	"testing"
)

// writeSchema writes a minimal CSDL file into dir and returns its path.
func writeSchema(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture %s: %v", path, err)
	}
	return path
}

const baseSchemaXML = `<?xml version="1.0" encoding="UTF-8"?>
<edmx:Edmx xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx" Version="4.0">
  <edmx:DataServices>
    <Schema xmlns="http://docs.oasis-open.org/odata/ns/edm" Namespace="Widget">
      <EntityType Name="Widget" Abstract="true">
        <Property Name="Id" Type="Edm.String">
          <Annotation Term="Redfish.Required"/>
        </Property>
        <Property Name="Name" Type="Edm.String"/>
      </EntityType>
    </Schema>
  </edmx:DataServices>
</edmx:Edmx>`

const versionedSchemaXML = `<?xml version="1.0" encoding="UTF-8"?>
<edmx:Edmx xmlns:edmx="http://docs.oasis-open.org/odata/ns/edmx" Version="4.0">
  <edmx:DataServices>
    <Schema xmlns="http://docs.oasis-open.org/odata/ns/edm" Namespace="Widget.v1_0_0">
      <EntityType Name="Widget" BaseType="Widget.Widget">
        <Property Name="Count" Type="Edm.Int64"/>
        <Property Name="State" Type="Widget.v1_0_0.WidgetState">
          <Annotation Term="Redfish.Required"/>
        </Property>
        <Property Name="Tags" Type="Collection(Edm.String)"/>
        <NavigationProperty Name="Related" Type="Widget.v1_0_0.Widget"/>
      </EntityType>
      <EnumType Name="WidgetState">
        <Member Name="Enabled"/>
        <Member Name="Disabled"/>
      </EnumType>
    </Schema>
  </edmx:DataServices>
</edmx:Edmx>`

func TestLoad_ParsesTypesAndEnums(t *testing.T) {
	dir := t.TempDir()
	writeSchema(t, dir, "Widget_base.xml", baseSchemaXML)
	writeSchema(t, dir, "Widget_v1.xml", versionedSchemaXML)

	reg, errs := Load(dir)
	if len(errs) != 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}

	if _, ok := reg.Namespaces["Widget"]; !ok {
		t.Error("expected namespace \"Widget\" to be registered")
	}
	if _, ok := reg.Namespaces["Widget.v1_0_0"]; !ok {
		t.Error("expected namespace \"Widget.v1_0_0\" to be registered")
	}

	td := reg.Resolve("Widget.v1_0_0.Widget")
	if td == nil {
		t.Fatal("expected to resolve Widget.v1_0_0.Widget")
	}
	if td.BaseType != "Widget.Widget" {
		t.Errorf("BaseType = %q, want %q", td.BaseType, "Widget.Widget")
	}

	enum := reg.Resolve("Widget.v1_0_0.WidgetState")
	if enum == nil || enum.Kind != KindEnum {
		t.Fatal("expected to resolve WidgetState as an enum")
	}
	if len(enum.EnumValues) != 2 || enum.EnumValues[0] != "Enabled" || enum.EnumValues[1] != "Disabled" {
		t.Errorf("EnumValues = %v, want [Enabled Disabled]", enum.EnumValues)
	}
}

func TestResolve_StripsLeadingHash(t *testing.T) {
	dir := t.TempDir()
	writeSchema(t, dir, "Widget_base.xml", baseSchemaXML)

	reg, _ := Load(dir)
	if reg.Resolve("#Widget.Widget") == nil {
		t.Error("Resolve should strip a leading '#' as seen in @odata.type values")
	}
	if reg.Resolve("Nonexistent.Type") != nil {
		t.Error("Resolve should return nil for a type that isn't loaded")
	}
}

func TestAllProperties_MergesBaseChainWithoutDuplicates(t *testing.T) {
	dir := t.TempDir()
	writeSchema(t, dir, "Widget_base.xml", baseSchemaXML)
	writeSchema(t, dir, "Widget_v1.xml", versionedSchemaXML)

	reg, _ := Load(dir)
	props := reg.AllProperties("Widget.v1_0_0.Widget")

	byName := map[string]PropertyDef{}
	for _, p := range props {
		if _, dup := byName[p.Name]; dup {
			t.Errorf("property %q appeared more than once in AllProperties", p.Name)
		}
		byName[p.Name] = p
	}

	for _, want := range []string{"Id", "Name", "Count", "State", "Tags", "Related"} {
		if _, ok := byName[want]; !ok {
			t.Errorf("expected AllProperties to include %q (inherited or own)", want)
		}
	}

	if !byName["Id"].Required {
		t.Error("Id should be Required (inherited from base Widget.Widget)")
	}
	if !byName["State"].Required {
		t.Error("State should be Required (declared on Widget.v1_0_0.Widget)")
	}
	if byName["Name"].Required {
		t.Error("Name should not be Required")
	}

	if !byName["Tags"].IsCollection {
		t.Error("Tags should be marked IsCollection")
	}
	if byName["Tags"].TypeName != "Edm.String" {
		t.Errorf("Tags.TypeName = %q, want %q (Collection(...) stripped)", byName["Tags"].TypeName, "Edm.String")
	}

	if !byName["Related"].IsNavigation {
		t.Error("Related should be marked IsNavigation (declared as NavigationProperty)")
	}
	if byName["Id"].IsNavigation {
		t.Error("Id should not be marked IsNavigation")
	}
}

func TestLoad_ToleratesUnreadableAndNonXMLFiles(t *testing.T) {
	dir := t.TempDir()
	writeSchema(t, dir, "Widget_base.xml", baseSchemaXML)
	writeSchema(t, dir, "notes.txt", "this is not XML and should just be ignored")
	writeSchema(t, dir, "broken.xml", "<edmx:Edmx><this is not well formed")

	reg, errs := Load(dir)
	if len(errs) == 0 {
		t.Error("expected a parse error to be reported for broken.xml")
	}
	// The valid schema should still have loaded despite the broken sibling file.
	if reg.Resolve("Widget.Widget") == nil {
		t.Error("expected Widget.Widget to still be loaded despite an unrelated broken file")
	}
}
