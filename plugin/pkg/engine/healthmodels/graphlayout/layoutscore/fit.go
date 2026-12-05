package layoutscore

import (
	"math"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The reference panels the fitted scale is measured at (screen pixels): the model page's graph in a 1512x808 window
// at the half split and at the 72 % split, and a dashboard panel.
var (
	RefPageHalf = Ref{"1200x434", 1200, 434}
	RefPage72   = Ref{"1200x580", 1200, 580}
	RefDash     = Ref{"1400x650", 1400, 650}
	Refs        = []Ref{RefPageHalf, RefPage72, RefDash}
)

// Ref is a reference panel.
type Ref struct {
	Name string
	W, H float64
}

// fitPad is the room round the content in the panel's fit (src/panel/fit.ts PAD).
const fitPad = 12.0

// ownPad is the room round the model's own cards when they are the whole content (the model's outline).
const ownPad = 24.0

// content is the box of what the fit shows: the cards and the outlines' rectangles; without the context, only the model's
// own cards (the nested models below and the models above are left out, as when the view is fitted to the model alone).
func content(l Laid, withContext bool) rect {
	f := l.Profile.Fixture
	own := map[string]bool{}
	for _, n := range f.Nodes {
		if isOwn(n.Kind) {
			own[n.ID] = true
		}
	}
	r := rect{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	add := func(a rect) {
		r = rect{math.Min(r.x0, a.x0), math.Min(r.y0, a.y0), math.Max(r.x1, a.x1), math.Max(r.y1, a.y1)}
	}
	for _, n := range l.Layout.Nodes {
		if withContext || own[n.ID] {
			c := cardRect(n, l.Profile.Options)
			if !withContext {
				c = c.grow(ownPad)
			}
			add(c)
		}
	}
	if withContext {
		for _, o := range l.Outlines {
			for _, q := range o.Rects {
				add(fromOutline(q))
			}
		}
	}
	if math.IsInf(r.x0, 1) {
		return rect{}
	}
	return r
}

// scaleIn is the scale the panel's fit gives a box in a reference panel: the whole box shown, never enlarged (scale at most 1).
func scaleIn(b rect, ref Ref) float64 {
	if b.w() <= 0 || b.h() <= 0 {
		return 1
	}
	return math.Min(1, math.Min(ref.W/(b.w()+2*fitPad), ref.H/(b.h()+2*fitPad)))
}

// Size is a content box's size and the fitted scale at each reference panel.
type Size struct {
	Width  float64            `json:"width"`
	Height float64            `json:"height"`
	Scales map[string]float64 `json:"scales"`
}

func sizeOf(l Laid, withContext bool) Size {
	b := content(l, withContext)
	s := Size{Width: b.w(), Height: b.h(), Scales: map[string]float64{}}
	for _, ref := range Refs {
		s.Scales[ref.Name] = scaleIn(b, ref)
	}
	return s
}

// headline is the scale the profile's labels are placed at and the score counts: the page at the half split with its
// context, the dashboard at its panel, the image at the frame it is fitted in.
func headline(l Laid, withContext Size) float64 {
	switch {
	case l.Profile.Image:
		return graphlayout.Fit(l.Layout).Scale
	case l.Profile.Own:
		return withContext.Scales[RefPageHalf.Name]
	}
	return withContext.Scales[RefDash.Name]
}
