package format

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// shop is the design doc's example, with a model tag and a MinHealthy roll-up.
const shop = `apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: shop
tags: { cost-center: platform }
entities:
  - name: shop
  - name: checkout
    displayName: Checkout
    icon: UserFlow
    healthObjective: 99.5
    tags: { reviewed: true }
    dependencies: { aggregationType: MinHealthy, unit: Absolute, degradedThreshold: 2, unhealthyThreshold: 1 }
  - name: orders-api
    displayName: Orders API
    icon: SystemComponent
    impact: Limited
    signals:
      - name: error-rate
        displayName: Error rate
        datasource: { type: prometheus, uid: prom }
        query: { expr: 'sum(rate(http_requests_total{code=~"5.."}[5m]))', instant: true }
        dataUnit: Percent
        reducer: max
        evaluationRules:
          degradedRule: { operator: GreaterThan, threshold: 1 }
          unhealthyRule: { operator: GreaterThan, threshold: 5 }
relationships:
  - { parent: shop, child: checkout }
  - { parent: checkout, child: orders-api }
`

func TestParseTheExample(t *testing.T) {
	m, errs := Parse("shop.yaml", []byte(shop))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if m.Model.ID != "custom/shop" || m.Model.Name != "shop" || m.Model.Tags["cost-center"] != "platform" {
		t.Errorf("model = %+v", m.Model)
	}
	if len(m.Entities) != 3 || len(m.Relationships) != 2 {
		t.Fatalf("%d entities, %d relationships", len(m.Entities), len(m.Relationships))
	}
	root, checkout, api := m.Entities[0].Properties, m.Entities[1].Properties, m.Entities[2].Properties
	if root.DisplayName != "shop" || root.HealthState != "Unknown" || root.Impact != "Standard" ||
		root.SignalGroups.Dependencies.AggregationType != "WorstOf" {
		t.Errorf("root defaults = %+v", root)
	}
	if *checkout.HealthObjective != 99.5 || checkout.Icon.IconName != "UserFlow" || checkout.Tags["reviewed"] != "true" {
		t.Errorf("checkout = %+v", checkout)
	}
	if d := checkout.SignalGroups.Dependencies; d.AggregationType != "MinHealthy" || d.Unit != "Absolute" ||
		*d.DegradedThreshold != 2 || *d.UnhealthyThreshold != 1 {
		t.Errorf("checkout's roll-up = %+v", d)
	}
	if api.Impact != "Limited" || len(api.SignalGroups.AllSignals()) != 1 {
		t.Fatalf("orders-api = %+v", api)
	}
	s := api.SignalGroups.AllSignals()[0]
	if s.SignalKind != "DatasourceQuery" || s.Datasource.UID != "prom" || s.Datasource.Type != "prometheus" ||
		s.Status.HealthState != "Unknown" || s.RefreshInterval != "" || s.Reducer != "max" || s.DataUnit != "Percent" ||
		s.EvaluationRules.DegradedRule.Operator != "GreaterThan" || *s.EvaluationRules.UnhealthyRule.Threshold != 5 {
		t.Errorf("signal = %+v", s)
	}
	var q map[string]any
	if err := json.Unmarshal(s.Query, &q); err != nil || q["expr"] != `sum(rate(http_requests_total{code=~"5.."}[5m]))` || q["instant"] != true {
		t.Errorf("query = %s, %v", s.Query, err)
	}
	if r := m.Relationships[1].Properties; r.ParentEntityName != "checkout" || r.ChildEntityName != "orders-api" {
		t.Errorf("relationship = %+v", r)
	}
}

