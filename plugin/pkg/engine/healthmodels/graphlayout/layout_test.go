package graphlayout

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture is a file of testdata: a graph and the layout it has (UPDATE_LAYOUT_FIXTURES=1 go test writes the files
// again after a change of the layout; the diff shows what moved).
type expected struct {
	Width  float64       `json:"width"`
	Height float64       `json:"height"`
	Nodes  []fixtureNode `json:"nodes"`
	Edges  []fixtureEdge `json:"edges"`
}

type fixtureNode struct {
	ID    string  `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Depth int     `json:"depth"`
}

type fixtureEdge struct {
	Source string       `json:"source"`
	Target string       `json:"target"`
	Peer   bool         `json:"peer"`
	Points [][2]float64 `json:"points"`
	Path   string       `json:"path"`
}

type fixture struct {
	Nodes    [][3]string `json:"nodes"`
	Edges    [][2]string `json:"edges"`
	Expected expected    `json:"expected"`
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-5 }

func TestLayoutFixtures(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.json")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".json"), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var fx fixture
			if err := json.Unmarshal(raw, &fx); err != nil {
				t.Fatal(err)
			}
			var nodes []Node
			for _, n := range fx.Nodes {
				nodes = append(nodes, Node{ID: n[0], Title: n[1], State: n[2]})
			}
			var edges []Edge
			for _, e := range fx.Edges {
				edges = append(edges, Edge{Source: e[0], Target: e[1]})
			}
			got := Graph(nodes, edges, withPathOrigins(PanelOptions(), nodes))
			if os.Getenv("UPDATE_LAYOUT_FIXTURES") != "" {
				fx.Expected = expectedOf(got)
				out, err := json.MarshalIndent(fx, "", " ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(f, append(out, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := fx.Expected
			if !near(got.Width, want.Width) || !near(got.Height, want.Height) {
				t.Errorf("size %v x %v, fixture %v x %v", got.Width, got.Height, want.Width, want.Height)
			}
			if len(got.Nodes) != len(want.Nodes) || len(got.Edges) != len(want.Edges) {
				t.Fatalf("%d nodes %d edges, fixture %d and %d", len(got.Nodes), len(got.Edges), len(want.Nodes), len(want.Edges))
			}
			for i, n := range want.Nodes {
				g := got.Nodes[i]
				if g.ID != n.ID || g.Depth != n.Depth || !near(g.X, n.X) || !near(g.Y, n.Y) {
					t.Errorf("node %s at (%v, %v) row %d, fixture %s (%v, %v) row %d", g.ID, g.X, g.Y, g.Depth, n.ID, n.X, n.Y, n.Depth)
				}
			}
			for i, e := range want.Edges {
				g := got.Edges[i]
				if g.Source != e.Source || g.Target != e.Target || g.Peer != e.Peer || len(g.Points) != len(e.Points) {
					t.Errorf("edge %s->%s: %v peer %v, fixture %v peer %v", g.Source, g.Target, g.Points, g.Peer, e.Points, e.Peer)
					continue
				}
				for k, p := range e.Points {
					if !near(g.Points[k][0], p[0]) || !near(g.Points[k][1], p[1]) {
						t.Errorf("edge %s->%s point %d (%v), fixture %v", g.Source, g.Target, k, g.Points[k], p)
					}
				}
			}
			if t.Failed() {
				return // the paths follow from the points
			}
			for i, e := range want.Edges {
				// the paths are compared as numbers: the points are rounded in the file
				if p := LinkPath(got.Edges, i); !samePath(p, e.Path) {
					t.Errorf("edge %s->%s path %s, fixture %s", e.Source, e.Target, p, e.Path)
				}
			}
		})
	}
}

// samePath compares two SVG paths command by command, numbers within 1e-5.
func samePath(a, b string) bool {
	ta, tb := strings.Fields(a), strings.Fields(b)
	if len(ta) != len(tb) {
		return false
	}
	for i := range ta {
		if ta[i] == tb[i] {
			continue
		}
		pa, pb := strings.FieldsFunc(ta[i], func(r rune) bool { return r == ',' || r == 'M' || r == 'L' || r == 'A' }), strings.FieldsFunc(tb[i], func(r rune) bool { return r == ',' || r == 'M' || r == 'L' || r == 'A' })
		if len(pa) != len(pb) || len(pa) == 0 {
			return false
		}
		for k := range pa {
			var x, y float64
			if json.Unmarshal([]byte(pa[k]), &x) != nil || json.Unmarshal([]byte(pb[k]), &y) != nil || !near(x, y) {
				return false
			}
		}
	}
	return true
}

func TestShapeHeight(t *testing.T) {
	for _, c := range []struct{ levels, widest, want int }{
		{0, 0, MinHeight},
		{2, 5, MinHeight}, // wide and shallow
		{9, 1, MaxHeight}, // very deep
	} {
		if got := ShapeHeight(c.levels, c.widest); got != c.want {
			t.Errorf("ShapeHeight(%d, %d) = %d, want %d", c.levels, c.widest, got, c.want)
		}
	}
	if h := ShapeHeight(5, 5); h < MinHeight || h > MaxHeight || h%50 != 0 {
		t.Errorf("ShapeHeight(5, 5) = %d, want between the limits, a multiple of 50", h)
	}
}

func TestFitCentersTheGraph(t *testing.T) {
	l := Graph([]Node{{"a", "A", "Healthy"}, {"b", "B", "Healthy"}}, []Edge{{"a", "b"}}, PanelOptions())
	f := Fit(l)
	if f.Width != ImageWidth || f.Height < MinHeight || f.Height > MaxHeight {
		t.Fatalf("frame %dx%d", f.Width, f.Height)
	}
	left := f.OriginX
	right := float64(f.Width) - (f.OriginX + l.Width*f.Scale)
	if math.Abs(left-right) > 1e-6 {
		t.Errorf("graph is %v from the left and %v from the right", left, right)
	}
}

// expectedOf is the layout as a fixture holds it: numbers rounded to 6 places, the paths with the line jumps.
func expectedOf(l Layout) expected {
	round := func(f float64) float64 { return math.Round(f*1e6) / 1e6 }
	e := expected{Width: round(l.Width), Height: round(l.Height)}
	for _, n := range l.Nodes {
		e.Nodes = append(e.Nodes, fixtureNode{ID: n.ID, X: round(n.X), Y: round(n.Y), Depth: n.Depth})
	}
	for i, r := range l.Edges {
		pts := make([][2]float64, len(r.Points))
		for k, p := range r.Points {
			pts[k] = [2]float64{round(p[0]), round(p[1])}
		}
		e.Edges = append(e.Edges, fixtureEdge{Source: r.Source, Target: r.Target, Peer: r.Peer, Points: pts, Path: LinkPath(l.Edges, i)})
	}
	return e
}

// The entities of the models above (`~up|...`) are one row on top whatever entity of the model they nest, and the
// model is laid out below them as without them.
func TestContextRowIsAboveTheModel(t *testing.T) {
	nodes := []Node{{"root", "Root", "Healthy"}, {"a", "A", "Healthy"}, {"b", "B", "Healthy"}, {"~up|m|x", "X", "Healthy"}}
	edges := []Edge{{"root", "a"}, {"a", "b"}, {"~up|m|x", "b"}}
	l := Graph(nodes, edges, withPathOrigins(PanelOptions(), nodes))
	depth := map[string]int{}
	for _, n := range l.Nodes {
		depth[n.ID] = n.Depth
	}
	if depth["~up|m|x"] != 0 || depth["root"] != 1 || depth["a"] != 2 || depth["b"] != 3 {
		t.Errorf("depths %v, want the context on row 0 and the model from row 1", depth)
	}
}

// With ContextRows the cards of nested models are one row below the model's last row, however shallow the entity that
// nests them is.
func TestNestedModelsAreOneRowBelowTheModel(t *testing.T) {
	nodes := []Node{{"root", "Root", "Healthy"}, {"a", "A", "Healthy"}, {"b", "B", "Healthy"}, {"a|x", "X", "Healthy"}}
	edges := []Edge{{"root", "a"}, {"a", "b"}, {"a", "a|x"}}
	o := withPathOrigins(PanelOptions(), nodes)
	o.ContextRows = true
	depth := map[string]int{}
	for _, n := range Graph(nodes, edges, o).Nodes {
		depth[n.ID] = n.Depth
	}
	if depth["a|x"] != 3 || depth["b"] != 2 {
		t.Errorf("depths %v, want the nested card on row 3, below the model's last row 2", depth)
	}
}

// Links that drop past rows from two sources into one target merge into one channel at the target: their last
// points before the card are the same.
func TestForwardLinksToOneTargetMerge(t *testing.T) {
	nodes := []Node{{"root", "Root", "Healthy"}, {"a", "A", "Healthy"}, {"b", "B", "Healthy"}, {"~up|m|x", "X", "Healthy"}, {"~up|m|y", "Y", "Healthy"}}
	edges := []Edge{{"root", "a"}, {"a", "b"}, {"~up|m|x", "b"}, {"~up|m|y", "b"}}
	l := Graph(nodes, edges, withPathOrigins(PanelOptions(), nodes))
	var ends []float64
	for _, e := range l.Edges {
		if e.Target == "b" && strings.HasPrefix(e.Source, "~up|") {
			p := e.Points
			if len(p) < 2 {
				t.Fatalf("edge %s has %d points", e.Source, len(p))
			}
			ends = append(ends, p[len(p)-2][0])
		}
	}
	if len(ends) != 2 || !near(ends[0], ends[1]) {
		t.Errorf("channels at the target %v, want one shared", ends)
	}
}
