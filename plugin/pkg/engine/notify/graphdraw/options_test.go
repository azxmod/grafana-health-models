package graphdraw

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The image lays a graph out with the panel's cards and gaps and none of the room the panel keeps for outlines and the
// merged links of the model page.
func TestImageOptionsShareTheCardsOfThePanel(t *testing.T) {
	img, panel := graphlayout.ImageOptions(), graphlayout.PanelOptions()
	if img.CardWidth != panel.CardWidth || img.CardHeight != panel.CardHeight || img.HGap != panel.HGap || img.VGap != panel.VGap || img.GroupGap != panel.GroupGap {
		t.Errorf("image options %+v differ from the panel's %+v in the cards or gaps", img, panel)
	}
	if img.LaneMargin != 0 || img.CrossGap != 0 || img.CrossMargin != 0 || img.ContextRows {
		t.Errorf("image options keep panel-only room: %+v", img)
	}
}
