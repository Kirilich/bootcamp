package validator

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"redfish-verifier/internal/client"
	"redfish-verifier/internal/csdl"
)

// Status represents the result of a validation check
type Status string

const (
	Pass Status = "PASS"
	Fail Status = "FAIL"
	Warn Status = "WARN"
)

// Finding represents a single validation result for a specific URI
type Finding struct {
	URI     string
	Status  Status
	Message string
}

// Result accumulates all findings from the crawl
type Result struct {
	Findings []Finding
}

// add appends a new finding to the result
func (r *Result) add(uri string, s Status, format string, args ...interface{}) {
	r.Findings = append(r.Findings, Finding{
		URI:     uri,
		Status:  s,
		Message: fmt.Sprintf(format, args...),
	})
}

// Summary returns counts of findings by status
func (r *Result) Summary() (pass, fail, warn int) {
	for _, f := range r.Findings {
		switch f.Status {
		case Pass:
			pass++
		case Fail:
			fail++
		case Warn:
			warn++
		}
	}
	return
}

// Crawler performs a breadth-first crawl of a Redfish service,
// validating each resource against its CSDL schema.
type Crawler struct {
	reg     *csdl.Registry   // CSDL schema registry
	c       *client.Client   // HTTP client with auth
	visited map[string]bool  // tracks visited URIs
	result  *Result          // accumulates validation findings
	verbose bool             // whether to include PASS findings
}

// New creates a new Crawler instance
func New(reg *csdl.Registry, c *client.Client, verbose bool) *Crawler {
	return &Crawler{
		reg:     reg,
		c:       c,
		visited: map[string]bool{},
		result:  &Result{},
		verbose: verbose,
	}
}

// Run starts a breadth-first crawl of the service beginning at startPath
// and returns the accumulated Result.
func (cr *Crawler) Run(startPath string) *Result {
	queue := []string{startPath}
	for len(queue) > 0 {
		uri := queue[0]
		queue = queue[1:]

		if cr.visited[uri] {
			continue
		}
		cr.visited[uri] = true

		links := cr.visitOne(uri)
		for _, l := range links {
			if !cr.visited[l] {
				queue = append(queue, l)
			}
		}
	}
	return cr.result
}

// visitOne fetches and validates a single URI, returning discovered links
func (cr *Crawler) visitOne(uri string) []string {
	// 1. HTTP request
	status, body, err := cr.c.Get(uri)
	if err != nil {
		cr.result.add(uri, Fail, "transport error: %v", err)
		return nil
	}
	if status != 200 {
		cr.result.add(uri, Fail, "HTTP %d", status)
		return nil
	}

	// 2. Parse JSON
	var obj map[string]interface{}
	if err := json.Unmarshal(body, &obj); err != nil {
		cr.result.add(uri, Fail, "invalid JSON: %v", err)
		return nil
	}

	// 3. Validate against CSDL schema (separate checks for required fields and types)
	cr.validateAgainstSchema(uri, obj)

	// 4. Extract links for further crawling
	return cr.extractLinks(obj)
}

// validateAgainstSchema validates the resource against its CSDL schema.
// It performs separate checks:
//   - Required fields are present (FAIL if missing)
//   - Field types match the schema (FAIL if type mismatch)
func (cr *Crawler) validateAgainstSchema(uri string, obj map[string]interface{}) {
	// Get @odata.type
	odataType, _ := obj["@odata.type"].(string)
	if odataType == "" {
		cr.result.add(uri, Warn, "no @odata.type present, skipping schema validation")
		return
	}

	// Resolve the type
	fqn := strings.TrimPrefix(odataType, "#")
	td := cr.reg.Resolve(fqn)
	if td == nil {
		cr.result.add(uri, Warn, "schema type not found in loaded CSDL: %s", fqn)
		return
	}

	// Get all properties (including inherited)
	props := cr.reg.AllProperties(fqn)
	
	// Separate counters for different check types
	requiredOK := true
	typeOK := true
	var requiredFailures []string
	var typeFailures []string

	for _, p := range props {
		val, present := obj[p.Name]

		// 1. Check required fields separately
		if !present && p.Required {
			requiredOK = false
			requiredFailures = append(requiredFailures, fmt.Sprintf("%q", p.Name))
			continue
		}

		// Skip type check if field is not present
		if !present {
			continue
		}

		// 2. Check type separately
		if !cr.isTypeValid(p, val) {
			typeOK = false
			typeFailures = append(typeFailures, fmt.Sprintf("%q (expected %s, got %s)", 
				p.Name, p.TypeName, jsonKind(val)))
		}
	}

	// Report required fields check
	if requiredOK {
		cr.result.add(uri, Pass, "all required fields present for %s", fqn)
	} else {
		cr.result.add(uri, Fail, "required fields missing for %s: %s", fqn, strings.Join(requiredFailures, ", "))
	}

	// Report types check
	if typeOK {
		cr.result.add(uri, Pass, "all field types match schema for %s", fqn)
	} else {
		cr.result.add(uri, Fail, "type mismatches for %s: %s", fqn, strings.Join(typeFailures, ", "))
	}
}

