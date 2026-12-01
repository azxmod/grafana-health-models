package graphdraw

import (
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/draw"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The image is cut to the graph: its box with a margin round it, as wide as the caption and the badge need at least.
const (
	// cropMargin is the background kept round the graph's box (which has graphlayout.Pad of its own)
	cropMargin = 10.0
	// minImageWidth keeps room for the caption and the badge in a graph of one narrow column
	minImageWidth = 1000
	// minImageHeight is the shortest image
	minImageHeight = 160
	// alertBadgeRise is how far a card's alert badge sticks out above it (NodeCard.tsx BADGE_H / 2)
	alertBadgeRise = 9.0
	// badgeGapLeft is kept free between a card and the badge's words
	badgeGapLeft = 16.0
)

// cropRect is the part of the full frame the image keeps, in the frame's pixels (it may reach past the frame: the
// background fills what the drawing didn't cover): the graph's box in fr with cropMargin round it, widened to
// minImageWidth around its center. A top row card that would reach into the badge's corner of the cut image makes room
// above it (the badge is as tall as graphlayout.BadgeBottom says), and so does one under the caption at the top left.
func cropRect(fr graphlayout.Frame, box graphlayout.Rect, lay graphlayout.Layout, opts graphlayout.Options, caption string) image.Rectangle {
	k := fr.Scale
	x0 := fr.OriginX + (box.X-graphlayout.Pad)*k - cropMargin
	x1 := fr.OriginX + (box.X+box.Width+graphlayout.Pad)*k + cropMargin
	y0 := fr.OriginY + (box.Y-graphlayout.Pad)*k - cropMargin
	y1 := fr.OriginY + (box.Y+box.Height+graphlayout.Pad)*k + cropMargin
	// (a graph as wide as the frame has its margin: Pad and the frame's inset)
	x0, x1 = math.Max(x0, 0), math.Min(x1, float64(fr.Width))
	if w := x1 - x0; w < minImageWidth {
		x0, x1 = x0-(minImageWidth-w)/2, x1+(minImageWidth-w)/2
	}
	if h := y1 - y0; h < minImageHeight {
		y1 = y0 + minImageHeight
	}
	reach := badgeMargin + badgeLogo + badgeGap + width(badgeWords, badgeText, medium) + badgeGapLeft
	// the caption's end is where its text ends, cut as caption() cuts it
	captionEnd := x0
	if strings.TrimSpace(caption) != "" {
		room := (x1 - x0) - badgeMargin - badgeLogo - badgeGap - width(badgeWords, badgeText, medium) - captionGap - badgeMargin
		captionEnd = x0 + badgeMargin + math.Min(width(caption, captionText, medium), math.Max(room, 0)) + badgeGapLeft
	}
	top := math.Inf(1)
	for _, n := range lay.Nodes {
		left := fr.OriginX + (n.X-opts.CardWidth/2)*k
		right := fr.OriginX + (n.X+opts.CardWidth/2)*k
		if right > x1-reach || left < captionEnd {
			top = math.Min(top, fr.OriginY+(n.Y-opts.CardHeight/2-alertBadgeRise)*k)
		}
	}
	if top-y0 < graphlayout.BadgeBottom {
		y0 = top - graphlayout.BadgeBottom
	}
	return image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1)))
}

// crop is r of img as an image of its own, the background where r is outside img.
func crop(img *image.RGBA, r image.Rectangle, bg color.Color) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	return out
}
