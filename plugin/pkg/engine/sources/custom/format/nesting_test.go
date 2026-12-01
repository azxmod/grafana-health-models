package format

import (
	"slices"
	"strings"
	"testing"
)

func nestingFile(name string, nests ...string) []byte {
	s := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: " + name + "\nentities:\n  - name: " + name + "\n"
	var rels string
	for i, n := range nests {
		model, entity, _ := strings.Cut(n, "/")
		e := "n" + string(rune('a'+i))
		s += "  - name: " + e + "\n    nests: { model: " + model
		if entity != "" {
			s += ", entity: " + entity
		}
		s += " }\n"
		rels += "  - { parent: " + name + ", child: " + e + " }\n"
	}
	if rels != "" {
		s += "relationships:\n" + rels
	}
	return []byte(s)
}

func parseAll(t *testing.T, files map[string][]string) []*Model {
	t.Helper()
	var out []*Model
	for _, name := range []string{"a", "b", "c", "d"} {
		nests, ok := files[name]
		if !ok {
			continue
		}
		m, errs := Parse(name+".yaml", nestingFile(name, nests...))
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		out = append(out, m)
	}
	return out
}

func TestParseNests(t *testing.T) {
	m := parseAll(t, map[string][]string{"a": {"b", "c/web"}})[0]
	if model, entity, ok := m.Nested("na"); !ok || model != "b" || entity != "b" {
		t.Errorf("whole model: %q %q %v", model, entity, ok)
	}
	if model, entity, ok := m.Nested("nb"); !ok || model != "c" || entity != "web" {
		t.Errorf("one entity: %q %q %v", model, entity, ok)
	}
	if n := m.Entities[1].Properties.Nests; n == nil || n.ModelID != "custom/b" {
		t.Errorf("nests = %+v", n)
	}
	if _, _, ok := m.Nested("a"); ok {
		t.Error("the root nests nothing")
	}
	_, errs := Parse("x.yaml", []byte(strings.Replace(string(nestingFile("x", "b")), "model: b", "model: 'b c'", 1)))
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "entities[1].nests.model") {
		t.Errorf("errors = %v", errs)
	}
}

func TestNestingCycles(t *testing.T) {
	models := parseAll(t, map[string][]string{"a": {"b"}, "b": {"c/c"}, "c": {"a"}, "d": {"a", "missing"}})
	got := NestingCycles(models)
	if len(got) != 3 || got["a"] != "a → b → c → a" || got["d"] != "" {
		t.Errorf("cycles = %v", got)
	}
	if got := NestingCycles(parseAll(t, map[string][]string{"a": {"a"}})); got["a"] != "a → a" {
		t.Errorf("self nesting = %v", got)
	}
	if got := NestingCycles(parseAll(t, map[string][]string{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}, "d": {}})); len(got) != 0 {
		t.Errorf("a diamond is no cycle: %v", got)
	}
}

func TestNestedFirst(t *testing.T) {
	models := parseAll(t, map[string][]string{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}, "d": {}})
	var names []string
	for _, m := range NestedFirst(models) {
		names = append(names, m.Model.Name)
	}
	if !slices.Equal(names, []string{"d", "b", "c", "a"}) {
		t.Errorf("order = %v", names)
	}
}
