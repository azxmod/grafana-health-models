package app

import (
	"net/http"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

// The bot needs its app ID, tenant and secret.
func TestNewTeamsBotChoice(t *testing.T) {
	client := &http.Client{}
	b := func(c settings.Connections) bool {
		bot, err := newTeamsBot(c, client)
		if err != nil {
			t.Fatal(err)
		}
		return bot != nil
	}
	app, tenant := "11111111-2222-3333-4444-555555555555", "tenant"
	if b(settings.Connections{BotAppID: app, BotTenantID: tenant}) {
		t.Error("a bot without a secret")
	}
	if b(settings.Connections{BotTenantID: tenant, BotSecret: "s"}) {
		t.Error("a bot without an app ID")
	}
	if !b(settings.Connections{BotAppID: app, BotTenantID: tenant, BotSecret: "s"}) {
		t.Error("no bot with the app ID, tenant and secret")
	}
}
