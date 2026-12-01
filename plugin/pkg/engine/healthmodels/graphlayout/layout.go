package graphlayout

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// The most a layout takes: 1000 entities and 3000 links. The layout is quadratic in places (a graph of 1000 entities
// takes seconds, 2000 over a minute), so a bigger graph is refused rather than laid out.
const (
	MaxNodes = 1000
	MaxEdges = 3000
)

// ErrTooLarge is the error of a graph over MaxNodes or MaxEdges.
var ErrTooLarge = errors.New("too large to lay out")

// CheckSize is nil for a graph the layout takes, else an error that wraps ErrTooLarge and says how many there are.
func CheckSize(nodes []Node, edges []Edge) error {
	if len(nodes) > MaxNodes || len(edges) > MaxEdges {
		return fmt.Errorf("%w: %d entities and %d links, at most %d and %d", ErrTooLarge, len(nodes), len(edges), MaxNodes, MaxEdges)
	}
	return nil
}

// Point is a place in graph units.
type Point [2]float64

// Node is what the layout takes of an entity: its ID, its title (the order of a row starts from it) and its state
// (a link to a Degraded or Unhealthy entity has lanes of its own).
type Node struct{ ID, Title, State string }

// Edge is a link from an entity to one it depends on.
type Edge struct{ Source, Target string }

// Options are the card's measures and the gaps between cards, in graph units. GroupGap is the room added between two
// neighboring cards of a row for each frame boundary between them (see Group). LaneMargin keeps the lanes of a gap
// (the buses links turn at) that far from the rows above and below it, so a lane never runs on the outline round a
// row; 0 spreads them over the whole gap. CrossGap (when larger than VGap) is the height of the gap where links cross
// a frame, with CrossMargin in place of LaneMargin there.
type Options struct {
	CardWidth, CardHeight, HGap, VGap, GroupGap, LaneMargin, CrossGap, CrossMargin float64
	// ContextRows puts the cards of nested models (Origins: kind nested) in one row below the model's last row
	ContextRows bool
	// Origins say where each card comes from (own, nested, parent): which models a card is in decides the room between
	// cards (GroupGap), the rows of the context and the gaps links cross a frame in. A card without one is the model's own.
	// An ID is never read.
	Origins []Origin
}

// PanelOptions are the graph panel's (NodeCard.tsx CARD_W and CARD_H, HealthGraphPanel.tsx; the GroupGap fits the
// outline round an opened nested model, outlines.go; the LaneMargin is its padding and a little clearance).
func PanelOptions() Options {
	return Options{CardWidth: 180, CardHeight: 64, HGap: 24, VGap: 72, GroupGap: 40, LaneMargin: 20, CrossGap: 96, CrossMargin: 32}
}

// ImageOptions are the layout's measures for the alert card's image: the cards and gaps of the panel's (PanelOptions), so a
// graph is the same shape in both, and the plain gap between rows: the room the panel keeps for outlines (LaneMargin,
// CrossGap, CrossMargin) is for the app's pages.
func ImageOptions() Options {
	p := PanelOptions()
	return Options{CardWidth: p.CardWidth, CardHeight: p.CardHeight, HGap: p.HGap, VGap: p.VGap, GroupGap: p.GroupGap}
}

// groupBoundaries is the outlines between two cards: those one is in and the other is not.
func (g *graph) groupBoundaries(a, b string) int { return g.groups.Boundaries(a, b) }

// sep is the distance between the centers of two neighboring cards of a row.
func (g *graph) sep(a, b string) float64 {
	base := g.o.CardWidth + g.o.HGap + g.o.GroupGap*float64(g.groupBoundaries(a, b))
	if g.contour == nil {
		return base
	}
	return max(base, g.contourSep(a, b))
}

// PositionedNode is a card's center and its row.
type PositionedNode struct {
	Node
	X, Y  float64
	Depth int
}

// RoutedEdge is an orthogonal polyline from the source card to the target card. Peer: both ends on the same row.
type RoutedEdge struct {
	Edge
	Points []Point
	Peer   bool
}

// Layout is the placed cards and routed links, the graph's own size in graph units (the leftmost point is at x = 0).
type Layout struct {
	Nodes         []PositionedNode
	Edges         []RoutedEdge
	Width, Height float64
}

