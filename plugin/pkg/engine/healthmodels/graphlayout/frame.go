package graphlayout

import "math"

// The image's frame: the graph panel in a Grafana render of the overview dashboard filled a 2000 px wide viewport; the
// graph's box (the graph and Pad around it, HealthGraphPanel.tsx PAD) is scaled to fit the panel, centered, never beyond
// it (viewBox with preserveAspectRatio meet).
const (
	// ImageWidth is the image's width.
	ImageWidth = 2000
	// MinHeight and MaxHeight bound the image's height; the images are 2000 wide.
	MinHeight, MaxHeight = 1000, 1400
	// MaxScale is the most pixels a graph unit takes: 2, a card as wide as it is in the panel on a screen of twice the
	// pixels (a small graph is a small image, cut to it, not a few huge cards)
	MaxScale = 2.0
	// Pad is the room around the graph in its box: above the top row for the alert badges, beside the outer cards
	Pad = 12.0
	// PanelInset is what the dashboard panel keeps free around its content, on every side: its 1 px border and 8 px padding
	PanelInset = 9.0

	cardW, cardH = 180, 64
	hGap, vGap   = 24, 72
	graphPad     = 40 // padding both sides and the room for a nested model's name
)

// ShapeHeight is the image's height for a graph of levels rows whose widest row has widest entities: the height
// that fits the graph's box at the image's width, rounded up to 50 and kept between MinHeight and MaxHeight. 0 levels
// (no graph): MinHeight.
func ShapeHeight(levels, widest int) int {
	if levels <= 0 || widest <= 0 {
		return MinHeight
	}
	w := float64(widest*(cardW+hGap) + graphPad)
	h := float64(levels*cardH + (levels-1)*vGap + graphPad)
	want := int(math.Ceil(ImageWidth*h/w/50)) * 50
	return min(max(want, MinHeight), MaxHeight)
}

// Shape is the number of rows of a layout and the cards in its widest row.
func (l Layout) Shape() (levels, widest int) {
	perRow := map[int]int{}
	for _, n := range l.Nodes {
		perRow[n.Depth]++
		levels = max(levels, n.Depth+1)
		widest = max(widest, perRow[n.Depth])
	}
	return levels, widest
}

// Frame is where the graph goes in the image: a graph unit is Scale pixels and the graph's origin (its box's
// padding included) is at (OriginX, OriginY).
type Frame struct {
	Width, Height    int
	Scale            float64
	OriginX, OriginY float64
}

// The corner the image's "Powered by AzX" badge (graphdraw badge.go) takes, in pixels from the top left: a card whose
// box (its alert badge above it included) reaches into it makes Fit scale the whole graph into the image below it.
const (
	BadgeLeft, BadgeBottom = 1760.0, 70.0
	// alertBadgeRise is how far a card's alert badge sticks out above it (BADGE_H / 2)
	alertBadgeRise = 9.0
)

// Fit is the frame of a layout in an image as tall as ShapeHeight says. A graph whose top row would reach under the
// badge is fitted below BadgeBottom instead, so no card is under the badge.
func Fit(l Layout) Frame { return FitOutlines(l, nil) }

// FitOutlines is Fit for a graph that has outlines: an outline reaches past the cards' box (its padding), and the frame
// holds the box of both.
func FitOutlines(l Layout, outlines []Outline) Frame {
	levels, widest := l.Shape()
	w, h := float64(ImageWidth), float64(ShapeHeight(levels, widest))
	box := Box(l, outlines)
	f := fit(box, w, h, 0)
	if underBadge(l, f) {
		return fit(box, w, h, BadgeBottom)
	}
	return f
}

// Box is the graph's box in graph units: the layout's, widened to hold the outlines' corners (an outline reaches past the cards).
func Box(l Layout, outlines []Outline) Rect {
	x0, y0, x1, y1 := 0.0, 0.0, l.Width, l.Height
	for _, o := range outlines {
		for _, p := range o.Polygon {
			x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
		}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// fit centers the box (the graph's, with Pad round it) in the image below its top reserved pixels.
func fit(box Rect, w, h, reserved float64) Frame {
	boxW, boxH := box.Width+2*Pad, box.Height+2*Pad
	k := math.Min(MaxScale, math.Min((w-2*PanelInset)/boxW, (h-reserved-2*PanelInset)/boxH))
	return Frame{Width: ImageWidth, Height: int(h), Scale: k,
		OriginX: (w-boxW*k)/2 + (Pad-box.X)*k, OriginY: reserved + (h-reserved-boxH*k)/2 + (Pad-box.Y)*k}
}

// underBadge is whether a card of the layout, in the frame, reaches into the badge's corner.
func underBadge(l Layout, f Frame) bool {
	for _, n := range l.Nodes {
		right := f.OriginX + (n.X+cardW/2)*f.Scale
		top := f.OriginY + (n.Y-cardH/2-alertBadgeRise)*f.Scale
		if right > BadgeLeft && top < BadgeBottom {
			return true
		}
	}
	return false
}
