package app

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams"
	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

// The fake chat switch replaces every real Teams setting; without it the real bot is used.
func TestFakeServiceURLReplacesTheRealTeamsSettings(t *testing.T) {
	c := settings.Connections{}
	t.Setenv(fakeServiceEnv, "http://fakechat:9199/teams/")
	ch, ok := channels(c)[card.KindTeams].(teams.BotChannel)
	if !ok || ch.Bot == nil {
		t.Fatalf("channel = %T, want the bot on the fake connector", channels(c)[card.KindTeams])
	}
	if _, ok := channels(c)[card.KindWorkflow].(teams.Workflow); !ok {
		t.Error("the fake switch left the teams' Workflow links without a poster")
	}
	t.Setenv(fakeServiceEnv, "")
	if _, ok := channels(c)[card.KindWorkflow].(teams.Workflow); !ok || channels(c)[card.KindTeams] != nil {
		t.Errorf("without the switch or a bot: %v, want the teams' Workflow links only", channels(c))
	}
}

// The examples never declare the switch, so a Grafana in Azure can't be pointed at the fake.
func TestExamplesDoNotDeclareTheFakeChannel(t *testing.T) {
	for _, f := range []string{"../../../examples/image/grafana.ini"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(b)), "fake") {
			t.Errorf("%s mentions the fake chat channel", f)
		}
	}
}

// In the fake channel a Workflow link posts to the fake, never to the link.
func TestFakeChannelTakesTheWorkflowPosts(t *testing.T) {
	fake := teamsfake.New()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	t.Setenv(fakeServiceEnv, srv.URL+"/teams/")
	p := channels(settings.Connections{})[card.KindWorkflow]
	if _, err := p.Post(context.Background(), "https://prod.invalid/workflows/x?sig=s", card.Notice{}); err != nil {
		t.Fatal(err)
	}
	recs := fake.Records()
	if len(recs) != 1 || recs[0].Kind != teamsfake.KindWorkflow || strings.Contains(recs[0].Path, "prod.invalid") {
		t.Errorf("records: %+v", recs)
	}
}
