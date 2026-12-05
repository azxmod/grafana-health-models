package graphdraw

import (
	"bytes"
	"context"
	"image/png"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// The image is cut to the graph: a short graph is not the 1000 pixels the frame used to keep, a narrow one is no wider
// than the caption and the badge need, and neither is wider than 2000.
func TestImageIsCutToTheGraph(t *testing.T) {
	size := func(nodes []graph.GraphNode, edges []graph.GraphEdge) (int, int) {
		b, err := Draw(context.Background(), nodes, edges, Options{Caption: "online-shop"})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Width, cfg.Height
	}
	wide := []graph.GraphNode{{ID: "r", Title: "Root", State: "Healthy"}}
	var edges []graph.GraphEdge
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		wide = append(wide, graph.GraphNode{ID: id, Title: id, State: "Healthy"})
		edges = append(edges, graph.GraphEdge{Source: "r", Target: id})
	}
	w, h := size(wide, edges)
	if w < 1900 || w > 2000 || h > 600 {
		t.Errorf("a root over six entities: %dx%d, want about 2000 wide and cut to two rows", w, h)
	}
	w, h = size(wide[:2], edges[:1])
	if w != minImageWidth || h > 700 {
		t.Errorf("two entities: %dx%d, want %d wide and cut to two rows", w, h, minImageWidth)
	}
}

// A long caption doesn't run into the top row's cards: the image has room above them for it.
func TestCaptionKeepsClearOfTheCards(t *testing.T) {
	nodes := []graph.GraphNode{{ID: "r", Title: "Root", State: "Healthy"}, {ID: "a", Title: "A", State: "Healthy"}}
	edges := []graph.GraphEdge{{Source: "r", Target: "a"}}
	long := "Online shop production model · Production tenant"
	height := func(caption string) int {
		b, err := Draw(context.Background(), nodes, edges, Options{Caption: caption})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Height
	}
	// the root's card (180 units, 2 px each) is centered in the 1000 px image, so it starts at x = 320: the caption reaches past it
	if end := badgeMargin + width(long, captionText, medium); end < 320 {
		t.Fatalf("the test caption ends at %.0f, before the card", end)
	}
	if with, without := height(long), height(""); with < without+int(graphlayout.BadgeBottom)-40 {
		t.Errorf("height %d with the caption, %d without: no room kept above the cards", with, without)
	}
}
