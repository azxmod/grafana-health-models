package graphlayout

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// build places the cards of the chosen order and routes the links (the rest of Graph).
func (g *graph) build(nodes []Node) Layout {
	g.placeCards()
	x, o, layers := g.x, g.o, g.layers
	// The gap above each row: VGap, or CrossGap where a link crosses a frame (its source and target are not in the same
	// models), so the bus has room to run clear of both outlines
	crossing := map[int]bool{}
	for _, e := range g.edges {
		if g.isDown(e) && g.groupBoundaries(e.Source, e.Target) > 0 {
			crossing[g.depth[e.Target]] = true
		}
	}
	if o.ContextRows { // the gap between a row of the model and a row of context crosses a frame
		hasOwn, hasContext := make([]bool, len(layers)), make([]bool, len(layers))
		for i, layer := range layers {
			for _, id := range layer {
				if g.groups.Levels(id) > 0 {
					hasContext[i] = true
				} else {
					hasOwn[i] = true
				}
			}
		}
		for i := 1; i < len(layers); i++ {
			if (hasOwn[i-1] && hasContext[i]) || (hasContext[i-1] && hasOwn[i]) {
				crossing[i] = true
			}
		}
	}
	// The gap above a row that a link from the models above arrives in has room for its lane beside the bus: a lane gap
	// more than the others, so the two read as two lines
	finGap := map[int]bool{}
	for _, e := range g.edges {
		if g.isForward(e) {
			finGap[g.depth[e.Target]] = true
		}
	}
	gapH := func(gap int) float64 {
		extra := 0.0
		if finGap[gap] {
			extra = finLaneGap
		}
		if crossing[gap] && o.CrossGap > o.VGap {
			return o.CrossGap + extra
		}
		return o.VGap + extra
	}
	margin := func(gap int) float64 {
		if crossing[gap] && o.CrossGap > o.VGap {
			return o.CrossMargin
		}
		return o.LaneMargin
	}
	layerTop := make([]float64, len(layers))
	for i := 1; i < len(layers); i++ {
		layerTop[i] = layerTop[i-1] + o.CardHeight + gapH(i)
	}
	centerY := func(id string) float64 { return layerTop[g.depth[id]] + o.CardHeight/2 }
	top := func(id string) float64 { return centerY(id) - o.CardHeight/2 }
	bottom := func(id string) float64 { return centerY(id) + o.CardHeight/2 }
	g.index = map[string]int{}
	for _, layer := range layers {
		for i, id := range layer {
			g.index[id] = i
		}
	}
	var around, across []Edge
	for _, e := range g.edges {
		switch {
		case g.isAround(e):
			around = append(around, e)
		case g.isAcross(e):
			across = append(across, e)
		}
	}

	jKey, byLane, portX, channelX := g.ports(around, across)

	// Lanes of the gap above each layer, top to bottom: the order with the fewest crossings among them is kept
	laneY := map[string]float64{}
	gaps := map[int]bool{}
	for _, e := range g.edges {
		if g.isDown(e) {
			gaps[g.depth[e.Target]] = true
		}
	}
	for _, e := range around {
		gaps[g.depth[e.Source]+1], gaps[g.depth[e.Target]] = true, true
	}
	for gap := range gaps {
		var lanes []*lane
		byKey := map[string]*lane{}
		get := func(key string) *lane {
			if l, ok := byKey[key]; ok {
				return l
			}
			l := &lane{key: key}
			byKey[key] = l
			lanes = append(lanes, l)
			return l
		}
		for _, e := range g.edges {
			from, to := g.depth[e.Source], g.depth[e.Target]
			switch {
			case g.isDown(e) && to == gap:
				l := get("bus:" + jKey(e.Source, e.Target))
				drop, entry := x[e.Source], portX[e.Source+"->"+e.Target]
				l.xs = append(l.xs, drop, entry)
				l.drops = append(l.drops, drop)
				l.entries = append(l.entries, entry)
			case slices.Contains(around, e):
				if from+1 == gap {
					l := get(g.outLane(e))
					l.xs = append(l.xs, x[e.Source], channelX[e])
					l.drops = append(l.drops, x[e.Source], channelX[e])
				}
				if to == gap {
					l, entry := get("in:"+strconv.Itoa(gap)+"|"+g.kind(e.Target)), x[e.Target]
					if g.isForward(e) { // a link from the models above has a lane of its own, above the bus, and its own entry point
						l, entry = get(g.inLane(e)), portX[e.Source+"->"+e.Target]
					}
					l.xs = append(l.xs, channelX[e], entry)
					if g.isForward(e) {
						l.drops, l.entries = append(l.drops, channelX[e]), append(l.entries, entry)
					} else {
						l.entries = append(l.entries, channelX[e], entry)
					}
				}
			}
		}
		rank := func(key string) int {
			return slices.Index([]string{"out", "fin", "bus", "in"}, key[:indexOf(key, ':')])
		}
		slices.SortStableFunc(lanes, func(a, b *lane) int {
			if d := rank(a.key) - rank(b.key); d != 0 {
				return d
			}
			if rank(a.key) == 1 || rank(a.key) == 3 {
				return cmpKeys(a.key, b.key)
			}
			return byLane(afterColon(a.key), afterColon(b.key))
		})
		orderLanes(g.ctx, lanes)
		gapTop := layerTop[min(gap, len(layers)-1)] - gapH(gap)
		if gap >= len(layers) { // the gap below the last row
			gapTop = layerTop[len(layers)-1] + o.CardHeight
		}
		// the lanes of links from the models above are the first; one slot is left empty between them and the lanes after,
		// so the two read as two lines
		fins := 0
		for fins < len(lanes) && strings.HasPrefix(lanes[fins].key, "fin:") {
			fins++
		}
		slots := len(lanes)
		if fins > 0 && fins < len(lanes) {
			slots++
		}
		for i, l := range lanes {
			slot := i
			if fins > 0 && i >= fins {
				slot++
			}
			laneY[l.key] = gapTop + margin(gap) + (gapH(gap)-2*margin(gap))*float64(slot+1)/float64(slots+1)
		}
	}

	routed := make([]RoutedEdge, len(g.edges))
	for i, e := range g.edges {
		sx, tx := x[e.Source], x[e.Target]
		switch {
		case g.isDown(e):
			l := laneY["bus:"+jKey(e.Source, e.Target)]
			entry := portX[e.Source+"->"+e.Target]
			routed[i] = RoutedEdge{Edge: e, Points: simplify([]Point{{sx, bottom(e.Source)}, {sx, l}, {entry, l}, {entry, top(e.Target)}})}
		case g.isAcross(e):
			side := -1.0
			if tx > sx {
				side = 1
			}
			y := centerY(e.Source)
			routed[i] = RoutedEdge{Edge: e, Peer: true, Points: []Point{{sx + side*o.CardWidth/2, y}, {tx - side*o.CardWidth/2, y}}}
		case !g.isAround(e):
			routed[i] = RoutedEdge{Edge: e, Points: []Point{{sx, bottom(e.Source)}, {tx, top(e.Target)}}}
		default:
			out := laneY[g.outLane(e)]
			into := laneY["in:"+strconv.Itoa(g.depth[e.Target])+"|"+g.kind(e.Target)]
			if g.isForward(e) {
				into, tx = laneY[g.inLane(e)], portX[e.Source+"->"+e.Target]
			}
			ch := channelX[e]
			routed[i] = RoutedEdge{Edge: e, Peer: g.depth[e.Source] == g.depth[e.Target], Points: simplify([]Point{
				{sx, bottom(e.Source)}, {sx, out}, {ch, out}, {ch, into}, {tx, into}, {tx, top(e.Target)}})}
		}
	}

	// Normalize so the leftmost point starts at x = 0: the cards, and the channels beside the outermost ones
	minX, maxX := math.Inf(1), math.Inf(-1)
	for _, n := range nodes {
		minX, maxX = math.Min(minX, x[n.ID]-o.CardWidth/2), math.Max(maxX, x[n.ID]+o.CardWidth/2)
	}
	for _, e := range routed {
		for _, p := range e.Points {
			minX, maxX = math.Min(minX, p[0]), math.Max(maxX, p[0])
		}
	}
	lastGap := 0
	for gap := range gaps {
		lastGap = max(lastGap, gap)
	}
	out := Layout{Width: maxX - minX, Height: math.Max(layerTop[len(layers)-1]+o.CardHeight, 0)}
	if lastGap == len(layers) { // links around that leave the last row need the gap below it
		out.Height += o.VGap
	}
	for _, n := range nodes {
		out.Nodes = append(out.Nodes, PositionedNode{Node: n, Depth: g.depth[n.ID], X: x[n.ID] - minX, Y: centerY(n.ID)})
	}
	for _, e := range routed {
		for i := range e.Points {
			e.Points[i][0] -= minX
		}
		out.Edges = append(out.Edges, e)
	}
	return out
}

func indexOf(s string, c byte) int {
	for i := range s {
		if s[i] == c {
			return i
		}
	}
	return len(s)
}
