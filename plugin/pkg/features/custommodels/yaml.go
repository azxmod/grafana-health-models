package custommodels

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// yamlBody reports whether the request sends the model as YAML.
func yamlBody(contentType string) bool {
	for _, t := range []string{"application/yaml", "application/x-yaml", "text/yaml", "text/x-yaml"} {
		if strings.HasPrefix(contentType, t) {
			return true
		}
	}
	return false
}

// canonicalYAML reads a YAML body into the stored form (canonical). The parser reads the text first, as it reads a file
// named <name>.yaml, so every error has its line in what the person sent; errs are those, for the caller to answer 400.
// err is a body that can't be read.
func canonicalYAML(r io.Reader, name string) (def json.RawMessage, errs []format.Error, err error) {
	raw, err := readBody(r)
	if err != nil {
		return nil, nil, err
	}
	file := name + ".yaml"
	m, errs := format.Parse(file, raw)
	if len(errs) > 0 {
		return nil, errs, nil
	}
	if m.Model.Name != name {
		return nil, []format.Error{{File: file, Path: "name", Msg: "is " + describe(m.Model.Name) + ", not the name in the path (" + name + ")"}}, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, []format.Error{{File: file, Msg: err.Error()}}, nil
	}
	asJSON, err := json.Marshal(plain(&doc))
	if err != nil {
		return nil, []format.Error{{File: file, Msg: err.Error()}}, nil
	}
	def, err = canonicalJSON(asJSON, name)
	return def, nil, err
}

// plain turns a YAML node into what JSON holds, the way the parser reads it: a timestamp stays the text it was written as
// (decoding into any would make a time.Time), an alias is what it names, and a merge key adds the keys it merges.
func plain(n *yaml.Node) any {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil
		}
		return plain(n.Content[0])
	case yaml.AliasNode:
		return plain(n.Alias)
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, c := range n.Content {
			out[i] = plain(c)
		}
		return out
	case yaml.MappingNode:
		out := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Tag == "!!merge" {
				merged := []*yaml.Node{v}
				if v.Kind == yaml.SequenceNode {
					merged = v.Content
				}
				for _, m := range merged {
					if m.Kind == yaml.AliasNode {
						m = m.Alias
					}
					if mm, ok := plain(m).(map[string]any); ok {
						for mk, mv := range mm {
							if _, set := out[mk]; !set {
								out[mk] = mv
							}
						}
					}
				}
				continue
			}
			out[k.Value] = plain(v)
		}
		return out
	}
	switch n.Tag {
	case "!!null":
		return nil
	case "!!bool", "!!int", "!!float":
		var v any
		if err := n.Decode(&v); err == nil {
			return v
		}
	}
	return n.Value
}

// yamlOrder is the order a model's keys are written in, wherever they are; the rest follow in alphabetical order.
var yamlOrder = []string{"apiVersion", "kind", "name", "displayName", "tags", "tenant", "entities", "relationships", "parent", "child"}

// toYAML writes a stored definition as a YAML file: the keys in yamlOrder, the rest alphabetical, so the file reads like
// one a person wrote.
func toYAML(def []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(def))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(node(v)); err != nil {
		return nil, err
	}
	return out.Bytes(), enc.Close()
}

func node(v any) *yaml.Node {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		rank := func(k string) int {
			if i := slices.Index(yamlOrder, k); i >= 0 {
				return i
			}
			return len(yamlOrder)
		}
		sort.Slice(keys, func(i, j int) bool {
			if ri, rj := rank(keys[i]), rank(keys[j]); ri != rj {
				return ri < rj
			}
			return keys[i] < keys[j]
		})
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, k := range keys {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, node(x[k]))
		}
		return n
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, e := range x {
			n.Content = append(n.Content, node(e))
		}
		return n
	case json.Number:
		tag := "!!int"
		if strings.ContainsAny(x.String(), ".eE") {
			tag = "!!float"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: x.String()}
	case string, bool:
		n := &yaml.Node{}
		_ = n.Encode(x) // quotes what YAML would read as another type
		return n
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
}
