package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// seen keeps the notices a channel was asked to post.
type seen struct{ notices []card.Notice }

func (*seen) Name() string { return "seen" }
func (s *seen) Post(_ context.Context, _ string, n card.Notice) (card.Ref, error) {
	s.notices = append(s.notices, n)
	return card.Ref{Kind: card.KindEmail}, nil
}

func slackJSON(t *testing.T, n card.Notice) string {
	t.Helper()
	b, err := json.Marshal(card.SlackMessageOf(n, ""))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A team's test card is an open, marked alert with nothing that acts on an alert, and it leaves no card, mute or
// timeline behind; a team with no model says why it has no image.
func TestTeamTestCardIsAMarkedOpenAlertThatLeavesNothing(t *testing.T) {
	ch := &seen{}
	n, _ := testNotifier(t, &fakeBot{})
	n.channels[card.KindEmail] = ch
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindEmail: "a@x.com"}})
	d := n.TestCard(context.Background(), "7", TestModel{}, card.KindEmail)
	if len(ch.notices) != 1 || !d[card.KindEmail].OK {
		t.Fatalf("posted %d, deliveries %+v", len(ch.notices), d)
	}
	msg := ch.notices[0]
	lead, firing := msg.Payload.Lead()
	if !firing || lead.Labels["test"] != "true" || lead.Labels[card.LabelTestCard] != "true" || lead.Labels["state"] != "Unhealthy" {
		t.Errorf("not an open test alert: %+v", lead.Labels)
	}
	if !strings.Contains(msg.Image.Problem, "needs a model the team owns, acts on or follows") {
		t.Errorf("image problem %q", msg.Image.Problem)
	}
	if !msg.Incident.IsZero() || msg.IncidentNumber != 0 || msg.Resolve != "" || msg.SignResolve != nil {
		t.Errorf("an incident or a Resolve link: %+v", msg)
	}
	if _, ok := n.messages.Get(records.CardKeyOf(card.KindEmail, card.GroupKey(msg.Payload))); ok {
		t.Error("the test left a card record")
	}
	if len(n.messages.Deliveries("7")) != 1 {
		t.Errorf("deliveries %+v", n.messages.Deliveries("7"))
	}
	// The three renderers: the model's link, nothing that acts on an alert
	msg.Payload.ExternalURL = "http://g:3000"
	lead.Labels["model_id"], lead.Labels["model"], lead.Labels["entity"] = "custom/shop", "shop", "checkout"
	msg.Payload.Alerts[0] = lead
	email := card.EmailMessage(msg)
	adaptive := cardJSON(t, msg.Payload, msg.Image)
	for name, text := range map[string]string{"email": email.Text, "teams": adaptive, "slack": slackJSON(t, msg)} {
		for _, bad := range []string{"Timeline", "Mute", "Acknowledge", "Resolve", "Alert in Grafana"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s has %q:\n%s", name, bad, text)
			}
		}
		if !strings.Contains(text, "TEST") {
			t.Errorf("%s isn't marked as a test", name)
		}
	}
	if !strings.Contains(email.Text, "Open model") || !strings.Contains(email.Text, "This is a test: no alert was raised.") {
		t.Errorf("the email lacks the model's link or the test footer:\n%s", email.Text)
	}
}