// isTypeValid checks if a property's value matches its schema type
func (cr *Crawler) isTypeValid(p csdl.PropertyDef, raw interface{}) bool {
	// Null values are only valid if nullable
	if raw == nil {
		return p.Nullable
	}

	// Check collections
	if p.IsCollection {
		arr, ok := raw.([]interface{})
		if !ok {
			return false
		}
		for _, elem := range arr {
			if !cr.isScalarOrRefValid(p, elem) {
				return false
			}
		}
		return true
	}

	// Check scalar values or references
	return cr.isScalarOrRefValid(p, raw)
}

// isScalarOrRefValid checks if a non-collection value matches its schema type
func (cr *Crawler) isScalarOrRefValid(p csdl.PropertyDef, v interface{}) bool {
	// Navigation property - should be an object with @odata.id
	if p.IsNavigation {
		m, ok := v.(map[string]interface{})
		if !ok {
			return false
		}
		_, hasODataID := m["@odata.id"]
		return hasODataID
	}

	// Edm primitive types
	if strings.HasPrefix(p.TypeName, "Edm.") {
		ok, _ := edmTypeMatches(p.TypeName, v)
		return ok
	}

	// Resolve the type for enum or complex
	td := cr.reg.Resolve(p.TypeName)
	if td == nil {
		// Type not loaded - can't validate, assume valid
		return true
	}

	// Enum type - check value is a valid member
	if td.Kind == csdl.KindEnum {
		s, ok := v.(string)
		if !ok {
			return false
		}
		for _, ev := range td.EnumValues {
			if ev == s {
				return true
			}
		}
		return false
	}

	// Complex/Entity - just check it's an object
	if td.Kind == csdl.KindComplex || td.Kind == csdl.KindEntity {
		_, ok := v.(map[string]interface{})
		return ok
	}

	return true
}

// edmTypeMatches reports whether v's JSON-decoded Go type is compatible with
// the given Edm primitive type name.
func edmTypeMatches(edmType string, v interface{}) (ok bool, expected string) {
	switch edmType {
	case "Edm.String", "Edm.Guid", "Edm.Duration", "Edm.DateTimeOffset",
		"Edm.TimeOfDay", "Edm.Date":
		_, ok := v.(string)
		return ok, "a string"
	case "Edm.Boolean":
		_, ok := v.(bool)
		return ok, "a boolean"
	case "Edm.Int16", "Edm.Int32", "Edm.Int64", "Edm.SByte", "Edm.Byte",
		"Edm.Decimal", "Edm.Double", "Edm.Single":
		_, ok := v.(float64)
		return ok, "a number"
	default:
		// Unrecognized Edm type - don't fail
		return true, ""
	}
}

// jsonKind returns a human-readable description of a JSON value's type
func jsonKind(v interface{}) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case []interface{}:
		return "array"
	case map[string]interface{}:
		return "object"
	default:
		return fmt.Sprintf("%T", v)
	}
}

// extractLinks walks a decoded JSON object looking for "@odata.id"
// references and returns the set of URIs found.
func (cr *Crawler) extractLinks(obj map[string]interface{}) []string {
	var links []string
	var walk func(v interface{})

	walk = func(v interface{}) {
		switch val := v.(type) {
		case map[string]interface{}:
			if id, ok := val["@odata.id"].(string); ok {
				links = append(links, id)
				return
			}
			for _, sub := range val {
				walk(sub)
			}
		case []interface{}:
			for _, sub := range val {
				walk(sub)
			}
		}
	}

	for k, v := range obj {
		if k == "@odata.id" {
			continue
		}
		walk(v)
	}

	sort.Strings(links)
	return links
}