package graphlayout

import (
	"math"
	"slices"
	"strings"
)

// ports are the places the routes of the links one row down and the links around are made from: the junction of each
// source, the lane order, the entry point of each link on its target, the channel of each link around.
//
// A junction is a run of adjacent sources of a row that lead to the same targets (one bus); a target with several
// junctions above it spreads their entry points over its top edge; a link around climbs in a channel, a gap between
// two cards that no card and no link between neighbors crosses.
func (g *graph) ports(around, across []Edge) (jKey func(source, target string) string, byLane func(a, b string) int, portX map[string]float64, channelX map[Edge]float64) {
	x, o, layers := g.x, g.o, g.layers
	// Junctions: adjacent sources of a row that lead to the same targets, by their leftmost one. A junction is one bus:
	// all the links of a parent bend at the same height, whatever their targets' states.
	junction := map[string]string{}
	jKey = func(source, _ string) string { return junction[source] }
	for _, layer := range layers {
		var signatures []string
		bySignature := map[string][]string{}
		for _, source := range layer {
			targets := slices.Clone(g.down[source])
			if len(targets) > 0 {
				slices.Sort(targets)
				sig := ""
				for _, t := range targets {
					sig += t + "\x00"
				}
				if _, ok := bySignature[sig]; !ok {
					signatures = append(signatures, sig)
				}
				bySignature[sig] = append(bySignature[sig], source)
			}
		}
		for _, sig := range signatures {
			members := bySignature[sig]
			slices.SortFunc(members, func(a, b string) int { return g.index[a] - g.index[b] })
			leader := members[0]
			for i, m := range members {
				if i > 0 && g.index[m] != g.index[members[i-1]]+1 {
					leader = m
				}
				junction[m] = leader
			}
		}
	}
	byX := func(a, b string) float64 { return x[a] - x[b] }
	// Order of lanes and entry points to start from: by the leader's x, then the healthy before the failing one
	byLane = func(a, b string) int {
		if d := sign(byX(beforeBar(a), beforeBar(b))); d != 0 {
			return d
		}
		return cmpKeys(a, b)
	}

	// Entry points: a target with several junctions above it spreads them over its top edge
	portX = map[string]float64{}
	for target, sources := range g.up {
		var entries []string
		for _, s := range sources {
			if k := jKey(s, target); !slices.Contains(entries, k) {
				entries = append(entries, k)
			}
		}
		slices.SortStableFunc(entries, byLane)
		spread := math.Min(o.CardWidth*0.6, float64(len(entries)-1)*16)
		entryX := map[string]float64{}
		for i, s := range entries {
			off := 0.0
			if len(entries) > 1 {
				off = -spread/2 + float64(spread*float64(i))/float64(len(entries)-1)
			}
			entryX[s] = x[target] + off
		}
		for _, s := range sources {
			portX[s+"->"+target] = entryX[jKey(s, target)]
		}
	}

	// The channel of a link around: a gap between two cards of the rows it climbs through, the nearest to its ends that
	// no card and no link between neighbors crosses; beside the outermost cards only when no gap is free
	half := o.CardWidth/2 + o.HGap/2
	if o.ContextRows { // beside the outermost cards, inside the outline's padding: clear of both the card and the outline
		half = o.CardWidth/2 + 12
	}
	channelUse := map[float64]int{}
	channelX = map[Edge]float64{}
	// The links that drop past rows (from the models above, or to the nested models below) share one channel per
	// target and one lane out, so they read as one merged link
	forward := map[string]float64{}
	g.fwdGroup = map[Edge]string{}
	toTarget := map[string]int{}
	for _, e := range around {
		if g.isForward(e) {
			toTarget[e.Target]++
		}
	}
	groupEdges := map[string][]Edge{}
	for _, e := range around {
		if g.isForward(e) { // many sources to one target merge at the target, one source to many targets at the source
			grp := "s:" + e.Source
			if toTarget[e.Target] > 1 {
				grp = "t:" + e.Target
			}
			g.fwdGroup[e] = grp
			groupEdges[grp] = append(groupEdges[grp], e)
		}
	}
	g.forwardEntries(around, groupEdges, jKey, portX)
	for _, e := range around {
		if g.ctx.Err() != nil {
			break
		}
		fwd := g.isForward(e)
		if cx, ok := forward[g.fwdGroup[e]]; fwd && ok {
			channelX[e] = cx
			continue
		}
		// A link around climbs to a row above its source: the channel passes the rows from the target's to the
		// source's. A link that drops passes only the rows between its two ends.
		fromRow, toRow := g.depth[e.Target], g.depth[e.Source]
		if fwd {
			fromRow, toRow = g.depth[e.Source]+1, g.depth[e.Target]-1
		}
		rows := layers[fromRow : toRow+1]
		var cards []string
		for _, r := range rows {
			cards = append(cards, r...)
		}
		var crossed []Edge
		for _, a := range across {
			if g.depth[a.Source] >= fromRow && g.depth[a.Source] <= toRow {
				crossed = append(crossed, a)
			}
		}
		between := func(cx float64, a Edge) bool {
			return cx > math.Min(x[a.Source], x[a.Target]) && cx < math.Max(x[a.Source], x[a.Target])
		}
		free := func(cx float64) bool {
			for _, id := range cards {
				if math.Abs(x[id]-cx) < o.CardWidth/2+1 {
					return false
				}
			}
			return !slices.ContainsFunc(crossed, func(a Edge) bool { return between(cx, a) })
		}
		sx, tx := x[e.Source], x[e.Target]
		if fwd {
			sumS, sumT := 0.0, 0.0
			for _, m := range groupEdges[g.fwdGroup[e]] {
				sumS, sumT = sumS+x[m.Source], sumT+portX[m.Source+"->"+m.Target] // the link ends at its own entry point
			}
			n := float64(len(groupEdges[g.fwdGroup[e]]))
			sx, tx = sumS/n, sumT/n
		}
		var gapsOf []float64
		for _, row := range rows {
			for i := 1; i < len(row); i++ {
				gx := (x[row[i-1]] + x[row[i]]) / 2
				if !slices.Contains(gapsOf, gx) {
					gapsOf = append(gapsOf, gx)
				}
			}
		}
		cost := func(cx float64) float64 { return math.Abs(cx-sx) + math.Abs(cx-tx) }
		if fwd && !strings.HasPrefix(g.fwdGroup[e], "s:") { // the jog in the lane above the target is what to keep short: it then passes no stem
			cost = func(cx float64) float64 { return math.Abs(cx-tx) + 0.001*math.Abs(cx-sx) }
		}
		byCost := func(a, b float64) int { return sign(cost(a) - cost(b)) }
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, id := range cards {
			lo, hi = math.Min(lo, x[id]), math.Max(hi, x[id])
		}
		reach := half
		if fwd && !strings.HasPrefix(g.fwdGroup[e], "s:") { // a link from the models above runs clear of the cards it passes
			reach = o.CardWidth/2 + forwardClear
		}
		outer := []float64{lo - reach, hi + reach}
		slices.SortStableFunc(gapsOf, byCost)
		slices.SortStableFunc(outer, byCost)
		candidates := slices.Concat(gapsOf, outer)
		drops := fwd && strings.HasPrefix(g.fwdGroup[e], "s:")
		if drops {
			candidates = g.dropColumns(rows, sx, tx, half)
		}
		middle := candidates[0]
		if i := slices.IndexFunc(candidates, free); i >= 0 {
			middle = candidates[i]
		}
		used := channelUse[middle]
		channelUse[middle] = used + 1
		channelX[e] = middle + []float64{0, 6, -6}[used%3] // beside the channel's middle, alternating
		if drops && middle == sx {                         // straight down from the source: no offset
			channelX[e] = middle
		}
		if fwd {
			forward[g.fwdGroup[e]] = channelX[e]
		}
	}
	return jKey, byLane, portX, channelX
}

