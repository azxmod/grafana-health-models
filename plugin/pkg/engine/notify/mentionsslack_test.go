package notify

import (
	"context"
	"encoding/json"
	"time"

	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// slackMock stands in for the Slack channel (a card.Updater and Mentioner): it records the tags of each post and reply.
type slackMock struct {
	PostTags, ReplyTags [][]card.Tag
}

func (*slackMock) Name() string { return "Slack" }

func (m *slackMock) Post(_ context.Context, target string, n card.Notice) (card.Ref, error) {
	m.PostTags = append(m.PostTags, n.Notify)
	id, _ := json.Marshal(map[string]string{"channel": target, "ts": "1.000001"})
	return card.Ref{Kind: card.KindSlack, ID: id}, nil
}

func (*slackMock) Update(context.Context, card.Ref, card.Notice) error { return nil }

func (m *slackMock) Reply(ctx context.Context, ref card.Ref, lines []card.ThreadLine, at time.Time) error {
	_, err := m.ReplyMentioning(ctx, ref, lines, at, nil)
	return err
}

func (m *slackMock) ReplyMentioning(_ context.Context, _ card.Ref, _ []card.ThreadLine, _ time.Time, notify []card.Tag) (string, error) {
	m.ReplyTags = append(m.ReplyTags, notify)
	return "", nil
}

// A team's Slack user groups are mentioned on the first post and in thread replies by their rules, a Teams tag never
// goes to Slack, and a team with both channels mentions each chat's own list.
func TestSlackMentionsAreTheChatsOwn(t *testing.T) {
	teamsBot := &fakeBot{}
	slack := &slackMock{}
	n, _ := testNotifier(t, teamsBot)
	n.channels[card.KindSlack] = slack
	n.ops = teamsOps(Team{ID: "7",
		Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2", card.KindSlack: "C0123456789"},
		Mentions: []card.Mention{
			{Tag: "t-oncall", Name: "oncall", Rules: map[string]string{"Degraded": card.MentionOnce, "Unhealthy": card.MentionEvery}},
			{Chat: card.ChatSlack, Tag: "S0SRE", Name: "@sre", Rules: map[string]string{"Degraded": card.MentionOnce, "Unhealthy": card.MentionEvery}},
		}})
	send := func(p card.Payload) {
		t.Helper()
		if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	degraded := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	unhealthy := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}

	send(degraded)
	if len(teamsBot.PostTags) != 1 || tagNames(teamsBot.PostTags[0]) != "oncall" {
		t.Errorf("Teams first post mentions %v, want oncall", teamsBot.PostTags)
	}
	if len(slack.PostTags) != 1 || tagNames(slack.PostTags[0]) != "@sre" {
		t.Errorf("Slack first post mentions %v, want @sre", slack.PostTags)
	}
	for _, kind := range []string{card.KindTeams, card.KindSlack} {
		key := records.CardKeyOf(kind, card.TeamGroup("7", card.GroupKey(degraded)))
		ageMention(t, n, key)
	}
	send(unhealthy)
	if len(slack.ReplyTags) != 1 || tagNames(slack.ReplyTags[0]) != "@sre" {
		t.Errorf("Slack reply mentions %v, want @sre", slack.ReplyTags)
	}
	if len(teamsBot.ReplyTags) != 1 || tagNames(teamsBot.ReplyTags[0]) != "oncall" {
		t.Errorf("Teams reply mentions %v, want oncall", teamsBot.ReplyTags)
	}
}

// A team on Slack alone mentions its Slack groups, and its Teams tags (none to post to) stay unused.
func TestSlackOnlyTeamMentionsItsGroups(t *testing.T) {
	slack := &slackMock{}
	n, _ := testNotifier(t, &fakeBot{})
	n.channels = map[string]card.Poster{card.KindSlack: slack}
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindSlack: "C0123456789"},
		Mentions: []card.Mention{{Chat: card.ChatSlack, Tag: "S0SRE", Name: "@sre", Rules: map[string]string{"Unhealthy": card.MentionOnce}}}})
	if err := n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if len(slack.PostTags) != 1 || tagNames(slack.PostTags[0]) != "@sre" {
		t.Errorf("first post mentions %v, want @sre", slack.PostTags)
	}
	if got := n.mentionsOf("7", card.KindSlack, card.ModelRef{}); len(got) != 1 || got[0].Tag != "S0SRE" {
		t.Errorf("mentionsOf %v", got)
	}
	if got := n.mentionsOf("7", card.KindTeams, card.ModelRef{}); len(got) != 0 {
		t.Errorf("Teams mentions of a Slack-only team: %v", got)
	}
}
