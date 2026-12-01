package graphdraw

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The corner graphlayout keeps free for cards is as big as the badge.
func TestBadgeFitsTheCornerTheLayoutKeepsFree(t *testing.T) {
	if err := loadFonts(); err != nil {
		t.Fatal(err)
	}
	left := graphlayout.ImageWidth - badgeMargin - badgeLogo - badgeGap - width("Powered by AzX", badgeText, medium)
	if left < graphlayout.BadgeLeft {
		t.Errorf("the badge starts at %.0f, left of the %.0f the layout keeps free", left, graphlayout.BadgeLeft)
	}
	if bottom := badgeMargin + badgeLogo + 1; bottom > graphlayout.BadgeBottom {
		t.Errorf("the badge ends at %.0f, below the %.0f the layout keeps free", bottom, graphlayout.BadgeBottom)
	}
}
