package graphdraw

import (
	"image/color"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// foldedSortTitle orders the folded card after every other card of its row when the layout has nothing else to go by
// (the layout orders by title, last). The card draws its own text.
const foldedSortTitle = "\U0010FFFF"

// ring is the ring round a picked card (NodeCard.tsx: 5 out, 3 wide, radius 9).
func (p *painter) ring(pal Palette, cx, cy float64) {
	p.dash()
	p.stroke(pal.PrimaryBorder, 3)
	p.roundRect(cx-cardW/2-5, cy-cardH/2-5, cardW+10, cardH+10, 9)
}

// folded draws the card that stands for the entities of a row that didn't fit ("and 5 more, 1 unhealthy"): a count, in
// neutral colors, with no state badge. The first line is the count, the second what is failing among them.
func (p *painter) folded(pal Palette, n graph.GraphNode, x0, y0, opacity float64) {
	d := func(c color.NRGBA) color.NRGBA { return over(c, pal.Background, opacity) }
	col := stateColor("Unknown")
	p.fill(d(over(col, pal.Background, pal.FillAlpha)))
	p.roundRect(x0, y0, cardW, cardH, 6)
	p.stroke(d(col), 2)
	p.roundRect(x0, y0, cardW, cardH, 6)
	first, rest, _ := strings.Cut(n.Title, ", ")
	if rest == "" {
		p.text(first, x0+cardW/2, y0+cardH/2+5, 14, medium, d(pal.Text), alignCenter)
		return
	}
	p.text(first, x0+cardW/2, y0+cardH/2-3, 14, medium, d(pal.Text), alignCenter)
	p.text(truncate(rest, 28), x0+cardW/2, y0+cardH/2+16, 11, regular, d(pal.Text), alignCenter)
}
