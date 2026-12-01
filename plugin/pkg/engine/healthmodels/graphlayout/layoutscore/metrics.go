package layoutscore

import (
	"math"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The measures of the metrics, in graph units.
const (
	// Clearance is how near a link may pass a card it is not attached to before it counts as near
	Clearance = 8.0
	// ParallelGap and ParallelLen: links closer than this, over this long a stretch, run parallel
	ParallelGap = 10.0
	ParallelLen = 40.0
	// ParallelMin is how many links make a run
	ParallelMin = 3
)

// Score is what one drawing of a shape measures. Lower is better in every field except the scales.
type Score struct {
	Cards int `json:"cards"`
	Links int `json:"links"`

	// Hard metrics: a change must not make any worse (baseline_test.go).
	Crossings   int `json:"crossings"`   // proper crossings of two links
	ThroughCard int `json:"throughCard"` // (link, card) pairs: a link runs through a card it is not attached to

	// The outlines, judged by the group tree (outlinecheck.go)
	OutlineBroken  int `json:"outlineBroken"`   // outline pieces beyond one, holes and pinched corners, or a polygon that is not closed and simple: not one closed simple region
	SiblingOverlap int `json:"siblingOverlaps"` // pairs of outlines, neither inside the other's group, that overlap or come nearer than OutlineClearance
	NotNested      int `json:"notNested"`       // nested groups whose outline is not strictly inside their parent group's
	CardsOffGroup  int `json:"cardsOffGroup"`   // member cards outside their outline, and cards of an unrelated group inside it

	// Soft metrics
	NearCard     int     `json:"nearCard"`        // (link, card) pairs closer than Clearance, not through
	MinClearance float64 `json:"minClearance"`    // the least distance of a link to a card it is not attached to
	BendsAvg     float64 `json:"bendsAvg"`        // bends a link has, on average
	BendsMax     int     `json:"bendsMax"`        // the most bends of a link
	ParallelRuns int     `json:"parallelRuns"`    // ParallelMin or more links within ParallelGap for over ParallelLen
	Collinear    int     `json:"collinear"`       // pairs of unrelated links (no end in common) that run on one line
	JogMax       float64 `json:"jogMax"`          // the most a nested group's center is off the card that nests it
	JoggedGroups int     `json:"joggedGroups"`    // groups off their card by over 1 unit
	Misplaced    int     `json:"misplacedGroups"` // nested groups under the column of a card other than the one that nests them
	LinkLength   float64 `json:"linkLength"`      // all the links' length

	// Size
	Scale    float64 `json:"scale"` // the headline fitted scale (the profile's panel, with the context)
	With     Size    `json:"with"`
	Without  Size    `json:"without"`
	Total    float64 `json:"total"`
	Problems []Spot  `json:"-"`
}

// Spot is a place a metric found a problem at: the gallery marks it.
type Spot struct {
	Metric string
	Box    rect
	Note   string
}

// Weights of the total, per unit of each metric (the through-card and outline problems weigh most; a lower total is better).
var Weights = []struct {
	Name   string
	Weight float64
}{
	{"throughCard", 100}, {"outlineBroken", 100}, {"siblingOverlaps", 100}, {"notNested", 100}, {"cardsOffGroup", 100}, {"misplacedGroups", 30}, {"crossings", 10}, {"collinear", 20},
	{"parallelRuns", 8}, {"nearCard", 4}, {"bendsAvg", 3}, {"bendsMax", 0.5},
	{"jogMax/10", 1}, {"linkLength/1000", 1}, {"1-scale", 50},
}

func total(s Score) float64 {
	return 100*float64(s.ThroughCard) + 100*float64(s.OutlineBroken+s.SiblingOverlap+s.NotNested+s.CardsOffGroup) + 10*float64(s.Crossings) +
		20*float64(s.Collinear) + 8*float64(s.ParallelRuns) + 4*float64(s.NearCard) + 30*float64(s.Misplaced) +
		3*s.BendsAvg + 0.5*float64(s.BendsMax) + s.JogMax/10 + s.LinkLength/1000 + 50*(1-math.Min(1, s.Scale))
}

// Measure lays out and scores one profile.
func Measure(p Profile) (Score, Laid, error) {
	l, err := Lay(p)
	if err != nil {
		return Score{}, l, err
	}
	s := Score{Cards: len(l.Layout.Nodes), Links: len(l.Layout.Edges)}
	s.With, s.Without = sizeOf(l, true), sizeOf(l, false)
	s.Scale = headline(l, s.With)
	segs := segsOf(l.Layout.Edges)
	edges := l.Layout.Edges

	crossings(&s, segs)
	cards(&s, l, segs)
	bends(&s, edges)
	runs(&s, edges, segs)
	outlines(&s, l)
	jogs(&s, l)
	for _, sg := range segs {
		s.LinkLength += sg.length()
	}

	s.Total = total(s)
	return s, l, nil
}

func crossings(s *Score, segs []seg) {
	for _, a := range segs {
		if !a.horizontal() {
			continue
		}
		for _, b := range segs {
			if !b.vertical() || a.link == b.link {
				continue
			}
			lo, hi := a.extent()
			vlo, vhi := b.extent()
			if b.x0 > lo+eps && b.x0 < hi-eps && a.y0 > vlo+eps && a.y0 < vhi-eps {
				s.Crossings++
				s.Problems = append(s.Problems, Spot{"crossing", rect{b.x0 - 5, a.y0 - 5, b.x0 + 5, a.y0 + 5}, ""})
			}
		}
	}
}

func cards(s *Score, l Laid, segs []seg) {
	o := l.Profile.Options
	s.MinClearance = math.Inf(1)
	type pair struct{ link, card int }
	through, near := map[pair]bool{}, map[pair]float64{}
	for _, sg := range segs {
		e := l.Layout.Edges[sg.link]
		for ci, n := range l.Layout.Nodes {
			if n.ID == e.Source || n.ID == e.Target {
				continue
			}
			c := cardRect(n, o)
			p := pair{sg.link, ci}
			if meets(sg.box(), c) {
				through[p] = true
				continue
			}
			d := distance(sg.box(), c)
			s.MinClearance = math.Min(s.MinClearance, d)
			if d < Clearance {
				if old, ok := near[p]; !ok || d < old {
					near[p] = d
				}
			}
		}
	}
	if len(through) > 0 {
		s.MinClearance = 0
	}
	if math.IsInf(s.MinClearance, 1) {
		s.MinClearance = 0
	}
	for p := range through {
		s.ThroughCard++
		s.Problems = append(s.Problems, Spot{"throughCard", cardRect(l.Layout.Nodes[p.card], o), linkName(l, p.link)})
	}
	for p := range near {
		if !through[p] {
			s.NearCard++
			s.Problems = append(s.Problems, Spot{"nearCard", cardRect(l.Layout.Nodes[p.card], o).grow(Clearance), linkName(l, p.link)})
		}
	}
}

func linkName(l Laid, i int) string { return l.Layout.Edges[i].Source + ">" + l.Layout.Edges[i].Target }

func bends(s *Score, edges []graphlayout.RoutedEdge) {
	total := 0
	for _, e := range edges {
		n := 0
		prev := ""
		for k := 0; k+1 < len(e.Points); k++ {
			sg := seg{0, e.Points[k][0], e.Points[k][1], e.Points[k+1][0], e.Points[k+1][1]}
			dir := ""
			switch {
			case sg.horizontal():
				dir = "h"
			case sg.vertical():
				dir = "v"
			default:
				continue
			}
			if prev != "" && dir != prev {
				n++
			}
			prev = dir
		}
		total += n
		s.BendsMax = max(s.BendsMax, n)
	}
	if len(edges) > 0 {
		s.BendsAvg = float64(total) / float64(len(edges))
	}
}

// runs finds the links that run parallel and the unrelated ones on one line.
func runs(s *Score, edges []graphlayout.RoutedEdge, segs []seg) {
	parent := make([]int, len(segs))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	type pair struct{ a, b int }
	seen := map[pair]bool{}
	for i, a := range segs {
		for j := i + 1; j < len(segs); j++ {
			b := segs[j]
			if a.link == b.link || a.horizontal() != b.horizontal() {
				continue
			}
			lo, hi := a.extent()
			blo, bhi := b.extent()
			ov := overlap(lo, hi, blo, bhi)
			off := math.Abs(a.across() - b.across())
			switch {
			case off < 0.5 && ov > 1:
				ea, eb := edges[a.link], edges[b.link]
				p := pair{min(a.link, b.link), max(a.link, b.link)}
				if ea.Source != eb.Source && ea.Target != eb.Target && !seen[p] {
					seen[p] = true
					s.Collinear++
					s.Problems = append(s.Problems, Spot{"collinear", a.box().grow(3), linkNameE(ea) + " / " + linkNameE(eb)})
				}
			case off <= ParallelGap && ov > ParallelLen:
				parent[find(i)] = find(j)
			}
		}
	}
	comp := map[int]map[int]bool{}
	box := map[int]rect{}
	for i, sg := range segs {
		r := find(i)
		if comp[r] == nil {
			comp[r] = map[int]bool{}
			box[r] = sg.box()
		}
		comp[r][sg.link] = true
		b, c := box[r], sg.box()
		box[r] = rect{math.Min(b.x0, c.x0), math.Min(b.y0, c.y0), math.Max(b.x1, c.x1), math.Max(b.y1, c.y1)}
	}
	roots := make([]int, 0, len(comp))
	for r := range comp {
		roots = append(roots, r)
	}
	slices.Sort(roots)
	for _, r := range roots {
		if len(comp[r]) >= ParallelMin {
			s.ParallelRuns++
			s.Problems = append(s.Problems, Spot{"parallel", box[r].grow(3), ""})
		}
	}
}

func linkNameE(e graphlayout.RoutedEdge) string { return e.Source + ">" + e.Target }

// jogs measures how far each nested group is off the card that nests it.
func jogs(s *Score, l Laid) {
	at := map[string]graphlayout.PositionedNode{}
	for _, n := range l.Layout.Nodes {
		at[n.ID] = n
	}
	tree := groupsOf(l)
	for _, ol := range l.Outlines {
		opener, ok := at[ol.Key]
		if gr, found := tree.Group(ol.Key); !found || gr.Kind != graphlayout.KindNested || !ok || len(ol.Rects) == 0 {
			continue
		}
		x0, x1 := math.Inf(1), math.Inf(-1)
		for _, q := range ol.Rects {
			x0, x1 = math.Min(x0, q.X), math.Max(x1, q.X+q.Width)
		}
		d := math.Abs(opener.X - (x0+x1)/2)
		s.JogMax = math.Max(s.JogMax, d)
		// under the column of another card: the group's center is within a card's width of a card above the group that is not its opener
		for _, n := range l.Layout.Nodes {
			if n.ID != ol.Key && n.Y < ol.Rects[0].Y && math.Abs(n.X-(x0+x1)/2) < l.Profile.Options.CardWidth/2 &&
				math.Abs(opener.X-(x0+x1)/2) >= l.Profile.Options.CardWidth/2 {
				s.Misplaced++
				s.Problems = append(s.Problems, Spot{"misplacedGroup", rect{x0, ol.Rects[0].Y, x1, ol.Rects[0].Y + 30}, ol.Key + " under " + n.ID})
				break
			}
		}
		if d > 1 {
			s.JoggedGroups++
			s.Problems = append(s.Problems, Spot{"jog", rect{math.Min(opener.X, (x0+x1)/2), opener.Y, math.Max(opener.X, (x0+x1)/2), opener.Y + 40}, ol.Key})
		}
	}
}