// dropColumns are the columns a link from one source that drops past rows (to the nested models below it) may take
// through the rows between, nearest first: straight down from the source, else beside the cards of those rows and in
// the gaps between them, the nearest to where the link starts and ends, left before right. A column a card is in is
// left out by the caller's free test, so the link jogs only as far as the nearest free column.
func (g *graph) dropColumns(rows [][]string, sx, tx, half float64) []float64 {
	cols := []float64{sx}
	for _, row := range rows {
		for i, id := range row {
			cols = append(cols, g.x[id]-half, g.x[id]+half)
			if i > 0 {
				cols = append(cols, (g.x[row[i-1]]+g.x[id])/2)
			}
		}
	}
	cost := func(cx float64) float64 { return math.Abs(cx-sx) + math.Abs(cx-tx) }
	cols = slices.CompactFunc(slices.SortedStableFunc(slices.Values(cols), func(a, b float64) int {
		if d := sign(cost(a) - cost(b)); d != 0 {
			return d
		}
		return sign(a - b)
	}), func(a, b float64) bool { return a == b })
	return cols
}

// finLaneGap is the height a gap gains for the lane of a link from the models above (a lane gap, routes.go).
const finLaneGap = 24.0

// forwardClear is how far from the cards of the rows it passes the channel of a link from the models above runs, beside
// the outermost one: clear of the card, inside the outline's padding.
const forwardClear = 20.0

