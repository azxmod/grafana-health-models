package graphdraw

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// The image of an alert on an entity that is not a commitment (graph.EntityView): the chain of ancestors above it,
// what depends on it on top with the many dependents folded, and the failing path below.
func TestGoldenEntityView(t *testing.T) {
	nodes := []graph.GraphNode{
		{ID: "root", Title: "Online shop", Kind: "own", State: "Unhealthy"},
		{ID: "checkout", Title: "Checkout", Kind: "own", State: "Unhealthy", Commitment: true, Icon: "UserFlow", Objective: ptr(99.5), Achieved: ptr(98)},
		{ID: "search", Title: "Product search", Kind: "own", State: "Unhealthy", Commitment: true, Icon: "UserFlow", Objective: ptr(99), Achieved: ptr(99.5)},
		{ID: "orders", Title: "Orders API", Kind: "own", State: "Unhealthy", ResourceType: "App Service", TypeIcon: "cloud"},
		{ID: "cache", Title: "Cache", Kind: "own", State: "Unhealthy", ResourceType: "Redis cache", TypeIcon: "bolt", Issues: "Evictions: 3 (> 1)", IssueState: "Unhealthy", Alerts: 1, ActiveAlerts: 1},
		{ID: "disk", Title: "Disk", Kind: "own", State: "Unhealthy", ResourceType: "Storage account", TypeIcon: "database"},
		{ID: "queue", Title: "Order queue", Kind: "own", State: "Healthy"},
	}
	edges := []graph.GraphEdge{{Source: "root", Target: "checkout"}, {Source: "root", Target: "search"}, {Source: "checkout", Target: "orders"},
		{Source: "search", Target: "orders"}, {Source: "orders", Target: "cache"}, {Source: "orders", Target: "queue"}, {Source: "cache", Target: "disk"}}
	for i := 0; i < 9; i++ {
		n := graph.GraphNode{ID: fmt.Sprintf("~up|m/%d|use", i), Title: fmt.Sprintf("Consumer %d", i), Kind: "parent", ParentKey: fmt.Sprintf("~up|m/%d", i),
			State: "Healthy", Commitment: i < 4}
		if i == 0 || i == 5 {
			n.State = "Unhealthy"
		}
		nodes = append(nodes, n)
		edges = append(edges, graph.GraphEdge{Source: n.ID, Target: "cache"})
	}
	nodes, edges, cut := graph.EntityView(nodes, edges, "cache")
	if !cut {
		t.Fatal("no view")
	}
	got, err := Draw(context.Background(), nodes, edges, Options{Theme: "dark", Focus: "cache", View: true, Caption: "Online shop · Default"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "entity-view.png")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (go test ./pkg/engine/notify/graphdraw -update writes the golden images)", err)
	}
	want, _ := png.Decode(bytes.NewReader(raw))
	have, _ := png.Decode(bytes.NewReader(got))
	if share := differing(want, have); share > 0.003 {
		t.Errorf("%.2f%% of the pixels differ from %s; if the drawing changed on purpose, run with -update and look at the image", share*100, path)
	}
}