const (
	orderSweeps = 4
	// dagSweeps: a graph with shared children, where the order is harder to settle
	dagSweeps = 16
	// maxOrders is how many orders of the rows the sweeps keep (the first is the best)
	maxOrders   = 8
	alignSweeps = 3
)

// Graph lays a graph out: the rows, their order, the cards' places and the links' routes (testdata holds graphs and what
// Graph makes of them). Depth is the shortest path from a root; the rows are ordered by barycenter sweeps and the cards
// pulled towards their parents and children, an only child (with no other parent) centered under its parent. A link one
// row down runs on the bus of its source, the one lane under it that all its links to the row below turn at, and enters
// its target at a point of its own; a link between neighbors goes straight across, any other goes around through a
// channel between cards.
func Graph(nodes []Node, edges []Edge, o Options) Layout {
	l, _ := GraphContext(context.Background(), nodes, edges, o)
	return l
}

// GraphContext is Graph for a graph of at most MaxNodes entities and MaxEdges links (else ErrTooLarge), and it stops with
// the context's error when the context is done: it checks between the sweeps, the lanes of a gap and the channels.
func GraphContext(ctx context.Context, nodes []Node, edges []Edge, o Options) (Layout, error) {
	if len(nodes) == 0 {
		return Layout{}, nil
	}
	if err := CheckSize(nodes, edges); err != nil {
		return Layout{}, err
	}
	byID := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	seen := map[string]bool{}
	var valid []Edge
	for _, e := range edges {
		key := e.Source + "\x00" + e.Target
		_, okS := byID[e.Source]
		_, okT := byID[e.Target]
		if okS && okT && e.Source != e.Target && !seen[key] {
			valid = append(valid, e)
		}
		seen[key] = true
	}
	g := &graph{ctx: ctx, o: o, byID: byID, edges: valid, depth: contextDepth(nodes, valid, o), groups: NewGroups(o.Origins, nodeIDs(nodes)),
		up: map[string][]string{}, down: map[string][]string{}, peers: map[string][]string{}}
	for _, e := range valid {
		if g.isDown(e) {
			g.down[e.Source] = append(g.down[e.Source], e.Target)
			g.up[e.Target] = append(g.up[e.Target], e.Source)
		}
	}
	for _, n := range nodes {
		d := g.depth[n.ID]
		for len(g.layers) <= d {
			g.layers = append(g.layers, nil)
		}
		g.layers[d] = append(g.layers[d], n.ID)
	}
	shared := false
	for _, n := range nodes {
		shared = shared || len(g.up[n.ID]) > 1
	}
	for _, e := range valid { // links on one row pull their ends together
		if g.depth[e.Source] == g.depth[e.Target] {
			g.peers[e.Source] = append(g.peers[e.Source], e.Target)
			g.peers[e.Target] = append(g.peers[e.Target], e.Source)
		}
	}
	sweeps := orderSweeps
	if shared {
		sweeps = dagSweeps
	}
	best := orderLayers(ctx, g.layers, g.up, g.down, g.peers, func(id string) string { return byID[id].Title }, sweeps)
	if err := ctx.Err(); err != nil {
		return Layout{}, err
	}
	g.layers = best[0]
	if g.hasNested() && !o.ContextRows {
		g.layers = g.groupedOrder(g.layers)
	}
	l := g.build(nodes)
	if err := ctx.Err(); err != nil {
		return Layout{}, err
	}
	return l, nil
}

// graph is the layout's working state.
type graph struct {
	ctx             context.Context
	o               Options
	byID            map[string]Node
	edges           []Edge
	depth           map[string]int
	layers          [][]string
	up, down, peers map[string][]string
	x               map[string]float64
	fwdGroup        map[Edge]string
	index           map[string]int
	// groups are the models each card is in
	groups Groups
	// contour is, for the card that nests a group, the group's reach to each side by row (measureContours)
	contour map[string]map[int][2]float64
}

func (g *graph) isDown(e Edge) bool { return g.depth[e.Target] == g.depth[e.Source]+1 }

func (g *graph) isAcross(e Edge) bool {
	return g.depth[e.Source] == g.depth[e.Target] && abs(g.index[e.Source]-g.index[e.Target]) == 1
}

