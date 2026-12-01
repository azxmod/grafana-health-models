package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

const (
	schemaPath = "../../../../../../schemas/healthmodel-v1.json"
	modelsDir  = "../../../../../../../stack/models/custom"
	// The custom models' pages: their YAML examples validate, and the field reference is generated
	docsDir       = "../../../../../../../docs/health-models/custom"
	referencePath = "../../../../../../../docs/reference/custom-model-fields.md"
)

func compiled(t *testing.T) *jsonschema.Schema {
	t.Helper()
	data, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaID, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(schemaID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// validate checks a YAML document against the schema; nil when it's valid.
func validate(t *testing.T, s *jsonschema.Schema, y string) error {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(y), &v); err != nil {
		t.Fatalf("not YAML: %v", err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(inst)
}

// The committed schema is what the generator writes (go run ./pkg/engine/sources/custom/cmd/schema, from plugin/).
func TestCommittedSchemaIsCurrent(t *testing.T) {
	want, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("plugin/schemas/healthmodel-v1.json is out of date: run go run ./pkg/engine/sources/custom/cmd/schema in plugin/")
	}
}

// The committed field reference is what the generator writes.
func TestCommittedReferenceIsCurrent(t *testing.T) {
	want, err := generateReference()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(referencePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("docs/reference/custom-model-fields.md is out of date: run go run ./pkg/engine/sources/custom/cmd/schema in plugin/")
	}
}

// Every object of the file has a section in the field reference, so no field is left out of it.
func TestEveryObjectHasASection(t *testing.T) {
	root, err := buildStrict()
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, sec := range sections {
		covered[sec.Path] = true
		for _, p := range sec.Also {
			covered[p] = true
		}
	}
	g := &gen{root: root}
	var walk func(path string)
	walk = func(path string) {
		s := g.at(path)
		if s.Properties == nil || s.Properties.Len() == 0 {
			return
		}
		if !covered[path] {
			t.Errorf("%q has no section in the field reference (sections in descriptions.go)", path)
		}
		for pair := s.Properties.Oldest(); pair != nil; pair = pair.Next() {
			p := join(path, pair.Key)
			if pair.Value.Items != nil {
				p += "[]"
			}
			walk(p)
		}
	}
	walk("")
}

// Every example model, and every YAML example in the custom models' pages, validates against the schema and the
// parser.
func TestExamplesValidate(t *testing.T) {
	s := compiled(t)
	files, _ := filepath.Glob(filepath.Join(modelsDir, "*.yaml"))
	if len(files) < 2 {
		t.Fatalf("example models: %v", files)
	}
	docs := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		docs[filepath.Base(f)] = string(b)
	}
	pages, _ := filepath.Glob(filepath.Join(docsDir, "*.md"))
	examples := 0
	for _, p := range pages {
		md, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		// A model file starts with apiVersion; fragments (a signal on its own) aren't files
		for i, m := range regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(string(md), -1) {
			if strings.Contains(m[1], "apiVersion:") {
				docs[fmt.Sprintf("%s example %d", filepath.Base(p), i+1)] = m[1]
				examples++
			}
		}
	}
	if examples == 0 {
		t.Fatal("no YAML model example in docs/health-models/custom")
	}
	for name, y := range docs {
		if _, errs := format.Parse(name, []byte(y)); len(errs) > 0 {
			t.Errorf("%s: the parser: %v", name, errs)
		}
		if err := validate(t, s, y); err != nil {
			t.Errorf("%s: the schema: %v", name, err)
		}
	}
}

const base = `apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: m
entities:
  - name: m
%s
`

const signal = `    signals:
      - name: s
        datasource: { type: prometheus, uid: prom }
        query: { expr: up }
        evaluationRules:
          unhealthyRule: { operator: LessThan, threshold: 1 }
`

func model(entityExtra string) string { return fmt.Sprintf(base, entityExtra) }

// Files that are valid, and files both the parser and the schema reject: the schema is as strict as the parser where
// it can express the rule.
func TestSchemaAndParserAgree(t *testing.T) {
	s := compiled(t)
	deps := func(d string) string { return model("    dependencies: " + d + "\n" + signal) }
	sigWith := func(old, repl string) string { return model(strings.Replace(signal, old, repl, 1)) }
	cases := []struct {
		name string
		yaml string
		ok   bool
	}{
		{"minimal", model(signal), true},
		{"root only", model(""), true},
		{"MinHealthy absolute", deps("{ aggregationType: MinHealthy, unit: Absolute, degradedThreshold: 2, unhealthyThreshold: 1 }"), true},
		{"MaxNotHealthy percentage", deps("{ aggregationType: MaxNotHealthy, unit: Percentage, unhealthyThreshold: 50 }"), true},
		{"WorstOf", deps("{ aggregationType: WorstOf, ignoreUnknown: false }"), true},
		{"refresh 30 s", sigWith("query:", "refreshInterval: PT30S\n        query:"), true},
		{"refresh 1 day 2 hours", sigWith("query:", "refreshInterval: P1DT2H\n        query:"), true},
		{"every reducer", sigWith("query:", "reducer: mean\n        query:"), true},

		{"null relationships", model("") + "relationships:\n", true},
		{"null tags", model("    tags:\n"), true},
		{"null signals", model("    signals:\n"), true},
		{"null dependencies", model("    dependencies:\n" + signal), true},
		{"null displayName and icon", model("    displayName:\n    icon:\n    impact:\n    healthObjective:\n"), true},
		{"null signal fields", sigWith("query:", "displayName:\n        dataUnit:\n        reducer:\n        refreshInterval:\n        query:"), true},
		{"null rule", sigWith("unhealthyRule: { operator: LessThan, threshold: 1 }", "degradedRule:\n          unhealthyRule: { operator: LessThan, threshold: 1 }"), true},
		{"null in a roll-up", deps("{ aggregationType: WorstOf, unit: , degradedThreshold: , ignoreUnknown: }"), true},
		{"null entities", "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: m\nentities:\n", false},
		{"null datasource", sigWith("{ type: prometheus, uid: prom }", ""), false},
		{"null threshold", sigWith("threshold: 1", "threshold:"), false},
		{"null operator", sigWith("operator: LessThan", "operator:"), false},
		{"bare boolean tag", model("    tags: { reviewed: true }\n"), true},
		{"bare number displayName", model("    displayName: 2024\n"), true},
		{"bare number dataUnit", sigWith("query:", "dataUnit: 5\n        query:"), true},
		{"bare number datasource uid", sigWith("uid: prom", "uid: 42"), true},
		{"bare number impact", model("    impact: 3\n"), false},
		{"unknown field", model("    color: red\n" + signal), false},
		{"unknown field in a rule", sigWith("threshold: 1", "threshold: 1, level: 3"), false},
		{"bad impact", model("    impact: Huge\n"), false},
		{"alerts", model("    alerts:\n      degraded: { severity: Sev3 }\n      unhealthy: { severity: Sev0 }\n"), true},
		{"bad severity", model("    alerts:\n      unhealthy: { severity: Sev5 }\n"), false},
		{"alert without severity", model("    alerts:\n      unhealthy: {}\n"), false},
		{"alert of another state", model("    alerts:\n      healthy: { severity: Sev1 }\n"), false},
		{"bad operator", sigWith("LessThan", "Above"), false},
		{"Dynamic operator", sigWith("LessThan", "Dynamic"), false},
		{"bad reducer", sigWith("query:", "reducer: median\n        query:"), false},
		{"bad aggregation", deps("{ aggregationType: Some }"), false},
		{"bad unit", deps("{ aggregationType: MinHealthy, unit: Count, degradedThreshold: 1 }"), false},
		{"missing aggregation type", deps("{ unit: Absolute }"), false},
		{"MinHealthy without unit", deps("{ aggregationType: MinHealthy, degradedThreshold: 1 }"), false},
		{"MinHealthy without threshold", deps("{ aggregationType: MinHealthy, unit: Absolute }"), false},
		{"WorstOf with threshold", deps("{ aggregationType: WorstOf, degradedThreshold: 1 }"), false},
		{"negative threshold", deps("{ aggregationType: MinHealthy, unit: Absolute, degradedThreshold: -1 }"), false},
		{"percentage over 100", deps("{ aggregationType: MinHealthy, unit: Percentage, degradedThreshold: 101 }"), false},
		{"absolute over 100 is fine", deps("{ aggregationType: MinHealthy, unit: Absolute, degradedThreshold: 101 }"), true},
		{"objective 0", model("    healthObjective: 0\n"), false},
		{"objective over 100", model("    healthObjective: 100.5\n"), false},
		{"objective 100", model("    healthObjective: 100\n"), true},
		{"objective text", model("    healthObjective: high\n"), false},
		{"missing datasource", sigWith("        datasource: { type: prometheus, uid: prom }\n", ""), false},
		{"missing datasource uid", sigWith("{ type: prometheus, uid: prom }", "{ type: prometheus }"), false},
		{"missing query", sigWith("        query: { expr: up }\n", ""), false},
		{"empty query", sigWith("{ expr: up }", "{}"), false},
		{"query a list", sigWith("{ expr: up }", "[up]"), false},
		{"missing rules", sigWith("        evaluationRules:\n          unhealthyRule: { operator: LessThan, threshold: 1 }\n", ""), false},
		{"empty rules", sigWith("unhealthyRule: { operator: LessThan, threshold: 1 }", "{}"), false},
		{"missing threshold", sigWith(", threshold: 1", ""), false},
		{"missing operator", sigWith("operator: LessThan, ", ""), false},
		{"threshold text", sigWith("threshold: 1", "threshold: one"), false},
		{"refresh not a duration", sigWith("query:", "refreshInterval: often\n        query:"), false},
		{"refresh PT", sigWith("query:", "refreshInterval: PT\n        query:"), false},
		{"signal without name", sigWith("      - name: s\n        datasource", "      - datasource"), false},
		{"bad entity name", strings.Replace(model(""), "- name: m", "- name: has space", 1), false},
		{"missing entities", "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: m\n", false},
		{"missing name", strings.Replace(model(""), "name: m\nentities", "entities", 1), false},
		{"wrong apiVersion", strings.Replace(model(""), "/v1", "/v2", 1), false},
		{"wrong kind", strings.Replace(model(""), "HealthModel", "Model", 1), false},
		{"relationship without child", model("")[:len(model(""))-1] + "relationships:\n  - { parent: m }\n", false},
		{"blank tag name", "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: m\ntags: { ' ': x }\nentities:\n  - name: m\n", false},
		{"entities not a list", "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: m\nentities: { name: m }\n", false},
	}
	// What only the parser can check
	_, errs := format.Parse("t.yaml", []byte(sigWith("query:", "refreshInterval: PT5S\n        query:")))
	if len(errs) == 0 {
		t.Error("the parser should reject a refresh interval under 10 s")
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, errs := format.Parse("t.yaml", []byte(c.yaml))
			serr := validate(t, s, c.yaml)
			if c.ok && (len(errs) > 0 || serr != nil) {
				t.Errorf("should be valid: parser %v, schema %v", errs, serr)
			}
			if !c.ok && (len(errs) == 0 || serr == nil) {
				t.Errorf("should be rejected by both: parser %v, schema %v\n%s", errs, serr, c.yaml)
			}
		})
	}
}

