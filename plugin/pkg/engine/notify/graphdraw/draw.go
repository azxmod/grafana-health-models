package graphdraw

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sync"
	"time"

	"golang.org/x/image/draw"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

const (
	// layoutTimeout is how long the layout of one image may take; a model over graphlayout.MaxNodes is not drawn
	layoutTimeout = 10 * time.Second

	healthyLinkOpacity = 0.65 // HEALTHY_LINK_OPACITY
	dimmedOpacity      = 0.25 // DIMMED: cards and links outside the focused entity's part of the graph
)

// Options say how an image is drawn.
type Options struct {
	// Theme is "dark" or "light" (rendering.ThemeDark, rendering.ThemeLight); anything else is dark
	Theme string
	// Focus is the entity whose part of the graph (it, what it depends on and its path to the root) stays at full
	// strength, the rest is dimmed; "": nothing is dimmed
	Focus string
	// View is the view of an entity that is not a commitment (graph.EntityView): every card kept is what the entity
	// depends on or what depends on it, so none is dimmed (links of one row count upward in the focus), and the focused
	// entity has the ring of a picked card
	View bool
	// Caption is the text at the top left (Caption(model, tenant)); "": none
	Caption string
}

// originsOf says where each card comes from (the graph query's kind and parentKey): the layout keeps the models of an
// expanded graph apart by them, never by reading an ID.
func originsOf(nodes []graph.GraphNode) []graphlayout.Origin {
	origins := make([]graphlayout.Origin, len(nodes))
	for i, n := range nodes {
		origins[i] = graphlayout.Origin{ID: n.ID, Kind: n.Kind, Parent: n.ParentKey}
	}
	return origins
}

// drawing is one image at a time: the shaping of text is not shared between goroutines, and an image takes about
// 60 ms (BenchmarkDraw).
var drawing sync.Mutex

// Version is the drawing's version: part of the image cache key (images.graphKey), so a change in how a graph is drawn
// redraws the images of open cards. Raise it with such a change.
const Version = 6

