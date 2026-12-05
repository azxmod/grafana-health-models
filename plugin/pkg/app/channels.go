package app

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/email"
	"github.com/azxmod/grafana-health-models/pkg/engine/channels/slack"
	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/features/mentions"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
	"github.com/azxmod/grafana-health-models/pkg/platform/tagread"
)

// The Teams bot's app ID, tenant and secret are the app plugin's settings (settings.go); each team's channel is a
// team setting (ownership.go). What stays in the app's ini section ([plugin.azxmod-healthmodels-app],
// GF_PLUGIN_<KEY>) is the Bot Connector's address and the fake channel switch. No shipped ini declares
// teams_service_url (botServiceEnv), so the user docs don't list it: it overrides the Bot Connector's address, which is
// teams.defaultServiceURL, the public cloud's, when empty.
const (
	botServiceEnv = "GF_PLUGIN_TEAMS_SERVICE_URL"
	// fakeServiceEnv switches to the fake Bot Connector (pkg/engine/channels/teams/teamsfake) for local testing: see channels
	fakeServiceEnv = teams.FakeServiceEnv
)

// resolveSecret is what the Resolve links of the bot's cards are signed with: the state encryption key, a plugin
// setting, so the links outlive a lost state and a renewed bot secret; with the fake
// chat channel and no key a fixed string, as nothing there is real. Without either, no card has a Resolve link.
func resolveSecret(c settings.Connections) string {
	if len(c.StateKey) > 0 {
		return string(c.StateKey)
	}
	if os.Getenv(fakeServiceEnv) != "" {
		return "fake chat channel"
	}
	return ""
}

// channels are where the cards go (docs/contributing/design/chat-platforms.md), by kind: Teams through the bot when it's set up
// (the app's settings), to each team's channel; a team's own Workflow link (card.KindWorkflow), which only posts.
//
// teams_fake_service_url (GF_PLUGIN_TEAMS_FAKE_SERVICE_URL) overrides all of it: the cards go to the fake Bot
// Connector at that URL (docker-compose's fakechat service), with no Entra sign-in and nothing sent to Teams; a
// team's Workflow link posts there too, to the fake's /workflow, never to the link. Only stack/grafana/grafana.ini declares it, from GRAFANA_TEAMS_FAKE_SERVICE_URL, which
// docker-compose sets for a worktree's Grafana or when .env asks for it; examples/image/grafana.ini doesn't declare
// it, so the plugin never sees it there.
// toFake sends every request to one URL, whatever it was for: the Workflow links' posts in the fake chat channel.
type toFake struct{ to string }

func (f toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	u, err := url.Parse(f.to)
	if err != nil {
		return nil, err
	}
	r = r.Clone(r.Context())
	r.URL, r.Host = u, u.Host
	return http.DefaultTransport.RoundTrip(r)
}

func channels(c settings.Connections) map[string]card.Poster {
	out := teamsChannels(c)
	// Email is the app's own SMTP settings, whatever the Teams side is
	if c.SMTP.Configured() && c.SMTPErr == nil {
		out[card.KindEmail] = &email.Channel{Settings: c.SMTP}
	}
	// Slack is the Slack app's bot token; with the fake chat channel the cards go to its fake Slack API instead
	if base := fakeSlackBase(); base != "" {
		out[card.KindSlack] = &slack.Channel{Client: slack.NewClient("xoxb-fake", base, &http.Client{Timeout: 30 * time.Second})}
	} else if c.SlackToken != "" {
		out[card.KindSlack] = &slack.Channel{Client: slack.NewClient(c.SlackToken, "", &http.Client{Timeout: 30 * time.Second})}
		log.DefaultLogger.Info("Slack notifications: posted by the Slack app's bot to each team's channel, updated in place")
	}
	return out
}

// fakeSlackBase is the fake Slack API's address when the fake chat channel is on (it is served beside the fake Bot
// Connector, under /slack/api/); "" otherwise.
func fakeSlackBase() string {
	fake := os.Getenv(fakeServiceEnv)
	if fake == "" {
		return ""
	}
	u, err := url.Parse(fake)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/slack/api/"
}

func teamsChannels(c settings.Connections) map[string]card.Poster {
	client := &http.Client{Timeout: 30 * time.Second}
	out := map[string]card.Poster{}
	if fake := os.Getenv(fakeServiceEnv); fake != "" {
		log.DefaultLogger.Warn("Teams notifications go to the FAKE chat channel (local testing only): nothing reaches Teams", "url", fake)
		out[card.KindTeams] = teams.BotChannel{Bot: teams.NewFakeBot(fake, "", client)}
		out[card.KindWorkflow] = teams.Workflow{AnyHost: true, HTTP: &http.Client{Timeout: 30 * time.Second, Transport: toFake{to: strings.TrimSuffix(fake, "/") + "/workflow"}}}
		return out
	}
	out[card.KindWorkflow] = teams.Workflow{HTTP: teams.NewWorkflowClient()}
	if bot, err := newTeamsBot(c, client); bot != nil || err != nil {
		if err != nil {
			log.DefaultLogger.Error("The Teams bot settings are invalid; only the teams' Workflow links post", "error", err)
		} else {
			out[card.KindTeams] = teams.BotChannel{Bot: bot}
			log.DefaultLogger.Info("Teams notifications: posted by the Teams bot to each team's channel, updated in place")
		}
	}
	if out[card.KindTeams] == nil {
		log.DefaultLogger.Warn("No Teams bot in the app plugin's settings: only the teams with their own Workflow link get cards")
	}
	return out
}

// newTeamsBot is the Teams bot the settings describe, signing in with its app ID, tenant and secret; nil, nil when
// they don't name one.
func newTeamsBot(c settings.Connections, client *http.Client) (*teams.Bot, error) {
	if c.BotAppID == "" || c.BotTenantID == "" || c.BotSecret == "" {
		return nil, nil
	}
	bot, err := teams.NewBot(c.BotAppID, c.BotSecret, c.BotTenantID, "", os.Getenv(botServiceEnv), client)
	return inTeamsTenant(bot, c), err
}

// mentions is the resource that lists a team's tags (pkg/features/mentions): its Teams tags, read through the Teams
// bot's Graph token, or, for a team on Slack, the workspace's user groups; without the channel the box says so.
func (a *App) mentions() *mentions.API {
	return &mentions.API{Ops: a.ops, MayEditTeam: a.access.MayEditTeam, Reader: a.tagReader}
}

// newTagReader reads the tags the teams can mention, through the Teams bot's Graph token and the Slack app.
func (a *App) newTagReader() *tagread.Reader {
	r := &tagread.Reader{}
	if ch, ok := a.posters[card.KindTeams].(teams.BotChannel); ok {
		r.Tags = ch.Bot.ListTags
	}
	if ch, ok := a.posters[card.KindSlack].(*slack.Channel); ok {
		r.Groups = ch.Groups
	}
	return r
}

func inTeamsTenant(bot *teams.Bot, c settings.Connections) *teams.Bot {
	if bot != nil {
		bot.InTeamsTenant(c.TeamsTenantID)
	}
	return bot
}
