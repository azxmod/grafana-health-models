package graphdraw

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

func TestImpactLabelAt(t *testing.T) {
	x, y, ok := impactLabelAt([]graphlayout.Point{{10, 0}, {50, 0}, {50, 40}})
	if !ok || x != 54 || y != 35 {
		t.Errorf("a long vertical last stretch: got %v %v %v", x, y, ok)
	}
	if _, _, ok := impactLabelAt([]graphlayout.Point{{50, 30}, {50, 40}}); ok {
		t.Error("a stretch of 10 holds no label")
	}
	if _, _, ok := impactLabelAt([]graphlayout.Point{{10, 40}, {50, 40}}); ok {
		t.Error("a horizontal last stretch holds no label")
	}
}
