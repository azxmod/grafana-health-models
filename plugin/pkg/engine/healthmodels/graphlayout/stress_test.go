package graphlayout

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// stressSeeds is how many random graphs the stress test lays out.
const stressSeeds = 300

// randGraph is a random tree: root -> own cards; some cards open groups (children named parent|k).
func randGraph(r *rand.Rand, maxDepth, rows int) ([]Node, []Edge) {
	var nodes []Node
	var edges []Edge
	nodes = append(nodes, Node{ID: "root"})
	var grow func(id string, nest int, rowsLeft int)
	cnt := 0
	grow = func(id string, nest int, rowsLeft int) {
		if rowsLeft == 0 {
			return
		}
		k := r.Intn(4)
		for i := 0; i < k; i++ {
			cnt++
			var c string
			if nest < maxDepth && r.Intn(3) == 0 {
				// opens a nested group under id: child id|i
				c = fmt.Sprintf("%s|%d", id, cnt)
				nodes = append(nodes, Node{ID: c})
				edges = append(edges, Edge{id, c})
				grow(c, nest+1, rowsLeft-1)
				continue
			}
			// same group as id
			if cut := lastBar(id); cut > 0 {
				c = fmt.Sprintf("%s|%d", id[:cut], cnt)
			} else {
				c = fmt.Sprintf("n%d", cnt)
			}
			nodes = append(nodes, Node{ID: c})
			edges = append(edges, Edge{id, c})
			grow(c, nest, rowsLeft-1)
		}
	}
	grow("root", 0, rows)
	return nodes, edges
}

// crossEdges adds links from an earlier card to a later one (never a cycle), so cards get a second parent.
func crossEdges(r *rand.Rand, nodes []Node, edges []Edge, n int) []Edge {
	have := map[Edge]bool{}
	for _, e := range edges {
		have[e] = true
	}
	for tries := 0; n > 0 && tries < 20*n+20 && len(nodes) > 2; tries++ {
		i, j := r.Intn(len(nodes)-1), 1+r.Intn(len(nodes)-1)
		if i >= j {
			continue
		}
		if e := (Edge{nodes[i].ID, nodes[j].ID}); !have[e] {
			have[e] = true
			edges = append(edges, e)
			n--
		}
	}
	return edges
}

func lastBar(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '|' {
			return i
		}
	}
	return -1
}

// stressCeilings are the most unrelated outlines meeting, child outlines reaching past their parent's and cards inside
// another group's outline (only in graphs with a second parent) that the random graphs may show: shallow (1 to 4 levels) and deep (6 to 10), each as trees and as graphs with second parents.
var stressCeilings = map[string]int{
	"shallow/siblingOverlap": 12, "shallow/notNested": 16,
	"shallowDAG/siblingOverlap": 128, "shallowDAG/notNested": 78, "shallowDAG/cardInOther": 48,
	"deep/siblingOverlap": 36, "deep/notNested": 31,
	"deepDAG/siblingOverlap": 277, "deepDAG/notNested": 99, "deepDAG/cardInOther": 270,
}

var stressKinds = []string{"shallow", "shallowDAG", "deep", "deepDAG"}

