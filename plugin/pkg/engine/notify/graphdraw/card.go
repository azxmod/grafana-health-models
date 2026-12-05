package graphdraw

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// The card's measures (src/panel/components/NodeCard.tsx).
const (
	cardW, cardH = 180.0, 64.0
	headerH      = 38.0
	badgeH       = 18.0
	// lineChars is the characters the card's footer holds after the state badge (three fewer after an impact badge)
	lineChars = 25
)

var white = rgb(255, 255, 255)

// objectivePct is a health objective as it was set (99.999 stays 99.999), to four decimals at most.
func objectivePct(v float64) string { return strconv.FormatFloat(math.Round(v*1e4)/1e4, 'f', -1, 64) }

// achievedPct is the achieved share on a card: as many decimals as the objective shows (objectivePct), at least one, never
// rounded up (an objective missed by a hair never reads as met): 97.6 against 99.5, 99.998 against 99.999.
func achievedPct(v, objective float64) string {
	d := 1
	if _, frac, ok := strings.Cut(objectivePct(objective), "."); ok && len(frac) > d {
		d = len(frac)
	}
	f := math.Pow10(d)
	return strconv.FormatFloat(math.Floor(v*f)/f, 'f', -1, 64)
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

func isReduced(impact string) bool { return impact == "Limited" || impact == "Suppressed" }

// card draws one entity's card (NodeCard.tsx) centered at (cx, cy); depth 0 is the root. Every color is mixed with the
// background for the opacity (a dimmed card). The bell of resolved alerts (the subtle one with their count) is the
// panel's only: the image of an alert card shows the red bell of the alerts firing, the failing signals' badge and the
// maintenance pill.
func (p *painter) card(pal Palette, n graph.GraphNode, state string, cx, cy float64, depth int, opacity float64) {
	p.dash()
	x0, y0 := cx-cardW/2, cy-cardH/2
	if n.Folded {
		p.folded(pal, n, x0, y0, opacity)
		return
	}
	col := stateColor(state)
	fill := over(col, pal.Background, pal.FillAlpha)
	d := func(c color.NRGBA) color.NRGBA { return over(c, pal.Background, opacity) }
	main := d(pal.Text)

	p.fill(d(fill))
	p.roundRect(x0, y0, cardW, cardH, 6)
	p.stroke(d(col), 2)
	p.roundRect(x0, y0, cardW, cardH, 6)

	title := n.Title
	if title == "" {
		title = n.ID
	}
	p.icon(cardIcon(n.TypeIcon, n.Icon, depth == 0), x0+10, y0+(headerH-20)/2, 18, d(col))
	// The root is named after the model: a long name gets a smaller font rather than cut off
	size, limit := 13.0, 18
	if depth == 0 {
		limit = 25
		if l := len([]rune(title)); l > 22 {
			size = 10
		} else if l > 18 {
			size = 11
		}
	}
	if n.Shows != "" { // a folded card: the nested entity's name, with the nesting entity's own, small, under it
		p.text(truncate(n.Shows, limit), x0+38, y0+16, size, medium, main, alignLeft)
		p.text(truncate(title, limit+4), x0+38, y0+30, 9, regular, d(pal.Text), alignLeft)
	} else {
		p.text(truncate(title, limit), x0+38, y0+headerH/2+5, size, medium, main, alignLeft)
	}
	p.stroke(d(pal.Divider), 1)
	p.line(x0+6, y0+headerH, x0+cardW-6, y0+headerH)

	// The state as a filled badge, then the impact as a circled arrow, then what the entity is or its objective
	by := y0 + (headerH+cardH)/2
	p.fill(d(col))
	p.circle(x0+16, by, 8)
	switch state {
	case "Healthy":
		p.icon("check", x0+10, by-6, 12, d(white))
	case "Degraded":
		p.icon("exclamation", x0+10, by-6, 12, d(white))
	case "Unhealthy":
		p.icon("times", x0+10, by-6, 12, d(white))
	default:
		p.text("?", x0+16, by+4, 11, semiBold, d(white), alignCenter)
	}
	reduced := isReduced(n.Subtitle)
	if reduced {
		p.impact(n.Subtitle, x0+33, by, main)
	}
	tx := x0 + 30
	if reduced {
		tx = x0 + 46
	}
	if n.ResourceType != "" && n.Objective == nil {
		lim := lineChars
		if reduced {
			lim -= 3
		}
		kind := truncate(n.ResourceType, lim)
		p.text(kind, tx, by+4, 10, regular, main, alignLeft)
	}
	if n.Objective != nil {
		achieved, missed := "–", false
		if n.Achieved != nil {
			achieved, missed = achievedPct(*n.Achieved, *n.Objective), *n.Achieved < *n.Objective
		}
		label := fmt.Sprintf("%s/%s %%", achieved, objectivePct(*n.Objective))
		if missed {
			p.text(label, tx, by+4, 10, medium, d(stateColors["Unhealthy"]), alignLeft)
		} else {
			p.text(label, tx, by+4, 10, regular, main, alignLeft)
		}
	}
	// the marks at the footer's right end, from the right: the maintenance wrench, the signal error, the entity of another model
	slot := x0 + cardW - 24
	if n.LeftOut > 0 {
		p.icon("wrench", slot, y0+headerH+2, 14, main)
		slot -= 18
	}
	if n.SignalError != "" {
		p.icon("exclamation-circle", slot, y0+headerH+2, 14, main)
		slot -= 18
	}
	if n.Folds != "" { // the card is the entity of another model that it nests
		p.icon("external-link-alt", slot, y0+headerH+2, 14, main)
	}

	if n.ActiveAlerts > 0 { // the red bell of the alerts firing; the subtle one of resolved alerts is the panel's only
		label := strconv.Itoa(int(n.ActiveAlerts))
		w := 30 + float64(len(label))*7
		p.pill(x0+cardW-w+8, y0-badgeH/2, w, d(stateColors["Unhealthy"]), d(white), nil, "bell", label)
	}
	if issues := issueCount(n.Issues); issues > 0 {
		st := n.IssueState
		if st == "" {
			st = "Degraded"
		}
		label := strconv.Itoa(issues)
		p.pill(x0-8, y0-badgeH/2, 30+float64(len(label))*7, d(stateColor(st)), d(rgb(0, 0, 0)), nil, "exclamation-triangle", label)
	}
	if mark := sharedMark(n); mark != "" {
		b := d(pal.Outline)
		w, label := 66.0, mark
		if n.Maintenance > 0 { // the row holds both: the link alone, the maintenance pill keeps its place
			w, label = 24, ""
		}
		p.pill(x0+30, y0+cardH-badgeH/2, w, d(pal.Background), main, &b, "link", label)
	}
	if n.Maintenance > 0 {
		p.pill(x0+cardW-92-6, y0+cardH-badgeH/2, 92, d(pal.Primary), d(white), nil, "wrench", "Maintenance")
	}
}

// sharedMark is "Shared" on the card that holds the full copy of a model several entities nest, "Nested" on a closed
// card that nests it, "" on the others.
func sharedMark(n graph.GraphNode) string {
	switch {
	case n.SharedBy != "":
		return "Shared"
	case n.SharedWith != "":
		return "Nested"
	}
	return ""
}

func issueCount(issues string) int {
	if issues == "" {
		return 0
	}
	return len(strings.Split(issues, "\n"))
}

// impact is the circled arrow of Limited (one) and Suppressed (two arrows).
func (p *painter) impact(kind string, x, y float64, c color.NRGBA) {
	p.stroke(c, 1.2)
	p.caps(true)
	p.circle(x, y, 6.5)
	arrow := func(ax, head float64) {
		p.svg(fmt.Sprintf("M0 -3.5V3.5M%g %gL0 3.5L%g %g", -head, 3.5-head, head, 3.5-head), ax, y, 1)
	}
	if kind == "Limited" {
		arrow(x, 2.5)
	} else {
		arrow(x-1.8, 1.5)
		arrow(x+1.8, 1.5)
	}
	p.caps(false)
}

// pill is a badge on a card's edge: an icon and a label, centered, 18 high, with an optional 1 px border.
func (p *painter) pill(x, y, w float64, bg, fg color.NRGBA, border *color.NRGBA, icon, label string) {
	p.fill(bg)
	p.roundRect(x, y, w, badgeH, badgeH/2)
	if border != nil {
		p.stroke(*border, 1)
		p.roundRect(x+0.5, y+0.5, w-1, badgeH-1, badgeH/2-0.5)
	}
	tw := width(label, 11, medium)
	const gap = 3.0
	start := x + (w-(12+gap+tw))/2
	p.icon(icon, start, y+(badgeH-12)/2, 12, fg)
	p.text(label, start+12+gap, y+badgeH/2+4, 11, medium, fg, alignLeft)
}
