package custom

import (
	"context"
	"testing"
)

// The repo's example models (stack/models/custom/, mounted into the local Grafana) all load.
func TestTheExamplesLoad(t *testing.T) {
	s := New("../../../../../stack/models/custom")
	list, err := s.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range s.InvalidDefinitions(context.Background()) {
		t.Errorf("%s: %v", inv.Name, inv.Errors)
	}
	names := map[string]bool{}
	for _, m := range list {
		names[m.Name] = true
	}
	for _, want := range []string{"online-shop", "testdata-demo"} {
		if !names[want] {
			t.Errorf("no example model %q in %v", want, list)
		}
	}
}
