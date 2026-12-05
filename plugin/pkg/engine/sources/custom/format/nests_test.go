package format

import (
	"strings"
	"testing"
)

func nestsFile(nests string) []byte {
	return []byte("apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: outer\nentities:\n  - name: outer\n" +
		"  - name: shop\n    nests: { " + nests + " }\nrelationships:\n  - { parent: outer, child: shop }\n")
}

func TestParseNestsOfAnotherSource(t *testing.T) {
	m, errs := Parse("x.yaml", nestsFile("source: azure, model: example-shop"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	n, ok := m.External("shop")
	if !ok || n.Source != "azure" || n.Name != "example-shop" || n.ModelID != "" {
		t.Errorf("by name: %+v %v", n, ok)
	}
	if _, _, ok := m.Nested("shop"); ok {
		t.Error("a model of another source is not a custom nesting")
	}
	if len(m.nests()) != 0 {
		t.Errorf("no custom model nested: %v", m.nests())
	}

	m, errs = Parse("x.yaml", nestsFile("source: azure, modelId: /some/opaque/id"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if n, ok := m.External("shop"); !ok || n.ModelID != "/some/opaque/id" || n.Name != "" {
		t.Errorf("by ID: %+v %v", n, ok)
	}

	// source: custom is the custom nesting
	m, errs = Parse("x.yaml", nestsFile("source: custom, model: base"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if model, _, ok := m.Nested("shop"); !ok || model != "base" {
		t.Errorf("custom: %q %v", model, ok)
	}
}

func TestParseNestsOfAnotherSourceRefusals(t *testing.T) {
	for nests, want := range map[string]string{
		"source: azure":                        "entities[1].nests.model: required",
		"source: azure, model: a, entity: b":   "entities[1].nests.entity",
		"source: azure, model: a, modelId: /x": "entities[1].nests.modelId",
		"source: 'a b', model: a":              "entities[1].nests.source",
		"model: base, modelId: /x":             "entities[1].nests.modelId: only for a model of another source",
	} {
		_, errs := Parse("x.yaml", nestsFile(nests))
		if len(errs) == 0 || !strings.Contains(errs[0].Error(), want) {
			t.Errorf("%s: errors = %v, want %q", nests, errs, want)
		}
	}
}
