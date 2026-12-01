package graphdraw

import (
	"bytes"
	"context"
	"image/color"
	"image/png"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// expandedShop is two models: "web" has the entity "pay|ments", which nests "pay" (its entities "gate|way" and "queue").
type expandedShop struct{}

func unhealthy(name string) healthmodels.Entity {
	var e healthmodels.Entity
	e.Name, e.Properties.HealthState = name, "Unhealthy"
	return e
}

func relation(parent, child string) healthmodels.Relationship {
	var r healthmodels.Relationship
	r.Properties.ParentEntityName, r.Properties.ChildEntityName = parent, child
	return r
}

func (expandedShop) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	if id == "web" {
		return []healthmodels.Entity{unhealthy("web"), unhealthy("pay|ments"), unhealthy("site"), unhealthy("le|af")}, nil
	}
	return []healthmodels.Entity{unhealthy("pay"), unhealthy("gate|way"), unhealthy("queue")}, nil
}

func (expandedShop) Relationships(_ context.Context, id string) ([]healthmodels.Relationship, error) {
	if id == "web" {
		return []healthmodels.Relationship{relation("web", "pay|ments"), relation("web", "site"), relation("site", "le|af")}, nil
	}
	return []healthmodels.Relationship{relation("pay", "gate|way"), relation("pay", "queue")}, nil
}

func (expandedShop) NestedModel(id string, e healthmodels.Entity) (string, string) {
	if id == "web" && e.Name == "pay|ments" {
		return "pay", ""
	}
	return "", ""
}

func (expandedShop) ModelName(id string) string { return id }

// The image lays out what ExpandNested made, from the kind and parent key the graph query puts on each card: the cards
// of the nested model are one outline's room apart from the model's own, however the names are written.
func TestImageKeepsExpandedModelsApart(t *testing.T) {
	x, err := healthmodels.ExpandNested(context.Background(), expandedShop{}, "web", "", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []graph.GraphNode
	var edges []graph.GraphEdge
	own := []string{"web", "pay|ments", "site", "le|af"}
	for _, n := range own {
		nodes = append(nodes, graph.GraphNode{ID: n, Title: n, State: "Unhealthy", Kind: graphlayout.KindOwn})
	}
	edges = append(edges, graph.GraphEdge{Source: "web", Target: "pay|ments"}, graph.GraphEdge{Source: "web", Target: "site"}, graph.GraphEdge{Source: "site", Target: "le|af"})
	for _, e := range x.Entities {
		nodes = append(nodes, graph.GraphNode{ID: e.Key, Title: e.Entity.Name, State: "Unhealthy", Kind: graphlayout.KindNested, ParentKey: e.Parent})
	}
	for _, e := range x.Edges {
		edges = append(edges, graph.GraphEdge{Source: e.Source, Target: e.Target})
	}
	if len(x.Entities) != 2 {
		t.Fatalf("expanded %d entities, want gate|way and queue", len(x.Entities))
	}
	ln := make([]graphlayout.Node, len(nodes))
	for i, n := range nodes {
		ln[i] = graphlayout.Node{ID: n.ID, Title: n.Title, State: n.State}
	}
	le := make([]graphlayout.Edge, len(edges))
	for i, e := range edges {
		le[i] = graphlayout.Edge{Source: e.Source, Target: e.Target}
	}
	opts := graphlayout.ImageOptions()
	opts.Origins = originsOf(nodes)
	x0 := map[string]float64{}
	with := graphlayout.Graph(ln, le, opts)
	for _, n := range with.Nodes {
		x0[n.ID] = n.X
	}
	plain := opts.CardWidth + opts.HGap
	k1, k2 := x.Entities[0].Key, x.Entities[1].Key
	if got := x0[k2] - x0[k1]; got < plain-0.01 || got > plain+0.01 {
		t.Errorf("the two cards of the nested model are %v apart, want the plain %v", got, plain)
	}
	// the model's own card le|af is in the row of the nested model's cards: the outline's room is between them
	nearest := min(abs(x0["le|af"]-x0[k1]), abs(x0["le|af"]-x0[k2]))
	if nearest < plain+opts.GroupGap-0.01 {
		t.Errorf("a card of the model itself is %v from the nested model's cards, want at least %v (a frame boundary)", nearest, plain+opts.GroupGap)
	}
	// and the image draws
	if _, err := Draw(context.Background(), nodes, edges, Options{}); err != nil {
		t.Fatal(err)
	}
}

// The image draws the polygon of the nested group's outline: a pixel on the middle of its top side has the outline's
// color, and one just outside it the background's.
func TestImageDrawsTheGroupOutline(t *testing.T) {
	nodes := []graph.GraphNode{
		{ID: "root", Title: "Root", State: "Healthy", Kind: graphlayout.KindOwn},
		{ID: "a", Title: "A", State: "Healthy", Kind: graphlayout.KindOwn},
		{ID: "a|x", Title: "X", State: "Healthy", Kind: graphlayout.KindNested, ParentKey: "a"},
		{ID: "a|y", Title: "Y", State: "Healthy", Kind: graphlayout.KindNested, ParentKey: "a"},
	}
	edges := []graph.GraphEdge{{Source: "root", Target: "a"}, {Source: "a", Target: "a|x"}, {Source: "a", Target: "a|y"}}
	data, err := Draw(context.Background(), nodes, edges, Options{Theme: "dark"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	ln := []graphlayout.Node{{ID: "root", Title: "Root", State: "Healthy"}, {ID: "a", Title: "A", State: "Healthy"}, {ID: "a|x", Title: "X", State: "Healthy"}, {ID: "a|y", Title: "Y", State: "Healthy"}}
	opts := graphlayout.ImageOptions()
	opts.Origins = originsOf(nodes)
	lay := graphlayout.Graph(ln, []graphlayout.Edge{{Source: "root", Target: "a"}, {Source: "a", Target: "a|x"}, {Source: "a", Target: "a|y"}}, opts)
	outlines := graphlayout.Outlines(lay, opts.Origins, opts, false)
	if len(outlines) != 1 || len(outlines[0].Polygon) != 4 {
		t.Fatalf("outlines = %+v, want one rectangle", outlines)
	}
	fr := graphlayout.FitOutlines(lay, outlines)
	poly := outlines[0].Polygon
	midX, topY := (poly[0][0]+poly[1][0])/2, poly[0][1]
	cut := cropRect(fr, graphlayout.Box(lay, outlines), lay, opts, "")
	px := func(x, y float64) color.Color {
		return img.At(int(fr.OriginX+x*fr.Scale)-cut.Min.X, int(fr.OriginY+y*fr.Scale)-cut.Min.Y)
	}
	pal := paletteOf("dark")
	// the dashes leave gaps: the line is on the side in some pixels along it
	on := 0
	for dx := -40.0; dx <= 40; dx += 1 {
		if c := color.NRGBAModel.Convert(px(midX+dx, topY-0.5)).(color.NRGBA); c != pal.Background {
			on++
		}
	}
	if on == 0 {
		t.Error("no pixel of the outline's top side is drawn")
	}
	if c := color.NRGBAModel.Convert(px(midX, topY-12)).(color.NRGBA); c != pal.Background {
		t.Errorf("a pixel outside the outline is %v, want the background", c)
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