func TestRandomNestedGraphs(t *testing.T) {
	counts := map[string]map[string]int{}
	exs := map[string]map[string]string{}
	for _, k := range stressKinds {
		counts[k], exs[k] = map[string]int{}, map[string]string{}
	}
	for seed := int64(0); seed < stressSeeds; seed++ {
		r := rand.New(rand.NewSource(seed))
		kind := "shallow"
		var nodes []Node
		var edges []Edge
		if seed%3 == 0 {
			kind = "deep"
			depth := 6 + r.Intn(5)
			nodes, edges = randGraph(r, depth, depth+3)
			for len(nodes) > 150 {
				nodes, edges = randGraph(r, depth, depth+3)
			}
		} else {
			nodes, edges = randGraph(r, 1+r.Intn(4), 6)
		}
		if seed%2 == 1 {
			edges = crossEdges(r, nodes, edges, 1+len(nodes)/4)
			kind += "DAG"
		}
		bad, ex := counts[kind], exs[kind]
		for _, img := range []bool{false, true} {
			o := PanelOptions()
			if img {
				o = ImageOptions()
			}
			o = withPathOrigins(o, nodes)
			var l, l2 Layout
			func() {
				defer func() {
					if p := recover(); p != nil {
						bad["panic"]++
						ex["panic"] = fmt.Sprint(seed, p)
					}
				}()
				l = Graph(nodes, edges, o)
				l2 = Graph(nodes, edges, o)
			}()
			if len(l.Nodes) == 0 {
				continue
			}
			for i := range l.Nodes {
				a, b := l.Nodes[i], l2.Nodes[i]
				if a.ID != b.ID || a.X != b.X || a.Y != b.Y {
					bad["nondet"]++
					ex["nondet"] = fmt.Sprint(seed)
					break
				}
			}
			for i, a := range l.Nodes {
				if math.IsNaN(a.X) || math.IsInf(a.X, 0) {
					bad["nan"]++
					ex["nan"] = fmt.Sprint(seed)
				}
				for _, b := range l.Nodes[i+1:] {
					if a.Y == b.Y && math.Abs(a.X-b.X) < o.CardWidth+o.HGap-0.01 {
						bad["overlap"]++
						ex["overlap"] = fmt.Sprint(seed, img, a.ID, b.ID, a.X, b.X)
					}
				}
			}
			ids := make([]string, len(l.Nodes))
			for i, n := range l.Nodes {
				ids[i] = n.ID
			}
			gs := NewGroups(o.Origins, ids)
			outs := Outlines(l, o.Origins, o, false)
			byKey := map[string]Outline{}
			for _, ol := range outs {
				byKey[ol.Key] = ol
			}
			related := func(a, b string) bool {
				for cur, n := a, 0; n < 50; n++ {
					g, ok := gs.Group(cur)
					if !ok || g.Kind != KindNested {
						return false
					}
					if g.Parent == b {
						return true
					}
					cur = g.Parent
				}
				return false
			}
			for i, a := range outs {
				for _, b := range outs[i+1:] {
					if a.Key == "" || b.Key == "" || a.Key == "root" || b.Key == "root" || related(a.Key, b.Key) || related(b.Key, a.Key) {
						continue
					}
					hit := false
					for _, ra := range a.Rects {
						for _, rb := range b.Rects {
							if meets(ra, rb) {
								hit = true
							}
						}
					}
					if hit {
						bad["siblingOverlap"]++
						if len(ex["siblingOverlap"]) < 200 {
							ex["siblingOverlap"] += fmt.Sprint(seed, " ", img, " ", len(nodes), " ", a.Key, " ", b.Key, ";")
						}
					}
				}
			}
			for _, ol := range outs {
				if len(ol.Rects) == 0 {
					continue
				}
				if n := len(Union(ol.Rects)); n != 1 {
					bad["broken"]++
					ex["broken"] += fmt.Sprintf("[%d %v %q %d %d rects] ", seed, img, ol.Key, n, len(ol.Rects))
				}
				for _, id := range ol.Members {
					for _, n := range l.Nodes {
						if n.ID == id && !inPolygon(ol.Polygon, Point{n.X, n.Y}) {
							bad["cardOutsidePolygon"]++
							ex["cardOutsidePolygon"] = fmt.Sprint(seed, img, ol.Key, id)
						}
					}
				}
				g, _ := gs.Group(ol.Key)
				if p, ok := byKey[g.Parent]; ok && g.Parent != "" {
					for _, rr := range ol.Rects {
						if !coveredBy(p.Rects, grown(rr, 1)) {
							bad["notNested"]++
							ex["notNested"] = fmt.Sprint(seed, img, ol.Key, len(ol.Rects), len(p.Rects))
							break
						}
					}
				}
				// cards of other groups (not inside) inside the outline
				for _, n := range l.Nodes {
					in := false
					for _, k := range gs.In(n.ID) {
						if k == ol.Key {
							in = true
						}
					}
					if in {
						continue
					}
					c := Rect{n.X - o.CardWidth/2, n.Y - o.CardHeight/2, o.CardWidth, o.CardHeight}
					for _, rr := range ol.Rects {
						if meets(rr, c) {
							bad["cardInOther"]++
							ex["cardInOther"] = fmt.Sprint(seed, img, ol.Key, n.ID)
						}
					}
				}
			}
		}
	}
	for _, kind := range stressKinds {
		bad := counts[kind]
		for _, k := range []string{"panic", "nan", "nondet", "overlap", "broken", "cardOutsidePolygon"} {
			if bad[k] > 0 {
				t.Errorf("%s %s: %d (e.g. %s)", kind, k, bad[k], exs[kind][k])
			}
		}
		for _, k := range []string{"siblingOverlap", "notNested", "cardInOther"} {
			if ceil := stressCeilings[kind+"/"+k]; bad[k] > ceil {
				t.Errorf("%s %s: %d, at most %d (e.g. %s)", kind, k, bad[k], ceil, exs[kind][k])
			}
		}
		t.Logf("%s: child outline outside its parent %d, unrelated outlines overlapping %d", kind, bad["notNested"], bad["siblingOverlap"])
	}
}

