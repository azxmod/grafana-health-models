package healthmodels

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// prefixSource owns the IDs starting with prefix and has one model, or fails to list.
type prefixSource struct {
	prefix string
	err    error
}

var _ Source = prefixSource{}

func (p prefixSource) Owns(id string) bool { return strings.HasPrefix(id, p.prefix) }
func (p prefixSource) Models(context.Context) ([]Model, error) {
	if p.err != nil {
		return nil, p.err
	}
	return []Model{{ID: p.prefix + "m", Name: "m"}}, nil
}
func (p prefixSource) ModelName(id string) string { return strings.TrimPrefix(id, p.prefix) }
func (p prefixSource) Entities(_ context.Context, modelID string) ([]Entity, error) {
	return []Entity{{Name: p.prefix + " " + modelID}}, nil
}
func (p prefixSource) Entity(_ context.Context, modelID, name string) (*Entity, error) {
	return &Entity{Name: p.prefix}, nil
}
func (p prefixSource) Relationships(context.Context, string) ([]Relationship, error) {
	return []Relationship{{Name: p.prefix}}, nil
}
func (p prefixSource) EntityHistory(context.Context, string, string, time.Time, time.Time) (string, []Transition, string, error) {
	return p.prefix, nil, p.prefix, nil
}
func (p prefixSource) SignalHistory(context.Context, string, string, string, time.Time, time.Time) ([]SignalPoint, Stats, error) {
	return []SignalPoint{{HealthState: p.prefix}}, Stats{}, nil
}

func TestSourcesPickTheOwner(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	s := Sources{prefixSource{prefix: "/"}, prefixSource{prefix: "custom/"}}
	for _, id := range []string{"/subscriptions/x/healthmodels/shop", "custom/shop"} {
		want := id[:strings.Index(id, "/")+1]
		if e, err := s.Entities(ctx, id); err != nil || e[0].Name != want+" "+id {
			t.Errorf("Entities(%q) = %v, %v; want the %q source's", id, e, err, want)
		}
		if e, err := s.Entity(ctx, id, "checkout"); err != nil || e.Name != want {
			t.Errorf("Entity(%q) = %v, %v", id, e, err)
		}
		if r, err := s.Relationships(ctx, id); err != nil || r[0].Name != want {
			t.Errorf("Relationships(%q) = %v, %v", id, r, err)
		}
		if start, _, _, err := s.EntityHistory(ctx, id, "checkout", now, now); err != nil || start != want {
			t.Errorf("EntityHistory(%q) = %q, %v", id, start, err)
		}
		if p, _, err := s.SignalHistory(ctx, id, "checkout", "latency", now, now); err != nil || p[0].HealthState != want {
			t.Errorf("SignalHistory(%q) = %v, %v", id, p, err)
		}
	}
	if n := s.ModelName("custom/shop"); n != "shop" {
		t.Errorf("ModelName = %q; want the custom source's", n)
	}
	// The first owner wins
	if src, err := (Sources{prefixSource{prefix: "c"}, prefixSource{prefix: "custom/"}}).For("custom/shop"); err != nil || src.(prefixSource).prefix != "c" {
		t.Errorf("For picked %v, %v; want the first owner", src, err)
	}
}

func TestSourcesWithoutOwner(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	s := Sources{prefixSource{prefix: "/"}}
	if s.Owns("custom/shop") || !s.Owns("/x") {
		t.Error("Owns doesn't follow the sources")
	}
	if n := s.ModelName("custom/shop"); n != "" {
		t.Errorf("ModelName without an owner = %q", n)
	}
	errs := []error{}
	_, err := s.Entities(ctx, "custom/shop")
	errs = append(errs, err)
	_, err = s.Entity(ctx, "custom/shop", "checkout")
	errs = append(errs, err)
	_, err = s.Relationships(ctx, "custom/shop")
	errs = append(errs, err)
	_, _, _, err = s.EntityHistory(ctx, "custom/shop", "checkout", now, now)
	errs = append(errs, err)
	_, _, err = s.SignalHistory(ctx, "custom/shop", "checkout", "latency", now, now)
	errs = append(errs, err)
	for i, err := range errs {
		if !errors.Is(err, ErrNoSource) || err.Error() != `no source for health model "custom/shop"` {
			t.Errorf("read %d: error %v; want ErrNoSource naming the ID", i, err)
		}
	}
	if _, err := (Sources{}).For("/x"); !errors.Is(err, ErrNoSource) {
		t.Errorf("no sources: %v", err)
	}
}

func TestSourcesModelsFromEverySource(t *testing.T) {
	ctx := context.Background()
	list, err := Sources{prefixSource{prefix: "/"}, prefixSource{prefix: "custom/"}}.Models(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "/m" || list[1].ID != "custom/m" {
		t.Fatalf("Models = %v, %v; want both sources' models in order", list, err)
	}
	// A failing source keeps the others' models and reports its error
	failed := errors.New("forbidden")
	list, err = Sources{prefixSource{prefix: "/", err: failed}, prefixSource{prefix: "custom/"}}.Models(ctx)
	if !errors.Is(err, failed) || len(list) != 1 || list[0].ID != "custom/m" {
		t.Errorf("Models = %v, %v; want the other source's model and the error", list, err)
	}
	if se := SourceErrors(err); len(se) != 1 || se[0].Source != "healthmodels.prefixSource" || err.Error() != "forbidden" {
		t.Errorf("SourceErrors = %v (%q); want the failed source, named by its type, with its message", se, err)
	}
}
