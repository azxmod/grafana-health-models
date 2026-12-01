// Command schema writes the JSON Schema of the resource type catalog files
// (plugin/schemas/resourcetypes-v1.json), from the types of the resourcetypes package. Run from plugin/: go run
// ./pkg/engine/healthmodels/resourcetypes/cmd/schema (mage does it before building, check.sh checks it is current).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/invopop/jsonschema"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

const schemaID = "https://healthmodels.azxmod.github.io/v1/resourcetypes.schema.json"

func main() {
	out := flag.String("o", "schemas/resourcetypes-v1.json", "the schema file")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "schema:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	data, err := generate()
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(out); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, data, 0o644)
}

func generate() ([]byte, error) {
	r := &jsonschema.Reflector{FieldNameTag: "yaml", DoNotReference: true}
	s := r.Reflect(&resourcetypes.Catalog{})
	s.ID = schemaID
	s.Title = "AzX Health Models resource type catalog"
	s.Description = "Names and icons for resource types, shown on the graph's cards."

	prop := func(path ...string) *jsonschema.Schema {
		cur := s
		for _, p := range path {
			if p == "[]" {
				cur = cur.Items
				continue
			}
			cur, _ = cur.Properties.Get(p)
		}
		return cur
	}
	prop("apiVersion").Const = resourcetypes.APIVersion
	prop("kind").Const = resourcetypes.Kind
	one := uint64(1)
	prop("name").MinLength = &one
	prop("types", "[]", "type").MinLength = &one
	prop("types", "[]", "name").MinLength = &one
	icon := prop("types", "[]", "icon")
	for _, i := range resourcetypes.Icons {
		icon.Enum = append(icon.Enum, i)
	}
	icon.Description = "A Grafana icon name the graph panel draws inline; empty: the card keeps the kind's icon."
	prop("types", "[]", "type").Description = "The type as its provider names it (Microsoft.Web/sites, AWS::Lambda::Function), compared ignoring case."
	prop("types", "[]", "name").Description = "What the cards call the type."
	prop("name").Description = "The catalog (azure, aws, gcp or custom); every type must have that catalog's shape."
	for _, n := range resourcetypes.Names {
		prop("name").Enum = append(prop("name").Enum, n)
	}
	prop("types", "[]", "hidden").Description = "Hide a shipped type: it gets the fallback name and no icon. Only type is needed."

	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