// The schema's name and duration patterns accept what the parser accepts.
func TestPatternsMatchTheParser(t *testing.T) {
	name := regexp.MustCompile(namePattern)
	for _, n := range []string{"a", "A1", "a-b_c", "a-", "_a", "-a", "a b", "a.b", "a:b", "", strings.Repeat("a", 64), strings.Repeat("a", 65)} {
		y := strings.NewReplacer("name: m", "name: "+n, "- name: m", "- name: "+n).Replace(model(""))
		if n == "" {
			y = strings.ReplaceAll(y, "name: ", "name: ''")
		}
		_, errs := format.Parse("t.yaml", []byte(y))
		nameErr := false
		for _, e := range errs {
			nameErr = nameErr || strings.HasSuffix(e.Path, "name")
		}
		if name.MatchString(n) == nameErr {
			t.Errorf("%q: the schema's pattern says %v, the parser reports a name error: %v", n, name.MatchString(n), nameErr)
		}
	}
	dur := regexp.MustCompile(durationPattern)
	for _, d := range []string{"PT1M", "PT30S", "P1D", "P1DT2H", "PT1H30M", "PT", "P", "P1DT", "1M", "pt1m", "PT1.5S"} {
		_, ok := healthmodels.ParseDuration(d)
		if schemaOK := dur.MatchString(d) && !strings.HasSuffix(d, "T") && len(d) >= 3; schemaOK != ok {
			t.Errorf("%q: the schema's pattern says %v, ParseDuration %v", d, schemaOK, ok)
		}
	}
}

