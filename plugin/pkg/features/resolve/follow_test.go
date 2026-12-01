package resolve

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// A Following copy has no Resolve: pasting its link answers that it closes with the card it copies, and changes nothing.
func TestPastedLinkOfAFollowCopyIsRefused(t *testing.T) {
	am, bot := notifytest.NewAlertmanager(), &notifytest.FakeBot{}
	ops := func() notify.Operations {
		o := teamOps()
		o.Copies = func(string, string) []ownership.Copy {
			return []ownership.Copy{{Team: "7", Targets: map[string]string{card.KindTeams: "19:app-a@thread.tacv2"}, Filter: "all"}}
		}
		return o
	}
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: bot},
		State: state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "state")))), FiringNow: am.Read, Operations: ops, ResolveSecret: secret})
	x := fixture{n: n, r: New(n, mayMembers, teamAdmins, am.Fired), am: am, bot: bot}
	x.send(t, firing)
	if bot.Posts != 2 {
		t.Fatalf("posts %d, want the card and its copy", bot.Posts)
	}
	copyLink := strings.Replace(cardLink, "/1?", "/2?", 1)
	code, _, body := x.callLink("Admin", "admin", http.MethodGet, copyLink, nil)
	if code != http.StatusBadRequest || !strings.Contains(body, "is a copy") {
		t.Errorf("the copy's link: %d %s", code, body)
	}
	// The card's own link still works
	if code, a, body := x.callLink("Editor", "member", http.MethodGet, cardLink, nil); code != 200 || a.Outcome != Keep {
		t.Errorf("the card's link: %d %s", code, body)
	}
}
