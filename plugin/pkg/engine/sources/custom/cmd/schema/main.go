// Command schema writes the JSON Schema of the custom health model files (plugin/schemas/healthmodel-v1.json),
// so editors give completion, hover docs and errors while editing them, and the field reference page built from the
// same schema (docs/health-models/custom/reference.md). The structure comes from the parser's types (format.File and
// its parts) by reflection, the enums from the custom package's vocabulary, the words from descriptions.go. Run
// from plugin/: go run ./pkg/engine/sources/custom/cmd/schema (mage does it before building). It also writes the OpenAPI
// description of the custom models API (plugin/schemas/custom-models-api-v1.json, openapi.go), whose model is this schema.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/invopop/jsonschema"
	orderedmap "github.com/pb33f/ordered-map/v2"
)

const (
	schemaID = "https://healthmodels.azxmod.github.io/v1/healthmodel.schema.json"

	// namePattern is custom's (unexported); a test holds the two together.
	namePattern = `^[a-zA-Z0-9](?:[a-zA-Z0-9_-]{0,62}[a-zA-Z0-9])?$`
	// durationPattern is healthmodels.ParseDuration's grammar; the parser also wants at least 10 s.
	durationPattern = `^P(?:\d+D)?(?:T(?:\d+H)?(?:\d+M)?(?:\d+S)?)?$`
)

func main() {
	out := flag.String("o", "schemas/healthmodel-v1.json", "the schema file")
	doc := flag.String("doc", "../docs/health-models/custom/reference.md", "the field reference page")
	api := flag.String("openapi", "schemas/custom-models-api-v1.json", "the OpenAPI description of the custom models API")
	flag.Parse()
	if err := run(*out, *doc, *api); err != nil {
		fmt.Fprintln(os.Stderr, "schema:", err)
		os.Exit(1)
	}
}

func run(out, doc, api string) error {
	data, err := generate()
	if err != nil {
		return err
	}
	if err := write(out, data); err != nil {
		return err
	}
	page, err := generateReference()
	if err != nil {
		return err
	}
	if err := write(doc, page); err != nil {
		return err
	}
	spec, err := generateOpenAPI()
	if err != nil {
		return err
	}
	return write(api, spec)
}

// write writes a generated file, leaving it untouched when it's current.
func write(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func generate() ([]byte, error) {
	s, err := build()
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// gen edits the reflected schema by field path.
type gen struct{ root *jsonschema.Schema }

// at returns the schema of a field path ("entities[].signals[].name"), nil when there's none.
func (g *gen) at(path string) *jsonschema.Schema {
	s := g.root
	for path != "" {
		var name string
		name, path = cut(path)
		list := false
		if n := len(name); n > 2 && name[n-2:] == "[]" {
			name, list = name[:n-2], true
		}
		p, ok := s.Properties.Get(name)
		if !ok {
			return nil
		}
		s = p
		if list {
			s = s.Items
		}
	}
	return s
}

func cut(path string) (string, string) {
	for i := range len(path) {
		if path[i] == '.' {
			return path[:i], path[i+1:]
		}
	}
	return path, ""
}

// setEnum makes the field a string enum with described values.
func (g *gen) setEnum(path string, values []string, descs map[string]string) {
	s := g.at(path)
	s.Type = "string"
	s.Enum, s.Extras = nil, map[string]any{}
	e := enumSchema(values, descs)
	s.Enum, s.Extras = e.Enum, e.Extras
}

// enumSchema is a string enum whose values the editor describes (markdownEnumDescriptions, which the YAML language
// server shows in completion and on hover).
func enumSchema(values []string, descs map[string]string) *jsonschema.Schema {
	s := &jsonschema.Schema{Type: "string"}
	var dl []string
	for _, v := range values {
		s.Enum = append(s.Enum, v)
		dl = append(dl, descs[v])
	}
	s.Extras = map[string]any{"markdownEnumDescriptions": dl}
	return s
}

func orderedProps(kv ...any) *orderedmap.OrderedMap[string, *jsonschema.Schema] {
	m := orderedmap.New[string, *jsonschema.Schema]()
	for i := 0; i+1 < len(kv); i += 2 {
		m.Set(kv[i].(string), kv[i+1].(*jsonschema.Schema))
	}
	return m
}
