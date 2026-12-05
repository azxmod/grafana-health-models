package core

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestTypeLookPrecedence(t *testing.T) {
	var e healthmodels.Entity
	name, icon := TypeLook(e, "Microsoft.Sql/servers", nil)
	if name == "" || icon == "" {
		t.Fatalf("shipped type: %q, %q", name, icon)
	}
	// An Azure entity has a portal kind icon; the type's icon still wins
	e.Properties.Icon = &struct {
		IconName string `json:"iconName"`
	}{"Resource"}
	if _, got := TypeLook(e, "Microsoft.Sql/servers", nil); got != icon {
		t.Errorf("Azure entity icon = %q, want %q", got, icon)
	}
	// A custom entity that names both keeps its icon; the type still names it
	e.Properties.ResourceType = "Microsoft.Sql/servers"
	if n, got := TypeLook(e, "Microsoft.Sql/servers", nil); got != "" || n != name {
		t.Errorf("explicit icon: %q, %q", n, got)
	}
	// Type only: the type's icon
	e.Properties.Icon = nil
	if _, got := TypeLook(e, "Microsoft.Sql/servers", nil); got != icon {
		t.Errorf("type only icon = %q", got)
	}
	// Unknown type: a name from the last segment, no icon
	if n, got := TypeLook(e, "Contoso.Widgets/gadgets", nil); n == "" || got != "" {
		t.Errorf("unknown: %q, %q", n, got)
	}
}