// TestNestedGraphAtTheCaps lays out a graph of MaxNodes entities and MaxEdges links with nested groups under a deadline.
func TestNestedGraphAtTheCaps(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	nodes, edges := randGraph(r, 4, 9)
	for len(nodes) < MaxNodes {
		id := fmt.Sprintf("n%d", len(nodes)+100000)
		nodes = append(nodes, Node{ID: id})
		edges = append(edges, Edge{nodes[r.Intn(len(nodes)-1)].ID, id})
	}
	nodes = nodes[:MaxNodes]
	keep := map[string]bool{}
	for _, n := range nodes {
		keep[n.ID] = true
	}
	var in []Edge
	for _, e := range edges {
		if keep[e.Source] && keep[e.Target] {
			in = append(in, e)
		}
	}
	edges = crossEdges(r, nodes, in, MaxEdges-len(in))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l, err := GraphContext(ctx, nodes, edges, withPathOrigins(PanelOptions(), nodes))
	if err != nil {
		t.Fatalf("%d entities, %d links: %v", len(nodes), len(edges), err)
	}
	if len(l.Nodes) != len(nodes) {
		t.Errorf("%d cards placed of %d", len(l.Nodes), len(nodes))
	}
}

// inPolygon is the even-odd test of a point against a closed polygon.
func inPolygon(poly []Point, p Point) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// TestDeepFacingGroupsKeepTheirOutlinesApart nests two sibling chains levels deep, so each outline is padded by the
// levels below it and sep asks more room between facing cards than a card gap and two group gaps.
func TestDeepFacingGroupsKeepTheirOutlinesApart(t *testing.T) {
	for _, depth := range []int{1, 3, 6, 8, 10} {
		nodes := []Node{{ID: "root"}}
		var edges []Edge
		for _, side := range []string{"a", "b"} {
			// side|1 opens the first level, side|1|2 the next, and so on; each level has two cards
			prefix := side
			parent := "root"
			for lvl := 1; lvl <= depth; lvl++ {
				prefix = fmt.Sprintf("%s|%d", prefix, lvl)
				for _, c := range []string{prefix + "|x", prefix + "|y"} {
					nodes = append(nodes, Node{ID: c})
					edges = append(edges, Edge{parent, c})
				}
				parent = prefix + "|x"
				prefix += "|x"
			}
		}
		o := withPathOrigins(PanelOptions(), nodes)
		l := Graph(nodes, edges, o)
		ids := make([]string, len(l.Nodes))
		for i, n := range l.Nodes {
			ids[i] = n.ID
		}
		gs := NewGroups(o.Origins, ids)
		outs := Outlines(l, o.Origins, o, false)
		for i, a := range outs {
			for _, b := range outs[i+1:] {
				if strings.HasPrefix(a.Key, "a") == strings.HasPrefix(b.Key, "a") {
					continue
				}
				for _, ra := range a.Rects {
					for _, rb := range b.Rects {
						if meets(ra, rb) {
							t.Errorf("depth %d: outlines %q and %q meet (%d groups)", depth, a.Key, b.Key, len(gs.List()))
						}
					}
				}
			}
		}
	}
}