// isAround: a link around needs the gap above its target's row; a link back to the top row has none and is drawn directly.
func (g *graph) isAround(e Edge) bool { return !g.isDown(e) && !g.isAcross(e) && g.depth[e.Target] > 0 }

// isForward: a link that drops past rows (its target is more than one row below its source): only the models above
// and the nested models below have them.
func (g *graph) isForward(e Edge) bool { return g.depth[e.Target] > g.depth[e.Source]+1 }

// outLane names the lane a link around leaves its source by: the links that drop to one target share one.
func (g *graph) outLane(e Edge) string {
	if g.isForward(e) {
		return "out:" + g.fwdGroup[e] + "|fwd"
	}
	return "out:" + e.Source + "|" + g.kind(e.Target)
}

// inLane names the lane a link from the models above arrives by, in the gap above its target's row: one per target, above
// the bus of the links one row down, so the link crosses the bus (with a hop) only on its way down to its own entry point.
func (g *graph) inLane(e Edge) string {
	return "fin:" + strconv.Itoa(g.depth[e.Target]) + "|" + e.Target
}

func (g *graph) kind(target string) string {
	if s := g.byID[target].State; s == "Degraded" || s == "Unhealthy" {
		return "f"
	}
	return "h"
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sign(f float64) int {
	switch {
	case f < 0:
		return -1
	case f > 0:
		return 1
	}
	return 0
}

// contextDepth is shortestPathDepth, except for the model page's context. The entities of the models above
// (kind parent) are all in one row on top, whatever entity of the model they nest; and with ContextRows the cards of
// the nested models are all in one row at the bottom, below the model's last row. The model itself is laid out as if
// they were not there, so its outline is one plain rectangle and the links to the context pass through it vertically.
func contextDepth(nodes []Node, edges []Edge, o Options) map[string]int {
	kind := make(map[string]string, len(o.Origins))
	for _, g := range o.Origins {
		kind[g.ID] = g.Kind
	}
	var own []Node
	var above, nested []string
	for _, n := range nodes {
		switch {
		case kind[n.ID] == KindParent:
			above = append(above, n.ID)
		case o.ContextRows && kind[n.ID] == KindNested:
			nested = append(nested, n.ID)
		default:
			own = append(own, n)
		}
	}
	if (len(above) == 0 && len(nested) == 0) || len(own) == 0 {
		return shortestPathDepth(nodes, edges)
	}
	isOwn := map[string]bool{}
	for _, n := range own {
		isOwn[n.ID] = true
	}
	var ownEdges []Edge
	for _, e := range edges {
		if isOwn[e.Source] && isOwn[e.Target] {
			ownEdges = append(ownEdges, e)
		}
	}
	depth := shortestPathDepth(own, ownEdges)
	shift, last := 0, 0
	if len(above) > 0 {
		shift = 1
	}
	for id, d := range depth {
		depth[id] = d + shift
		last = max(last, d+shift)
	}
	for _, id := range above {
		depth[id] = 0
	}
	for _, id := range nested {
		depth[id] = last + 1
	}
	return depth
}

// shortestPathDepth: an entity sits one row below its nearest parent.
func shortestPathDepth(nodes []Node, edges []Edge) map[string]int {
	children := map[string][]string{}
	hasParent := map[string]bool{}
	for _, e := range edges {
		children[e.Source] = append(children[e.Source], e.Target)
		hasParent[e.Target] = true
	}
	depth := map[string]int{}
	var frontier []string
	for _, n := range nodes {
		if !hasParent[n.ID] {
			frontier = append(frontier, n.ID)
		}
	}
	if len(frontier) == 0 { // a model that is one big cycle has no root
		frontier = []string{nodes[0].ID}
	}
	for _, id := range frontier {
		depth[id] = 0
	}
	for d := 1; len(frontier) > 0; d++ {
		var next []string
		for _, id := range frontier {
			for _, c := range children[id] {
				if _, ok := depth[c]; !ok {
					depth[c] = d
					next = append(next, c)
				}
			}
		}
		frontier = next
	}
	for _, n := range nodes {
		if _, ok := depth[n.ID]; !ok {
			depth[n.ID] = 0
		}
	}
	return depth
}

func nodeIDs(nodes []Node) []string {
	ids := make([]string, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	return ids
}
