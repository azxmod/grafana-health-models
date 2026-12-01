// Command schema writes the JSON Schema of the settings files (plugin/schemas/settings-v1.json), from the types of the
// settingsfile package (File and its parts) and their vocabulary. Run from plugin/: go run
// ./pkg/engine/settingsfile/cmd/schema (mage does it before building, check.sh checks it is current).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/invopop/jsonschema"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

const schemaID = "https://healthmodels.azxmod.github.io/v1/settings.schema.json"

func main() {
	out := flag.String("o", "schemas/settings-v1.json", "the schema file")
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
	r := &jsonschema.Reflector{FieldNameTag: "yaml", DoNotReference: true, ExpandedStruct: true, AllowAdditionalProperties: false}
	s := r.Reflect(&settingsfile.File{})
	s.ID = schemaID
	s.Title = "AzX Health Models settings file"
	s.Description = "Teams' and models' settings as code: applied on start and when a file changes. A field set here is read-only on the pages."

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
	enum := func(p *jsonschema.Schema, values []string) {
		for _, v := range values {
			p.Enum = append(p.Enum, v)
		}
	}
	// The entities are the word all or a list of names
	entities := func(p *jsonschema.Schema) {
		desc := p.Description
		*p = jsonschema.Schema{Description: desc, OneOf: []*jsonschema.Schema{
			{Const: "all"},
			{Type: "array", MinItems: ptr(uint64(1)), Items: &jsonschema.Schema{Type: "string", MinLength: ptr(uint64(1))}},
		}}
	}
	// A mention's model is its name or an object with the narrowing fields
	mentionModel := func(p *jsonschema.Schema) {
		obj := *p
		if src, ok := obj.Properties.Get("source"); ok {
			enum(src, settingsfile.Sources)
		}
		*p = jsonschema.Schema{OneOf: []*jsonschema.Schema{{Type: "string", MinLength: ptr(uint64(1))}, &obj}}
	}
	one := uint64(1)
	prop("teams", "[]", "name").MinLength = &one
	prop("teams", "[]", "workflow").Pattern = `^\$[A-Za-z_][A-Za-z0-9_]*$`
	prop("teams", "[]", "follows", "[]", "model").MinLength = &one
	enum(prop("teams", "[]", "follows", "[]", "filter"), settingsfile.Filters)
	enum(prop("teams", "[]", "follows", "[]", "source"), settingsfile.Sources)
	entities(prop("teams", "[]", "follows", "[]", "entities"))
	prop("teams", "[]", "mentions", "[]", "tag").MinLength = &one
	enum(prop("teams", "[]", "mentions", "[]", "chat"), settingsfile.Chats)
	enum(prop("teams", "[]", "mentions", "[]", "unhealthy"), settingsfile.MentionRules)
	enum(prop("teams", "[]", "mentions", "[]", "degraded"), settingsfile.MentionRules)
	mentionModel(prop("teams", "[]", "mentions", "[]", "models", "[]"))
	enum(prop("models", "[]", "source"), settingsfile.Sources)
	enum(prop("models", "[]", "alertsSource"), settingsfile.AlertSources)
	prop("models", "[]", "teams", "[]", "team").MinLength = &one
	enum(prop("models", "[]", "teams", "[]", "filter"), settingsfile.Filters)
	entities(prop("models", "[]", "teams", "[]", "actsOn"))
	entities(prop("models", "[]", "teams", "[]", "follows"))

	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func ptr[T any](v T) *T { return &v }
