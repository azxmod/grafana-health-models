package custom

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func model(name string) string {
	return "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: " + name + "\nentities:\n  - name: " + name +
		"\n  - name: web\n    signals:\n      - name: latency\n        datasource: { uid: testdata }\n        query: { scenarioId: random_walk }\n" +
		"        evaluationRules: { unhealthyRule: { operator: GreaterThan, threshold: 1 } }\nrelationships:\n  - { parent: " + name + ", child: web }\n"
}

// newSource is a source on dir whose clock the test moves.
func newSource(dir string) (*Source, *time.Time) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	s := &Source{dir: dir, Rescan: 10 * time.Second, now: func() time.Time { return now }, logged: map[string]string{}}
	return s, &now
}

func TestSourceServesTheFiles(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write(t, dir, "shop.yaml", shop)
	write(t, dir, "teams/payments.yml", model("payments"))
	write(t, dir, "README.md", "not a model")
	write(t, dir, ".hidden/x.yaml", "not: valid")
	s, _ := newSource(dir)

	list, err := s.Models(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "custom/payments" || list[1].ID != "custom/shop" {
		t.Fatalf("Models = %v, %v", list, err)
	}
	if inv := s.InvalidDefinitions(ctx); len(inv) != 0 {
		t.Errorf("InvalidDefinitions = %v", inv)
	}
	entities, err := s.Entities(ctx, "custom/shop")
	if err != nil || len(entities) != 3 || entities[0].Properties.HealthState != "Unknown" {
		t.Errorf("Entities = %v, %v", entities, err)
	}
	if e, err := s.Entity(ctx, "custom/shop", "orders-api"); err != nil || e.Properties.DisplayName != "Orders API" {
		t.Errorf("Entity = %v, %v", e, err)
	}
	if rels, err := s.Relationships(ctx, "custom/shop"); err != nil || len(rels) != 2 {
		t.Errorf("Relationships = %v, %v", rels, err)
	}
	now := time.Now()
	if start, tr, end, err := s.EntityHistory(ctx, "custom/shop", "checkout", now.Add(-time.Hour), now); err != nil ||
		start != "Unknown" || tr != nil || end != "Unknown" {
		t.Errorf("EntityHistory = %q %v %q %v", start, tr, end, err)
	}
	if p, _, err := s.SignalHistory(ctx, "custom/shop", "orders-api", "error-rate", now.Add(-time.Hour), now); err != nil || p != nil {
		t.Errorf("SignalHistory = %v, %v", p, err)
	}
	for name, read := range map[string]func() error{
		"unknown model":  func() error { _, err := s.Entities(ctx, "custom/store"); return err },
		"invalid ID":     func() error { _, err := s.Entities(ctx, "custom/../shop"); return err },
		"unknown entity": func() error { _, err := s.Entity(ctx, "custom/shop", "search"); return err },
		"unknown signal": func() error {
			_, _, err := s.SignalHistory(ctx, "custom/shop", "orders-api", "latency", now, now)
			return err
		},
	} {
		if err := read(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if s.ModelName("custom/shop") != "shop" || s.ModelName("/subscriptions/x") != "" || s.ModelName("custom/a b") != "" {
		t.Error("ModelName")
	}
}

func TestSourceReloadsChangedFilesAndKeepsTheValidOnes(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write(t, dir, "shop.yaml", shop)
	s, now := newSource(dir)
	if list, _ := s.Models(ctx); len(list) != 1 {
		t.Fatalf("Models = %v", list)
	}

	// A broken file and a second model with the same name: both left out with their errors, shop still served
	write(t, dir, "broken.yaml", strings.Replace(model("payments"), "GreaterThan", "Above", 1))
	write(t, dir, "shop2.yaml", shop)
	if list, _ := s.Models(ctx); len(list) != 1 {
		t.Errorf("read again before Rescan: %v", list)
	}
	*now = now.Add(11 * time.Second)
	list, err := s.Models(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "shop" {
		t.Errorf("Models = %v, %v; want shop only", list, err)
	}
	inv := s.InvalidDefinitions(ctx)
	if len(inv) != 2 || inv[0].Name != "broken.yaml" || !strings.HasPrefix(inv[0].Errors[0], "broken.yaml:11: entities[1].signals[0].evaluationRules.unhealthyRule.operator: \"Above\"") ||
		inv[1].Name != "shop2.yaml" || inv[1].Errors[0] != `shop2.yaml: name: the model "shop" is already defined in shop.yaml` {
		t.Errorf("InvalidDefinitions = %q", inv)
	}

	// Fixed and removed
	write(t, dir, "broken.yaml", model("payments"))
	if err := os.Remove(filepath.Join(dir, "shop2.yaml")); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(11 * time.Second)
	if list, _ := s.Models(ctx); len(list) != 2 || len(s.InvalidDefinitions(ctx)) != 0 {
		t.Errorf("after the fix: %v, %v", list, s.InvalidDefinitions(ctx))
	}
}

// A ConfigMap-style mount: the directory is a link, each file a link into a hidden directory that's swapped for a
// new one on an update. The swap is seen even when the link itself didn't change.
func TestSourceFollowsLinks(t *testing.T) {
	ctx, base := context.Background(), t.TempDir()
	mount := filepath.Join(base, "mount")
	write(t, mount, "..v1/shop.yaml", shop)
	link := func(target, name string) {
		t.Helper()
		_ = os.Remove(name)
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	link("..v1", filepath.Join(mount, "..data"))
	link("..data/shop.yaml", filepath.Join(mount, "shop.yaml"))
	dir := filepath.Join(base, "models")
	link(mount, dir)

	s, now := newSource(dir)
	if list, err := s.Models(ctx); err != nil || len(list) != 1 || list[0].Name != "shop" {
		t.Fatalf("Models through links = %v, %v", list, err)
	}
	write(t, mount, "..v2/shop.yaml", strings.Replace(shop, "displayName: Checkout", "displayName: Checkout v2", 1))
	time.Sleep(10 * time.Millisecond) // a later modification time
	link("..v2", filepath.Join(mount, "..data"))
	*now = now.Add(11 * time.Second)
	if e, err := s.Entity(ctx, "custom/shop", "checkout"); err != nil || e.Properties.DisplayName != "Checkout v2" {
		t.Errorf("after the swap: %v, %v", e, err)
	}
	// A link to nothing is an invalid definition, not a broken directory
	link("..data/gone.yaml", filepath.Join(mount, "gone.yaml"))
	*now = now.Add(11 * time.Second)
	if list, err := s.Models(ctx); err != nil || len(list) != 1 {
		t.Errorf("with a dangling link: %v, %v", list, err)
	}
	if inv := s.InvalidDefinitions(ctx); len(inv) != 1 || inv[0].Name != "gone.yaml" {
		t.Errorf("InvalidDefinitions = %v", inv)
	}
}

func TestSourceWithoutItsDirectory(t *testing.T) {
	s, _ := newSource(filepath.Join(t.TempDir(), "missing"))
	if _, err := s.Models(context.Background()); err == nil || !strings.Contains(err.Error(), "custom health models directory") {
		t.Errorf("Models = %v", err)
	}
	if _, err := s.Entities(context.Background(), "custom/shop"); err == nil {
		t.Error("Entities without the directory succeeded")
	}
}

// azureLike owns the IDs starting with "/".
type azureLike struct{ healthmodels.Source }

func (azureLike) Owns(id string) bool { return strings.HasPrefix(id, "/") }

func TestSourcesRouteCustomIDs(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write(t, dir, "shop.yaml", shop)
	s, _ := newSource(dir)
	srcs := healthmodels.Sources{azureLike{}, s}
	if src, err := srcs.For("custom/shop"); err != nil || src != s {
		t.Errorf("For(custom/shop) = %v, %v", src, err)
	}
	if e, err := srcs.Entities(ctx, "custom/shop"); err != nil || len(e) != 3 {
		t.Errorf("Entities through Sources = %v, %v", e, err)
	}
	if srcs.ModelName("custom/shop") != "shop" {
		t.Error("ModelName through Sources")
	}
	if _, err := srcs.For("shop"); err == nil {
		t.Error("an ID in no source's form has a source")
	}
}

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

func TestSourceWithoutEvaluationsIsUnknown(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shop.yaml", model("shop"))
	src, _ := newSource(dir)
	fired, err := src.FiredAlerts(context.Background(), time.Time{})
	if err != nil || len(fired) != 0 {
		t.Errorf("FiredAlerts = %v, %v", fired, err)
	}
}

// A custom signal is charted by its own datasource and query, as the file has them.
func TestSourceDataQuery(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write(t, dir, "shop.yaml", model("shop"))
	s, _ := newSource(dir)
	e, err := s.Entity(ctx, "custom/shop", "web")
	if err != nil {
		t.Fatal(err)
	}
	sig := e.Properties.SignalGroups.AllSignals()[0]
	q, err := s.DataQuery(ctx, "custom/shop", *e, sig)
	if err != nil || q.Datasource == nil || q.Datasource.UID != "testdata" || !strings.Contains(string(q.Query), "random_walk") || q.Reads || q.Note != "" {
		t.Errorf("DataQuery = %+v, %v; want the signal's datasource and query", q, err)
	}
	if q, _ := s.DataQuery(ctx, "custom/shop", *e, healthmodels.Signal{}); q.Datasource != nil || q.Note == "" {
		t.Errorf("a signal without a datasource: %+v; want a note", q)
	}
}
