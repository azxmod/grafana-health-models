package graphdraw

import (
	"math"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The link of a Limited or Suppressed child (src/panel/impact.ts has the same numbers): long dashes, unlike the short
// ones of a link that crosses a model, a Suppressed one faded, and the impact as a small label beside the link's last
// stretch, just before the child's card.
const (
	impactDashOn, impactDashOff = 12, 5
	suppressedFactor            = 0.45
	impactLabelSize             = 10
	impactLabelRoom             = 18
)

// impactLabelAt is where the label starts (its baseline) and false when the link's last stretch is not a vertical one
// long enough to hold it, so the label never reaches a card.
func impactLabelAt(pts []graphlayout.Point) (x, y float64, ok bool) {
	if len(pts) < 2 {
		return 0, 0, false
	}
	last, prev := pts[len(pts)-1], pts[len(pts)-2]
	if math.Abs(prev[0]-last[0]) > 0.5 || math.Abs(last[1]-prev[1]) < impactLabelRoom {
		return 0, 0, false
	}
	if prev[1] < last[1] {
		return last[0] + 4, last[1] - 5, true
	}
	return last[0] + 4, last[1] + impactLabelSize + 3, true
}