// Draw is the graph image of a graph as PNG bytes with a 256-color palette (a drawing that waits for its turn after ctx ended doesn't run):
// at most 2000 pixels wide, cut to the graph's box with a margin (crop.go).
func Draw(ctx context.Context, nodes []graph.GraphNode, edges []graph.GraphEdge, o Options) ([]byte, error) {
	if len(nodes) == 0 {
		return nil, errors.New("no entities to draw")
	}
	if err := loadFonts(); err != nil {
		return nil, err
	}
	lnodes := make([]graphlayout.Node, len(nodes))
	opts := graphlayout.ImageOptions()
	byID := make(map[string]graph.GraphNode, len(nodes))
	for i, n := range nodes {
		title := n.Title
		if title == "" {
			title = n.ID
		}
		if n.Folded {
			title = foldedSortTitle // a folded card is last in its row when nothing else decides
		}
		lnodes[i] = graphlayout.Node{ID: n.ID, Title: title, State: normalState(n.State)}
		byID[n.ID] = n
	}
	ledges := make([]graphlayout.Edge, len(edges))
	for i, e := range edges {
		ledges[i] = graphlayout.Edge{Source: e.Source, Target: e.Target}
	}
	opts.Origins = originsOf(nodes)
	lctx, cancel := context.WithTimeout(ctx, layoutTimeout)
	defer cancel()
	lay, err := graphlayout.GraphContext(lctx, lnodes, ledges, opts)
	if err != nil {
		return nil, fmt.Errorf("the graph is not drawn: %w", err)
	}
	outlines := graphlayout.Outlines(lay, opts.Origins, opts, false)
	fr := graphlayout.FitOutlines(lay, outlines)

	drawing.Lock()
	defer drawing.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pal := paletteOf(o.Theme)
	img := image.NewRGBA(image.Rect(0, 0, fr.Width, fr.Height))
	bg := pal.Background
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	p := &painter{img: img, k: fr.Scale, ox: fr.OriginX, oy: fr.OriginY}

	state := make(map[string]string, len(lay.Nodes))
	for _, n := range lay.Nodes {
		state[n.ID] = n.State
	}
	focused := focusSet(o.Focus, lay, o.View)
	dim := func(ids ...string) float64 {
		if len(focused) == 0 {
			return 1
		}
		for _, id := range ids {
			if !focused[id] {
				return dimmedOpacity
			}
		}
		return 1
	}
	// The outline of each group of an expanded graph, outermost first: the polygon the layout made of it (the panel
	// draws the same, with the same corner radius), stroked dashed and then filled with the background, so only its
	// outside keeps the line.
	for _, ol := range outlines {
		path := graphlayout.RoundedPath(ol.Polygon, graphlayout.CornerRadius)
		p.stroke(pal.Outline, 2)
		p.dash(5, 4)
		p.svg(path, 0, 0, 1)
		p.dash()
		p.fill(pal.Background)
		p.svg(path, 0, 0, 1)
	}
	// The links, the failing ones last, so they are on top. Links of one opacity are drawn opaque on a layer that is
	// laid over the image once with that opacity, so a stretch several links share looks like a single link.
	layer := image.NewRGBA(img.Bounds())
	for pass := 0; pass < 2; pass++ {
		byAlpha := map[float64][]int{}
		var alphas []float64
		for i, e := range lay.Edges {
			target := state[e.Target]
			if (target == "Degraded" || target == "Unhealthy") != (pass == 1) {
				continue
			}
			a := dim(e.Source, e.Target)
			if pass == 0 && target != "Unknown" {
				a *= healthyLinkOpacity
			}
			if byID[e.Target].Subtitle == "Suppressed" {
				a *= suppressedFactor
			}
			if _, ok := byAlpha[a]; !ok {
				alphas = append(alphas, a)
			}
			byAlpha[a] = append(byAlpha[a], i)
		}
		slices.Sort(alphas) // the stronger on top
		for _, a := range alphas {
			clear(layer.Pix)
			p.img = layer
			for _, i := range byAlpha[a] {
				e := lay.Edges[i]
				target := state[e.Target]
				p.caps(false)
				p.dashFromEnd(true)
				p.stroke(stateColor(target), 2)
				if isReduced(byID[e.Target].Subtitle) {
					p.dash(impactDashOn, impactDashOff)
				} else if dashedLink(target, byID[e.Source], byID[e.Target]) {
					p.dash(6, 4)
				} else {
					p.dash()
				}
				p.svg(graphlayout.LinkPath(lay.Edges, i), 0, 0, 1)
			}
			p.img = img
			mask := image.NewUniform(color.Alpha{A: uint8(math.Round(a * 255))})
			draw.DrawMask(img, img.Bounds(), layer, image.Point{}, mask, image.Point{}, draw.Over)
		}
	}
	p.dash()
	p.dashFromEnd(false)
	// The impact's label beside the last stretch of a Limited or Suppressed child's link, one per child
	labeled := map[string]bool{}
	for _, e := range lay.Edges {
		n := byID[e.Target]
		if !isReduced(n.Subtitle) || labeled[e.Target] {
			continue
		}
		if x, y, ok := impactLabelAt(e.Points); ok {
			labeled[e.Target] = true
			p.text(n.Subtitle, x, y, impactLabelSize, regular, over(pal.Text, pal.Background, dim(e.Source, e.Target)), alignLeft)
		}
	}
	for _, n := range lay.Nodes {
		if o.View && n.ID == o.Focus {
			p.ring(pal, n.X, n.Y)
		}
		p.card(pal, byID[n.ID], n.State, n.X, n.Y, n.Depth, dim(n.ID))
	}

	// The image is the graph and a margin, not the frame's whole canvas; the badge and the caption go on the cut image
	img = crop(img, cropRect(fr, graphlayout.Box(lay, outlines), lay, opts, o.Caption), bg)
	badge(img, pal)
	caption(img, pal, o.Caption)
	return encode(img)
}

func normalState(s string) string {
	switch s {
	case "Healthy", "Degraded", "Unhealthy":
		return s
	}
	return "Unknown"
}

// focusSet is src/panel/focus.ts focusSet: the entity, everything it depends on and the path up to the root. Peer
// links count downwards only. Empty without a focus or when the entity isn't in the graph.
func focusSet(focus string, l graphlayout.Layout, peers bool) map[string]bool {
	found := false
	for _, n := range l.Nodes {
		found = found || n.ID == focus
	}
	if focus == "" || !found {
		return nil
	}
	out := map[string]bool{}
	walk := func(next func(id string) []string) {
		seen := map[string]bool{focus: true}
		queue := []string{focus}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			for _, n := range next(id) {
				if !seen[n] {
					seen[n] = true
					queue = append(queue, n)
				}
			}
		}
		for id := range seen {
			out[id] = true
		}
	}
	walk(func(id string) (r []string) {
		for _, e := range l.Edges {
			if e.Source == id {
				r = append(r, e.Target)
			}
		}
		return
	})
	walk(func(id string) (r []string) {
		for _, e := range l.Edges {
			if e.Target == id && (peers || !e.Peer) {
				r = append(r, e.Source)
			}
		}
		return
	})
	return out
}