// The vocabulary is what the parser accepts and the schema offers: every term has a description, Dynamic (Azure's)
// isn't an operator, and every suggested refresh interval is one the parser takes.
func TestVocabulary(t *testing.T) {
	for name, terms := range map[string][]format.Term{
		"Operators": format.Operators, "AggregationUnits": format.AggregationUnits, "RefreshIntervals": format.RefreshIntervals,
	} {
		seen := map[string]bool{}
		for _, term := range terms {
			if term.Description == "" {
				t.Errorf("%s: %q has no description", name, term.Value)
			}
			if seen[term.Value] {
				t.Errorf("%s: %q twice", name, term.Value)
			}
			seen[term.Value] = true
		}
	}
	if slices.Contains(format.Values(format.Operators), "Dynamic") {
		t.Error("the parser rejects Dynamic")
	}
	for _, v := range format.Values(format.RefreshIntervals) {
		if d, ok := healthmodels.ParseDuration(v); !ok || d.Seconds() < 10 {
			t.Errorf("RefreshInterval %q isn't accepted by the parser", v)
		}
	}
}

// Every description belongs to a field, and every field has one.
func TestEveryFieldIsDescribed(t *testing.T) {
	root, err := build()
	if err != nil {
		t.Fatal(err)
	}
	g := &gen{root: root}
	for path := range descriptions {
		if g.at(path) == nil {
			t.Errorf("%q isn't a field", path)
		}
	}
	var walk func(path string)
	walk = func(path string) {
		s := g.at(path)
		if s.Properties == nil {
			return
		}
		for pair := s.Properties.Oldest(); pair != nil; pair = pair.Next() {
			p := pair.Key
			if path != "" {
				p = path + "." + pair.Key
			}
			if pair.Value.Items != nil && pair.Value.Items.Properties != nil {
				p += "[]"
				if _, ok := descriptions[strings.TrimSuffix(p, "[]")]; !ok {
					t.Errorf("%q has no description", strings.TrimSuffix(p, "[]"))
				}
				walk(p)
				continue
			}
			if _, ok := descriptions[p]; !ok {
				t.Errorf("%q has no description", p)
			}
			walk(p)
		}
	}
	walk("")
}
