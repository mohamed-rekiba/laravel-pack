package config

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type schemaNode struct {
	Properties map[string]schemaNode `json:"properties"`
}

// The schema and Config must name the same fields, or an editor accepts a
// config that Parse rejects.
func TestSchemaNamesTheFieldsOfConfig(t *testing.T) {
	raw, err := os.ReadFile("../../laravel-pack.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema schemaNode
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	compareFields(t, "", reflect.TypeFor[Config](), schema)
}

func compareFields(t *testing.T, at string, typ reflect.Type, schema schemaNode) {
	t.Helper()
	var names []string
	for field := range typ.Fields() {
		if !field.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		names = append(names, name)
		property, ok := schema.Properties[name]
		if !ok {
			t.Errorf("the schema has no %s%s", at, name)
			continue
		}
		inner := field.Type
		if inner.Kind() == reflect.Pointer {
			inner = inner.Elem()
		}
		// A type with its own JSON form, such as Env, is checked by its tests.
		if inner.Kind() == reflect.Struct && !reflect.PointerTo(inner).Implements(reflect.TypeFor[json.Unmarshaler]()) {
			compareFields(t, at+name+".", inner, property)
		}
	}
	for name := range schema.Properties {
		if !slices.Contains(names, name) {
			t.Errorf("Config has no %s%s, but the schema has it", at, name)
		}
	}
}

// The full example in the docs is testdata/full.json, which pre-commit checks
// against the schema. Here it must parse, and match the docs.
func TestTheFullExampleParses(t *testing.T) {
	example, err := os.ReadFile("testdata/full.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(example); err != nil {
		t.Fatal(err)
	}

	doc, err := os.ReadFile("../../docs/guide/configuration.md")
	if err != nil {
		t.Fatal(err)
	}
	// A checkout on Windows can end each line with CRLF.
	doc = bytes.ReplaceAll(doc, []byte("\r\n"), []byte("\n"))
	example = bytes.ReplaceAll(example, []byte("\r\n"), []byte("\n"))
	_, full, found := bytes.Cut(doc, []byte("## A full example\n"))
	if !found {
		t.Fatal(`docs/guide/configuration.md has no "A full example" section`)
	}
	_, block, _ := bytes.Cut(full, []byte("```json\n"))
	block, _, _ = bytes.Cut(block, []byte("```"))
	if !bytes.Equal(block, example) {
		t.Error("the full example in docs/guide/configuration.md differs from testdata/full.json")
	}
}
