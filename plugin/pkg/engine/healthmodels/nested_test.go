package healthmodels

import (
	"testing"
)

func TestNestedSignalName(t *testing.T) {
	nested := Signal{Name: "nestedhealthmodel-00000000-0000-0000-0000-000000000000"}
	if name, ok := NestedSignalName(nested, "payments"); !ok || name != "payments" {
		t.Errorf("nested signal = %q, %v; want the model's name", name, ok)
	}
	if _, ok := NestedSignalName(Signal{Name: "latency"}, "payments"); ok {
		t.Error("another signal was named after the model")
	}
	if _, ok := NestedSignalName(nested, ""); ok {
		t.Error("an entity that nests no model named its signal")
	}
}
