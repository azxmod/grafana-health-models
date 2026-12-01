package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// mailer is an email channel that keeps what the notifier asked of it (the real one is pkg/engine/channels/email, which this
// package must not import).
type mailer struct {
	calls   []string
	resolve []string
}

func (m *mailer) Name() string { return "Email" }

func (m *mailer) Post(_ context.Context, target string, n card.Notice) (card.Ref, error) {
	link := ""
	if n.SignResolve != nil {
		link = n.SignResolve(card.Ref{Kind: card.KindEmail, ID: json.RawMessage(`"x"`)})
	}
	m.resolve = append(m.resolve, link)
	m.calls = append(m.calls, "post "+target)
	return card.Ref{Kind: card.KindEmail, ID: json.RawMessage(fmt.Sprintf(`"m%d"`, len(m.calls)))}, nil
}

func (m *mailer) Update(_ context.Context, _ card.Ref, _ card.Notice) error {
	m.calls = append(m.calls, "update")
	return nil
}

func (m *mailer) Reply(_ context.Context, _ card.Ref, lines []card.ThreadLine, _ time.Time) error {
	m.calls = append(m.calls, "reply "+lines[0].Text)
	return nil
}

func emailNotifier(t *testing.T, m *mailer) *Notifier {
	n, _ := testNotifier(t, &fakeBot{})
	n.channels = map[string]card.Poster{card.KindEmail: m}
	n.signer = card.NewSigner("secret")
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindEmail: "a@x.com, b@x.com"}})
	return n
}

// The email destination is a target like the chat channel: a new card posts, a change updates it and replies in its
// thread, a resolve closes it, and the next incident posts anew.
func TestEmailIsADestinationWithAThread(t *testing.T) {
	m := &mailer{}
	n := emailNotifier(t, m)
	ctx := context.Background()
	for _, p := range []card.Payload{
		{Alerts: []card.Alert{alert("firing", "Degraded")}},
		{Alerts: []card.Alert{alert("firing", "Degraded")}},
		{Alerts: []card.Alert{alert("firing", "Unhealthy")}},
		{Alerts: []card.Alert{alert("resolved", "Unhealthy")}},
		{Alerts: []card.Alert{alert("firing", "Degraded")}},
	} {
		if err := n.send(ctx, p, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Each new card is updated once after its post (the Resolve link of the chat channels); an update of the same
	// state is the channel's to leave silent; a change of state is an update and a reply
	want := []string{
		"post a@x.com, b@x.com", "update",
		"update", // the same state again
		"update", "reply Checkout  Degraded → Unhealthy (Sev1)",
		"update", "reply Checkout  Healthy · 25 min",
		"post a@x.com, b@x.com", "update", // the next incident
	}
	var got []string
	for _, c := range m.calls {
		got = append(got, strings.SplitN(c, " after ", 2)[0])
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(m.resolve) != 2 || m.resolve[0] == "" {
		t.Errorf("the first email of a firing card has a signed Resolve link to put in it: %q", m.resolve)
	}
}

// A muted commitment posts no new email, like no new card in a chat.
func TestEmailMuteHoldsTheNewCard(t *testing.T) {
	m := &mailer{}
	n := emailNotifier(t, m)
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	group := card.TeamGroup("7", card.GroupKey(p))
	if err := n.Records().SetMute(group, records.Mute{Muted: card.Muted{By: "alice", Until: time.Now().Add(time.Hour)}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 0 {
		t.Errorf("a muted commitment sent: %v", m.calls)
	}
}

func TestImagesAreDrawnForEmailWithoutStorage(t *testing.T) {
	n := emailNotifier(t, &mailer{})
	if n.pics.Images != nil || !n.attachesImages() {
		t.Errorf("email without storage attaches images: images %v, attaches %v", n.pics.Images, n.attachesImages())
	}
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:c@thread.tacv2"}})
	if n.attachesImages() {
		t.Error("a team without email asks for images to attach")
	}
}