func TestParseErrorsSayWhere(t *testing.T) {
	for name, tc := range map[string]struct{ replace, with, want string }{
		"unknown field": {"    icon: UserFlow\n", "    icon: UserFlow\n    color: red\n",
			"shop.yaml:10: entities[1].color: unknown field (alerts, dependencies, displayName, healthObjective, icon, impact, name, nests, resourceType, signals, tags)"},
		"text for a number": {"healthObjective: 99.5", "healthObjective: high",
			"shop.yaml:10: entities[1].healthObjective: should be a number"},
		"a value for a list": {"entities:\n  - name: shop\n", "entities: shop\nx:\n  - name: shop\n",
			"shop.yaml:5: entities: should be a list, is a value"},
		"operator": {"degradedRule: { operator: GreaterThan", "degradedRule: { operator: Above",
			`shop.yaml:25: entities[2].signals[0].evaluationRules.degradedRule.operator: "Above" isn't one of GreaterThan, LessThan, LessThanOrEqual, GreaterThanOrEqual, Equal, NotEqual`},
		"dynamic": {"degradedRule: { operator: GreaterThan, threshold: 1 }", "degradedRule: { operator: Dynamic }",
			"shop.yaml:25: entities[2].signals[0].evaluationRules.degradedRule.operator: Dynamic thresholds are Azure's"},
		"no datasource": {"        datasource: { type: prometheus, uid: prom }\n", "",
			"shop.yaml:18: entities[2].signals[0].datasource: required"},
		"refresh interval": {"dataUnit: Percent\n", "dataUnit: Percent\n        refreshInterval: PT5S\n",
			`shop.yaml:23: entities[2].signals[0].refreshInterval: "PT5S" should be an ISO 8601 duration of at least 10 seconds`},
		"roll-up": {"unit: Absolute, ", "",
			"shop.yaml:12: entities[1].dependencies.unit: MinHealthy needs a unit"},
		"roll-up thresholds": {"degradedThreshold: 2, unhealthyThreshold: 1", "degradedThreshold: 1, unhealthyThreshold: 2",
			"shop.yaml:12: entities[1].dependencies.unhealthyThreshold: MinHealthy: should be at most degradedThreshold"},
		"duplicate entity": {"  - name: orders-api\n", "  - name: checkout\n",
			`shop.yaml:13: entities[2].name: entities[1] is already named "checkout"`},
		"unknown child": {"child: orders-api }", "child: payments }",
			`shop.yaml:29: relationships[1].child: no entity is named "payments"`},
		"orphan": {"  - { parent: checkout, child: orders-api }\n", "",
			`shop.yaml:13: entities[2]: "orders-api" isn't under the root "shop"`},
		"cycle": {"  - { parent: checkout, child: orders-api }\n", "  - { parent: checkout, child: orders-api }\n  - { parent: orders-api, child: checkout }\n",
			"shop.yaml:27: relationships: a cycle: checkout → orders-api → checkout"},
		"no root": {"  - name: shop\n", "  - name: store\n",
			`shop.yaml:5: entities: no entity is named "shop": the root entity has the model's name`},
		"name": {"name: shop\ntags", "name: my shop\ntags",
			`shop.yaml:3: name: "my shop": letters, digits`},
		// Entity names end up in alert labels and card keys, so they are bounded at the source: 64 characters
		"entity name too long": {"  - name: checkout\n", "  - name: " + strings.Repeat("c", 65) + "\n",
			`shop.yaml:7: entities[1].name: "` + strings.Repeat("c", 65) + `": letters, digits`},
		"api version": {"azxmod.github.io/v1", "azxmod.github.io/v2",
			"shop.yaml:1: apiVersion: should be healthmodels.azxmod.github.io/v1"},
		"not a finite number": {"healthObjective: 99.5", "healthObjective: .nan",
			"shop.yaml:10: entities[1].healthObjective: should be a finite number"},
		"infinite threshold": {"threshold: 5 }", "threshold: -.inf }",
			"shop.yaml:26: entities[2].signals[0].evaluationRules.unhealthyRule.threshold: should be a finite number"},
		"a second document": {"  - { parent: checkout, child: orders-api }\n", "  - { parent: checkout, child: orders-api }\n---\nname: other\n",
			"shop.yaml:30: a second YAML document: one model per file"},
		"yaml syntax": {"  - name: shop\n", "  - name: [shop\n",
			"shop.yaml:5: did not find expected ',' or ']'"},
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(shop, tc.replace) {
				t.Fatalf("the example has no %q", tc.replace)
			}
			_, errs := Parse("shop.yaml", []byte(strings.Replace(shop, tc.replace, tc.with, 1)))
			var all []string
			for _, e := range errs {
				all = append(all, e.Error())
			}
			found := false
			for _, e := range all {
				found = found || strings.HasPrefix(e, tc.want)
			}
			if !found {
				t.Errorf("errors:\n%s\nwant one starting %q", strings.Join(all, "\n"), tc.want)
			}
		})
	}
}

// Relationship names can't collide: a-b → c and a → b-c are different relationships.
func TestRelationshipNamesAreUnique(t *testing.T) {
	file := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: a\nentities:\n" +
		"  - name: a\n  - name: a-b\n  - name: c\n  - name: b-c\nrelationships:\n" +
		"  - { parent: a, child: a-b }\n  - { parent: a-b, child: c }\n  - { parent: a, child: b-c }\n"
	m, errs := Parse("a.yaml", []byte(file))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	names := map[string]bool{}
	for _, r := range m.Relationships {
		if names[r.Name] {
			t.Errorf("two relationships named %q", r.Name)
		}
		names[r.Name] = true
	}
}

func TestParseEmptyAndMinimal(t *testing.T) {
	if _, errs := Parse("empty.yaml", nil); len(errs) != 1 || errs[0].Error() != "empty.yaml: the file is empty" {
		t.Errorf("empty file: %v", errs)
	}
	minimal := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: one\nentities:\n  - name: one\n"
	if m, errs := Parse("one.yml", []byte(minimal)); len(errs) > 0 || len(m.Entities) != 1 || m.Relationships != nil {
		t.Errorf("a model of only its root: %v, %v", m, errs)
	}
}

// The tutorial's model (docs/health-models/custom/write-a-model.md, "The whole file") is a valid file.
func TestTheTutorialExampleParses(t *testing.T) {
	doc, err := os.ReadFile("../../../../../../docs/health-models/custom/write-a-model.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(doc), "## The whole file\n")
	_, rest, _ = strings.Cut(rest, "```yaml\n")
	example, _, found := strings.Cut(rest, "```")
	if !found {
		t.Fatal("no YAML example under The whole file")
	}
	if _, errs := Parse("write-a-model.md", []byte(example)); len(errs) > 0 {
		t.Error(errs)
	}
}

func TestParseDefaultInterval(t *testing.T) {
	for _, c := range []struct {
		in   string
		want time.Duration
		bad  bool
	}{
		{"", time.Minute, false}, {" 30s ", 30 * time.Second, false}, {"5m", 5 * time.Minute, false}, {"1h", time.Hour, false},
		{"10s", 10 * time.Second, false}, {"9s", time.Minute, true}, {"2h", time.Minute, true}, {"soon", time.Minute, true}, {"PT1M", time.Minute, true},
	} {
		got, err := ParseDefaultInterval(c.in)
		if got != c.want || (err != nil) != c.bad {
			t.Errorf("ParseDefaultInterval(%q) = %v, %v", c.in, got, err)
		}
	}
}
