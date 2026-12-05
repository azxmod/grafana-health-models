package layoutscore

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

func laid(edges []graphlayout.RoutedEdge, nodes ...graphlayout.PositionedNode) Laid {
	return Laid{Profile: Profile{Options: graphlayout.PanelOptions()}, Layout: graphlayout.Layout{Nodes: nodes, Edges: edges}}
}

func link(s, t string, pts ...[2]float64) graphlayout.RoutedEdge {
	e := graphlayout.RoutedEdge{Edge: graphlayout.Edge{Source: s, Target: t}}
	for _, p := range pts {
		e.Points = append(e.Points, graphlayout.Point(p))
	}
	return e
}

func TestCrossingsAndBends(t *testing.T) {
	edges := []graphlayout.RoutedEdge{
		link("a", "b", [2]float64{0, 50}, [2]float64{100, 50}),
		link("c", "d", [2]float64{50, 0}, [2]float64{50, 100}, [2]float64{80, 100}, [2]float64{80, 120}),
		link("e", "f", [2]float64{100, 0}, [2]float64{100, 50}), // meets the end of the first: not a crossing
	}
	var s Score
	segs := segsOf(edges)
	crossings(&s, segs)
	bends(&s, edges)
	if s.Crossings != 1 {
		t.Errorf("crossings %d, want 1", s.Crossings)
	}
	if s.BendsMax != 2 || s.BendsAvg < 0.66 || s.BendsAvg > 0.67 {
		t.Errorf("bends max %d avg %v, want 2 and 2/3", s.BendsMax, s.BendsAvg)
	}
}

func TestThroughAndNearCard(t *testing.T) {
	card := graphlayout.PositionedNode{Node: graphlayout.Node{ID: "x"}, X: 100, Y: 100}
	through := link("a", "b", [2]float64{100, 0}, [2]float64{100, 200})
	near := link("a", "b", [2]float64{100 - 90 - 4, 0}, [2]float64{100 - 90 - 4, 200}) // 4 left of the card
	far := link("a", "b", [2]float64{0, 0}, [2]float64{0, 200})
	for _, c := range []struct {
		e            graphlayout.RoutedEdge
		through, nea int
	}{{through, 1, 0}, {near, 0, 1}, {far, 0, 0}} {
		l := laid([]graphlayout.RoutedEdge{c.e}, card)
		var s Score
		cards(&s, l, segsOf(l.Layout.Edges))
		if s.ThroughCard != c.through || s.NearCard != c.nea {
			t.Errorf("%v: through %d near %d, want %d and %d", c.e.Points, s.ThroughCard, s.NearCard, c.through, c.nea)
		}
	}
}

func TestParallelAndCollinear(t *testing.T) {
	// three links 6 apart over 100 long: one run; two unrelated links on one line: collinear
	edges := []graphlayout.RoutedEdge{
		link("a", "b", [2]float64{0, 10}, [2]float64{100, 10}),
		link("c", "d", [2]float64{0, 16}, [2]float64{100, 16}),
		link("e", "f", [2]float64{0, 22}, [2]float64{100, 22}),
		link("g", "h", [2]float64{0, 200}, [2]float64{100, 200}),
		link("i", "j", [2]float64{50, 200}, [2]float64{150, 200}),
		link("g", "k", [2]float64{0, 200}, [2]float64{100, 200}), // shares a source with g>h: a bus, not a problem
	}
	var s Score
	runs(&s, edges, segsOf(edges))
	if s.ParallelRuns != 1 || s.Collinear != 2 {
		t.Errorf("parallel runs %d collinear %d, want 1 and 2 (i>j with g>h and g>k)", s.ParallelRuns, s.Collinear)
	}
}

func TestFitScale(t *testing.T) {
	if got := scaleIn(rect{0, 0, 600, 200}, RefDash); got != 1 {
		t.Errorf("a small graph's scale %v, want 1 (never enlarged)", got)
	}
	if got := scaleIn(rect{0, 0, 2788, 100}, RefDash); got < 0.49 || got > 0.51 {
		t.Errorf("a wide graph's scale %v, want about 0.5", got)
	}
}

// The corpus is shapes only: neutral names, the titles' lengths and order, no file with a word the shapes were made from.
func TestCorpusIsNeutral(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(corpusDir, "*.json"))
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		if filepath.Base(f) == BaselineFile {
			continue
		}
		var fx Fixture
		if err := json.Unmarshal(raw, &fx); err != nil {
			t.Fatal(err)
		}
		for _, n := range fx.Nodes {
			for _, id := range []string{n.ID, n.ParentKey} {
				if id != "" && !(id == "root" || strings.HasPrefix(id, "e") || strings.HasPrefix(id, "n") || strings.HasPrefix(id, "p") || strings.HasPrefix(id, "up")) {
					t.Errorf("%s: name %q is not neutral", f, id)
				}
			}
			if strings.Trim(n.Title, "abcdefghijklmnopqrstuvwxyz ") != "" {
				t.Errorf("%s: title %q is not neutral", f, n.Title)
			}
		}
	}
}

func TestAnonymizeKeepsShapeAndLength(t *testing.T) {
	raw := []byte(`{"results":{"A":{"frames":[
 {"schema":{"name":"nodes","fields":[{"name":"id"},{"name":"title"},{"name":"state"},{"name":"model"},{"name":"kind"},{"name":"parentKey"}]},
  "data":{"values":[["acme-root","acme-web","pay-1"],["Zebra service","Apple store","Mid"],["Healthy","Degraded","Healthy"],["","","Acme payments"],["own","own","nested"],["","","acme-web"]]}},
 {"schema":{"name":"edges","fields":[{"name":"source"},{"name":"target"}]},"data":{"values":[["acme-root","acme-web"],["acme-web","pay-1"]]}}]}}}`)
	f, err := Anonymize(raw, "x1", ViewPage, "Acme model")
	if err != nil {
		t.Fatal(err)
	}
	g, _ := Anonymize(raw, "x1", ViewPage, "Acme model")
	if !bytes.Equal(f.Marshal(), g.Marshal()) {
		t.Error("the same answer gave two fixtures")
	}
	out := string(f.Marshal())
	for _, word := range []string{"acme", "Acme", "Zebra", "Apple", "pay-1", "Mid"} {
		if strings.Contains(out, word) {
			t.Errorf("fixture still has %q:\n%s", word, out)
		}
	}
	if f.Nodes[0].ID != "root" || f.Nodes[1].ID != "e1" || f.Nodes[2].ID != "n1" || f.Nodes[2].ParentKey != "e1" {
		t.Errorf("names %+v", f.Nodes)
	}
	if utf8.RuneCountInString(f.Nodes[0].Title) != len("Zebra service") || utf8.RuneCountInString(f.OwnLabel) != len("Acme model") ||
		utf8.RuneCountInString(f.Nodes[2].Model) != len("Acme payments") {
		t.Errorf("lengths changed: %+v %q", f.Nodes, f.OwnLabel)
	}
	if !(f.Nodes[1].Title < f.Nodes[0].Title) { // Apple store sorts before Zebra service
		t.Errorf("order of titles lost: %q %q", f.Nodes[1].Title, f.Nodes[0].Title)
	}
	if f.Nodes[1].State != "Degraded" || len(f.Edges) != 2 || f.Edges[1] != [2]string{"e1", "n1"} {
		t.Errorf("states or links changed: %+v %v", f.Nodes, f.Edges)
	}
}
