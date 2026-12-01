package tenants

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func TestLabel(t *testing.T) {
	const id = "11111111-2222-3333-4444-555555555555"
	names := map[string]operations.Tenant{"aws-prod": {Name: "AWS production"}, "blank": {}}
	for _, c := range []struct{ key, azure, want string }{
		{"aws-prod", "Azure name", "AWS production"},
		{id, "Contoso", "Contoso"},
		{id, "", ""},
		{"AAAAAAAA-2222-3333-4444-555555555555", "", ""},
		{"default", "", "Default"},
		{"blank", "", "blank"},
		{"a-key-that-is-longer-than-twenty-eight-characters", "", "a-key-that-is-longer-than-t…"},
	} {
		if got := Label(c.key, names, c.azure); got != c.want {
			t.Errorf("Label(%q, %q) = %q; want %q", c.key, c.azure, got, c.want)
		}
	}
}

// lister answers the model lists with what the test sets.
type lister struct {
	fs  []frames.Frame
	err error
}

func (l *lister) ModelLists(context.Context, map[string]any) ([]frames.Frame, error) {
	return l.fs, l.err
}

// frame is a model list: a row of model ID, tenant and Azure's name for the tenant; partial marks the union as partial.
func frame(partial bool, rows ...[3]string) []frames.Frame {
	f := frames.Frame{Cols: map[string][]any{}, Partial: partial}
	for _, r := range rows {
		f.Cols["value"] = append(f.Cols["value"], r[0])
		f.Cols["tenant"] = append(f.Cols["tenant"], r[1])
		f.Cols["tenantName"] = append(f.Cols["tenantName"], r[2])
	}
	return []frames.Frame{f}
}

func resolver(t *testing.T, l *lister) *Resolver {
	t.Helper()
	ops := operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil)
	_, err := ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Tenants = map[string]operations.Tenant{"aws-prod": {Name: "AWS production"}}
		return cur, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Resolver{Lists: l, Ops: ops}
}

var shop = [][3]string{{"custom/a", "default", ""}, {"custom/b", "aws-prod", ""}, {"/azure/c", "tenant-1", "Contoso"}}

func TestResolverSaysNothingWithOneTenant(t *testing.T) {
	r := resolver(t, &lister{fs: frame(false, [3]string{"custom/a", "default", ""}, [3]string{"custom/b", "default", ""})})
	if got := r.Text("custom/a"); got != "" {
		t.Errorf("one tenant: %q", got)
	}
}

func TestResolverNamesTheTenantOfTwoOrMore(t *testing.T) {
	r := resolver(t, &lister{fs: frame(false, shop...)})
	for id, want := range map[string]string{"custom/a": "Default", "CUSTOM/B": "AWS production", "/azure/c": "Contoso", "custom/unlisted": ""} {
		if got := r.Text(id); got != want {
			t.Errorf("Text(%q) = %q; want %q", id, got, want)
		}
	}
}

// A read that fails keeps what was read, and so does a partial union as to whether there are several tenants: the
// Tenant line does not come and go with a datasource's trouble.
func TestResolverKeepsWhatItReadThroughAFailedAndAPartialRead(t *testing.T) {
	l := &lister{fs: frame(false, shop...)}
	r := resolver(t, l)
	if r.Text("custom/b") != "AWS production" {
		t.Fatal("first read")
	}
	l.fs, l.err = nil, errors.New("down")
	r.reload(context.Background())
	if got := r.Text("custom/b"); got != "AWS production" {
		t.Errorf("after a failed read: %q", got)
	}
	// The union is partial and shows one tenant only (the datasource of the others is down): still several
	l.fs, l.err = frame(true, [3]string{"custom/a", "default", ""}), nil
	r.reload(context.Background())
	if got := r.Text("custom/a"); got != "Default" {
		t.Errorf("after a partial read: %q", got)
	}
	// A complete union with one tenant is one tenant
	l.fs = frame(false, [3]string{"custom/a", "default", ""})
	r.reload(context.Background())
	if got := r.Text("custom/a"); got != "" {
		t.Errorf("after a complete read of one tenant: %q", got)
	}
}

// A tenant ID nobody named says nothing, so a card's caption is the model alone.
func TestResolverNeverSaysAnUnnamedTenantID(t *testing.T) {
	const id = "00000000-0000-0000-0000-000000000001"
	r := resolver(t, &lister{fs: frame(false, [3]string{"/azure/x", id, ""}, [3]string{"custom/a", "default", ""})})
	if got := r.Text("/azure/x"); got != "" {
		t.Errorf("unnamed tenant ID: %q", got)
	}
	if got := r.Text("custom/a"); got != "Default" {
		t.Errorf("Default: %q", got)
	}
}

// An Azure model has its tenant's name, a custom model without tenant: is Default whatever Azure names, and a name given
// to Default is the custom model's, never the Azure model's.
func TestResolverKeepsAzureNamesToAzureModels(t *testing.T) {
	rows := [][3]string{{"/azure/c", "tenant-1", "Contoso"}, {"custom/plain", "default", ""}}
	r := resolver(t, &lister{fs: frame(false, rows...)})
	if got := r.Text("/azure/c"); got != "Contoso" {
		t.Errorf("Azure model: %q", got)
	}
	if got := r.Text("custom/plain"); got != "Default" {
		t.Errorf("custom model without tenant: %q", got)
	}
	if _, err := r.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Tenants["default"] = operations.Tenant{Name: "Shared"}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	if a, c := r.Text("/azure/c"), r.Text("custom/plain"); a != "Contoso" || c != "Shared" {
		t.Errorf("Default named: Azure %q, custom %q", a, c)
	}
}