// forwardEntries gives each group of links from the models above that ends on a target its own entry point on the
// target's top edge, beside the entries of the junctions of the links one row down into it (they spread over the edge
// as one set, left to right by where their sources are), so a link from above never joins another link's stem.
func (g *graph) forwardEntries(around []Edge, groupEdges map[string][]Edge, jKey func(source, target string) string, portX map[string]float64) {
	type entry struct {
		key  string
		from float64 // the mean x of the sources
		fwd  bool
	}
	byTarget := map[string][]entry{}
	var targets []string
	for _, e := range around {
		if !g.isForward(e) {
			continue
		}
		key := "f:" + g.fwdGroup[e]
		if _, ok := byTarget[e.Target]; !ok {
			targets = append(targets, e.Target)
		}
		if slices.ContainsFunc(byTarget[e.Target], func(en entry) bool { return en.key == key && en.fwd }) {
			continue
		}
		sum := 0.0
		for _, m := range groupEdges[g.fwdGroup[e]] {
			sum += g.x[m.Source]
		}
		byTarget[e.Target] = append(byTarget[e.Target], entry{key, sum / float64(len(groupEdges[g.fwdGroup[e]])), true})
	}
	for _, target := range targets {
		entries := byTarget[target]
		sums, counts := map[string]float64{}, map[string]int{}
		var order []string
		for _, s := range g.up[target] {
			k := jKey(s, target)
			if counts[k] == 0 {
				order = append(order, k)
			}
			sums[k], counts[k] = sums[k]+g.x[s], counts[k]+1
		}
		for _, k := range order {
			entries = append(entries, entry{k, sums[k] / float64(counts[k]), false})
		}
		slices.SortStableFunc(entries, func(a, b entry) int {
			if d := sign(a.from - b.from); d != 0 {
				return d
			}
			if a.fwd != b.fwd { // the solid stem first
				if a.fwd {
					return 1
				}
				return -1
			}
			return cmpKeys(a.key, b.key)
		})
		spread := math.Min(g.o.CardWidth*0.6, float64(len(entries)-1)*16)
		at := map[string]float64{}
		for i, en := range entries {
			off := 0.0
			if len(entries) > 1 {
				off = -spread/2 + spread*float64(i)/float64(len(entries)-1)
			}
			at[en.key] = g.x[target] + off
		}
		for _, s := range g.up[target] {
			portX[s+"->"+target] = at[jKey(s, target)]
		}
		for _, e := range around {
			if e.Target == target && g.isForward(e) {
				portX[e.Source+"->"+target] = at["f:"+g.fwdGroup[e]]
			}
		}
	}
}
