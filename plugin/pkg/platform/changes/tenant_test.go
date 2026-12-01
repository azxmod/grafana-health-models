package changes

import (
	"errors"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func TestApplyTenantNamesAndRemoves(t *testing.T) {
	got, what, err := ApplyTenant(0, nil, operations.Tenant{}, TenantChange{Key: "k", Name: "  Contoso  "}, who)
	if err != nil || got.Name != "Contoso" || what != "named Contoso" || got.LastChange == nil || got.LastChange.By != "alice" {
		t.Fatalf("got %+v %q %v", got, what, err)
	}
	got, what, err = ApplyTenant(1, nil, got, TenantChange{Key: "k", Name: ""}, who)
	if err != nil || got.Name != "" || what != "name removed" {
		t.Fatalf("got %+v %q %v", got, what, err)
	}
}

func TestApplyTenantSameNameChangesNothing(t *testing.T) {
	before := operations.Tenant{Name: "A", LastChange: &ownership.Change{By: "bob"}}
	got, what, err := ApplyTenant(1, nil, before, TenantChange{Key: "k", Name: "A"}, who)
	if err != nil || what != "" || got.LastChange.By != "bob" {
		t.Fatalf("got %+v %q %v", got, what, err)
	}
}

func TestApplyTenantStale(t *testing.T) {
	before := operations.Tenant{Name: "A", LastChange: &ownership.Change{By: "bob"}}
	_, _, err := ApplyTenant(2, ptr(int64(1)), before, TenantChange{Key: "k", Name: "B"}, who)
	var stl operations.StaleError
	if !errors.As(err, &stl) || stl.Last.By != "bob" {
		t.Fatalf("want stale, got %v", err)
	}
	// Already the name the save sets: not stale
	if _, what, err := ApplyTenant(2, ptr(int64(1)), before, TenantChange{Key: "k", Name: "A"}, who); err != nil || what != "" {
		t.Fatalf("got %q %v", what, err)
	}
}

func TestApplyTenantRefusesBadKeysAndNames(t *testing.T) {
	for _, c := range []TenantChange{
		{Key: "", Name: "A"}, {Key: "a\nb", Name: "A"}, {Key: "k", Name: "a\tb"}, {Key: "k", Name: strings.Repeat("x", MaxTenantName+1)},
	} {
		_, _, err := ApplyTenant(0, nil, operations.Tenant{}, c, who)
		if err == nil || status(t, err) != 400 {
			t.Errorf("%+v: want 400, got %v", c, err)
		}
	}
}
