package main

import (
	"context"
	"fmt"
	"time"
)

const (
	shop     = "custom/online-shop"
	testdata = "custom/testdata-demo"
)

// The windows of the incidents are made by their steps, so they begin and end during the run and the Past tab gets real times.
var (
	searchWindow = windowSpec{Name: "Search index rebuild", Reason: "Rebuilding the search index", Targets: []target{{shop, []string{"search"}}}, Duration: 3 * time.Minute}
	ordersWindow = windowSpec{Name: "Orders API deployment", Reason: "Rolling out a new Orders API version", Targets: []target{{shop, []string{"orders-api"}}}, Duration: 3 * time.Minute}
)

// windowSpec is one window to seed.
type windowSpec struct {
	Name, Reason string
	Targets      []target
	// In is when it starts after now (0: running now); Duration how long it lasts
	In, Duration time.Duration
	Repeat       map[string]any
}

type target struct {
	ModelID  string   `json:"modelId"`
	Entities []string `json:"entities,omitempty"`
}

// The windows made at once are on online-shop's resources and on testdata-demo, none on an entity an incident changes.
var windows = []windowSpec{
	{Name: "TestData node upgrade", Reason: "Upgrading the test nodes", Targets: []target{{testdata, nil}}, Duration: 3 * time.Hour},
	{Name: "Payment gateway upgrade", Reason: "The provider moves to a new API version", Targets: []target{{shop, []string{"payment-gateway"}}}, In: 30 * time.Hour, Duration: 2 * time.Hour},
	{Name: "Fraud model rollout", Reason: "A new scoring model goes live", Targets: []target{{shop, []string{"fraud-check"}}}, In: 72 * time.Hour, Duration: time.Hour},
	{Name: "Weekly storage maintenance", Reason: "Weekly cleanup and index rebuild", Targets: []target{{shop, []string{"storage"}}}, Duration: 2 * time.Hour,
		Repeat: map[string]any{"interval": 1, "unit": "week", "weekdays": []int{0}, "at": "03:00", "minutes": 120, "location": "UTC"}},
}

// seedMaintenance makes the windows that don't exist yet (by name) through the Maintenance resource; a dry run lists
// them without reading the Grafana. The short windows of the incidents are made by their steps (makeWindow).
func seedMaintenance(ctx context.Context, c *client, out *printer, dryRun bool, now time.Time) error {
	for _, w := range windows {
		if _, err := makeWindow(ctx, c, out, w, dryRun, now); err != nil {
			return err
		}
	}
	return nil
}

// makeWindow makes the window unless one of that name exists, and says which; made tells it was made.
func makeWindow(ctx context.Context, c *client, out *printer, w windowSpec, dryRun bool, now time.Time) (made bool, err error) {
	kind := windowKind(w)
	if dryRun {
		out.say("window", fmt.Sprintf("%s (%s)", w.Name, kind), "window", w.Name, "kind", kind)
		return false, nil
	}
	var list struct {
		Windows []struct {
			Name string `json:"name"`
		} `json:"windows"`
	}
	if err := c.resource(ctx, "GET", "maintenance", nil, nil, &list); err != nil {
		return false, fmt.Errorf("listing the maintenance windows: %w", err)
	}
	for _, e := range list.Windows {
		if e.Name == w.Name {
			out.say("exists", fmt.Sprintf("%s (%s)", w.Name, kind), "window", w.Name, "kind", kind)
			return false, nil
		}
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := c.resource(ctx, "POST", "maintenance", windowBody(w, now), nil, &created); err != nil {
		return false, fmt.Errorf("window %q: %w", w.Name, err)
	}
	out.say("window", fmt.Sprintf("%s (%s)", w.Name, kind), "window", w.Name, "kind", kind, "id", created.ID)
	return true, nil
}

func windowKind(w windowSpec) string {
	switch {
	case w.Repeat != nil:
		return "repeating weekly"
	case w.In > 0:
		return "upcoming"
	case w.Duration < 10*time.Minute:
		return "short, during an incident"
	}
	return "running"
}

// windowBody is the POST body of a window.
func windowBody(w windowSpec, now time.Time) map[string]any {
	b := map[string]any{"name": w.Name, "reason": w.Reason, "targets": w.Targets}
	if w.Repeat != nil {
		b["repeat"] = w.Repeat
		return b
	}
	b["start"] = now.Add(w.In).UTC().Format(time.RFC3339)
	b["duration"] = w.Duration.String()
	return b
}
