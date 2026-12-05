package custom

import (
	"context"
	"strings"
	"testing"
)

func TestModelsNestingEachOtherAreRefused(t *testing.T) {
	dir := t.TempDir()
	file := func(name, nests string) string {
		return "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: " + name + "\nentities:\n  - name: " + name +
			"\n  - name: n\n    nests: { model: " + nests + " }\nrelationships:\n  - { parent: " + name + ", child: n }\n"
	}
	for name, nests := range map[string]string{"a": "b", "b": "a", "c": "a", "d": "d"} {
		write(t, dir, name+".yaml", file(name, nests))
	}
	s := New(dir)
	models, err := s.Models(context.Background())
	if err != nil || len(models) != 1 || models[0].Name != "c" {
		t.Fatalf("models = %v %v", models, err)
	}
	invalid := s.InvalidDefinitions(context.Background())
	if len(invalid) != 3 || !strings.Contains(invalid[0].Errors[0], "nest each other in a ring (a → b → a)") {
		t.Errorf("invalid = %+v", invalid)
	}
	e, err := s.Entity(context.Background(), "custom/c", "n")
	if err != nil {
		t.Fatal(err)
	}
	if id, entity := s.NestedModel(*e); id != "custom/a" || entity != "" {
		t.Errorf("nested = %q %q", id, entity)
	}
	if sigs := e.Properties.SignalGroups.External; sigs == nil || len(sigs.Signals) != 1 || sigs.Signals[0].Name != "nestedhealthmodel-n" {
		t.Errorf("nested signal = %+v", sigs)
	}
}
