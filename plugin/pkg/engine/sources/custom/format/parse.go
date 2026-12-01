package format

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// parser checks one decoded file (Parse) against the format, keeping every error with its file, line and path.
type parser struct {
	file  string
	lines map[string]int // the line of each path's value
	errs  []Error
}

func (p *parser) yamlError(err error) Error {
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	line := 0
	if m := yamlLine.FindStringSubmatch(msg); m != nil {
		line, _ = strconv.Atoi(m[1])
		msg = msg[len(m[0]):]
	}
	return Error{File: p.file, Line: line, Msg: msg}
}

// errorf adds an error at path, on the line of path's value or of the nearest parent with one.
func (p *parser) errorf(path, format string, args ...any) {
	line := 0
	for at := path; ; {
		if l, ok := p.lines[at]; ok {
			line = l
			break
		}
		i := strings.LastIndexAny(at, ".[")
		if i < 0 {
			if l, ok := p.lines[""]; ok {
				line = l
			}
			break
		}
		at = at[:i]
	}
	p.errs = append(p.errs, Error{File: p.file, Line: line, Path: path, Msg: fmt.Sprintf(format, args...)})
}

func key(path, k string) string {
	if path == "" {
		return k
	}
	return path + "." + k
}

func index(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

// check compares the YAML node with the Go type it decodes into, by the fields' yaml names: mappings for structs
// and maps, lists for slices, numbers for numbers, and no field the type doesn't have. It records each value's
// line by its path.
func (p *parser) check(n *yaml.Node, t reflect.Type, path string) {
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if _, ok := p.lines[path]; !ok {
		p.lines[path] = n.Line // a field's is its key's line, set by its mapping
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return // not set
	}
	kind := map[yaml.Kind]string{yaml.MappingNode: "a mapping", yaml.SequenceNode: "a list", yaml.ScalarNode: "a value"}[n.Kind]
	switch t.Kind() {
	case reflect.Struct:
		if n.Kind != yaml.MappingNode {
			p.errorf(path, "should be a mapping, is %s", kind)
			return
		}
		fields := map[string]reflect.Type{}
		for i := range t.NumField() {
			name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
			fields[name] = t.Field(i).Type
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			p.lines[key(path, k.Value)] = k.Line
			ft, ok := fields[k.Value]
			if !ok {
				p.errorf(key(path, k.Value), "unknown field (%s)", strings.Join(slices.Sorted(maps.Keys(fields)), ", "))
				continue
			}
			p.check(v, ft, key(path, k.Value))
		}
	case reflect.Map:
		if n.Kind != yaml.MappingNode {
			p.errorf(path, "should be a mapping, is %s", kind)
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			p.check(n.Content[i+1], t.Elem(), key(path, n.Content[i].Value))
		}
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			p.errorf(path, "should be a list, is %s", kind)
			return
		}
		for i, c := range n.Content {
			p.check(c, t.Elem(), index(path, i))
		}
	case reflect.String:
		if n.Kind != yaml.ScalarNode {
			p.errorf(path, "should be a value, is %s", kind)
		}
	case reflect.Float64:
		if n.Kind != yaml.ScalarNode || (n.Tag != "!!int" && n.Tag != "!!float") {
			p.errorf(path, "should be a number")
		} else if v, ok := decodeFloat(n); !ok || math.IsNaN(v) || math.IsInf(v, 0) {
			p.errorf(path, "should be a finite number")
		}
	case reflect.Bool:
		if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" {
			p.errorf(path, "should be true or false")
		}
	case reflect.Interface:
		// anything (a query's fields)
	}
}

func decodeFloat(n *yaml.Node) (float64, bool) {
	var v float64
	return v, n.Decode(&v) == nil
}

func oneOf(v string, allowed []string) bool { return slices.Contains(allowed, v) }
