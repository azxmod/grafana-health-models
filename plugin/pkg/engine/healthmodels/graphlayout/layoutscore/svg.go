package layoutscore

import (
	"fmt"
	"html"
	"math"
	"strings"
)

// SVG draws a measured drawing for review: the outlines, the cards with their neutral titles, the links, and every problem spot the score found, in red with its metric. Graph units are SVG units.
func SVG(s Score, l Laid) string {
	b := content(l, true)
	const margin = 30
	head := 36.0
	x, y, w, h := b.x0-margin, b.y0-margin-head, b.w()+2*margin, b.h()+2*margin+head
	px := math.Min(1, 1900/math.Max(w, h)) // the picture is at most 1900 px on its long side
	var o strings.Builder
	fmt.Fprintf(&o, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" font-family="sans-serif"><g transform="scale(%.4f) translate(%.0f %.0f)">`+"\n", w*px, h*px, w*px, h*px, px, -x, -y)
	fmt.Fprintf(&o, `<rect x="%.0f" y="%.0f" width="%.0f" height="%.0f" fill="#fff"/>`+"\n", x, y, w, h)
	fmt.Fprintf(&o, `<text x="%.0f" y="%.0f" font-size="18" fill="#000">%s  score %.1f  scale %.2f  crossings %d  through-card %d  outline broken %d  sibling overlap %d  not nested %d  cards off group %d</text>`+"\n",
		b.x0-margin+10, b.y0-margin-head+22, html.EscapeString(l.Profile.Name), s.Total, s.Scale, s.Crossings, s.ThroughCard, s.OutlineBroken, s.SiblingOverlap, s.NotNested, s.CardsOffGroup)
	for _, ol := range l.Outlines {
		for _, q := range ol.Rects {
			fmt.Fprintf(&o, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="none" stroke="#8a8a8a" stroke-dasharray="5 3"/>`+"\n", q.X, q.Y, q.Width, q.Height)
		}
	}
	for _, e := range l.Layout.Edges {
		var pts []string
		for _, p := range e.Points {
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", p[0], p[1]))
		}
		fmt.Fprintf(&o, `<polyline points="%s" fill="none" stroke="#3b6ea8" stroke-width="1.6" stroke-opacity="0.8"/>`+"\n", strings.Join(pts, " "))
	}
	state := map[string]string{}
	title := map[string]string{}
	for _, n := range l.Profile.Fixture.Nodes {
		state[n.ID], title[n.ID] = n.State, n.Title
	}
	for _, n := range l.Layout.Nodes {
		c := cardRect(n, l.Profile.Options)
		fill := map[string]string{"Healthy": "#e3f3e0", "Degraded": "#fff1cc", "Unhealthy": "#fbd9de"}[state[n.ID]]
		if fill == "" {
			fill = "#eeeeee"
		}
		fmt.Fprintf(&o, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4" fill="%s" stroke="#444"/>`+"\n", c.x0, c.y0, c.w(), c.h(), fill)
		fmt.Fprintf(&o, `<text x="%.1f" y="%.1f" font-size="12" text-anchor="middle" fill="#222">%s</text>`+"\n", n.X, n.Y+4, html.EscapeString(title[n.ID]))
	}
	for _, sp := range s.Problems {
		fmt.Fprintf(&o, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#f00" fill-opacity="0.18" stroke="#e00" stroke-width="2"/>`+"\n", sp.Box.x0, sp.Box.y0, sp.Box.w(), sp.Box.h())
		fmt.Fprintf(&o, `<text x="%.1f" y="%.1f" font-size="11" fill="#c00" font-weight="bold">%s</text>`+"\n", sp.Box.x0, sp.Box.y0-2, html.EscapeString(sp.Metric))
	}
	o.WriteString("</g></svg>\n")
	return o.String()
}
