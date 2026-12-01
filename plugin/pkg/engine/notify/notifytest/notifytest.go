// Package notifytest is the shared fixture of the notifier's tests (notify, features/mute, features/maintenance): a fake
// Teams bot and a post-only channel, the test model's notifications, and a fake Alertmanager for what still fires.
//
// Must not import: pkg/engine/notify or its subpackages (the core's own tests use it, in package notify).
package notifytest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The fake bot's calls, as the Bot Connector requests the bot makes for the first card.
const (
	PostCard  = "POST /teams/v3/conversations"
	PutCard1  = "PUT /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1"
	ReplyTo1  = "POST /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1"
	MutedText = "Muted until {{DATE(2"
)

// ShopID is the test model's ID in the notifications.
const ShopID = "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"

// Alert is an alert of the shop model's Checkout commitment, at the status and state.
func Alert(status, state string) card.Alert {
	return card.Alert{
		Status: status,
		Labels: map[string]string{
			"alertname": "Health model alert", "model": "shop", "model_id": ShopID,
			"entity": "checkout", "commitment": "Checkout", "state": state, "severity": "Sev1", "source": "azure",
			"description": "Checkout is " + state, "azure_alert_url": "https://portal.azure.com/#alert", "azure_state": "New", "azure_alert_id": "/subscriptions/0/providers/Microsoft.AlertsManagement/alerts/a1",
			"azure_model_url": "https://portal.azure.com/#@t/resource/m",
			"fired":           "2026-10-22T09:12:00Z",
		},
		StartsAt: time.Date(2026, 10, 22, 9, 36, 0, 0, time.UTC),
		EndsAt:   time.Date(2026, 10, 22, 9, 37, 0, 0, time.UTC),
	}
}

// On is a notification about an entity of the shop model.
func On(entity, status, state string) card.Payload {
	a := Alert(status, state)
	a.Labels["entity"] = entity
	return card.Payload{Alerts: []card.Alert{a}}
}

// FakeBot stands in for the Teams bot (a card.Updater): it records its calls as the Bot Connector requests the bot
// makes ("POST /teams/v3/conversations", "PUT …/activities/<id>"), the cards (card.AdaptiveMessage) and the thread
// replies (card.AdaptiveThread) as the bot sends them, and refuses a channel the bot isn't in. Gone makes updates
// and replies fail as for a deleted card.
type FakeBot struct {
	Calls    []string
	Posts    int
	Replies  []map[string]any // the messages posted in a card's thread
	Updates  []map[string]any // the cards as updated
	Gone     bool
	PostedTo []string // the channel of each new card
	// PostTags and ReplyTags are the tags each new card and each reply mentioned (nil: none); Refuse makes a post or a
	// reply that mentions answer as Teams does for a tag it doesn't have: it goes without the mentions
	PostTags, ReplyTags [][]card.Tag
	Refuse              bool
	// RefuseUpdate makes an update that mentions answer card.ErrTagsDropped, as the bot does after a refused tag
	RefuseUpdate bool
}

var (
	_ card.Updater   = (*FakeBot)(nil)
	_ card.Mentioner = (*FakeBot)(nil)
)

// BotRef is the bot's reference to a posted card, as the records keep it.
type BotRef struct {
	ConversationID string `json:"conversationId"`
	ActivityID     string `json:"activityId"`
}

func (f *FakeBot) Name() string { return "Teams bot" }

// ParseLink is card.Linker for the fake bot: "https://teams.microsoft.com/l/message/<channel>/<message>", the channel
// and the message of the refs Post returns.
func (f *FakeBot) ParseLink(link string) (card.Ref, error) {
	rest, ok := strings.CutPrefix(link, "https://teams.microsoft.com/l/message/")
	rest, _, _ = strings.Cut(rest, "?")
	ch, msg, ok2 := strings.Cut(rest, "/")
	if !ok || !ok2 || msg == "" {
		return card.Ref{}, errors.New("not a message link")
	}
	if ch, err := url.PathUnescape(ch); err == nil {
		id, _ := json.Marshal(BotRef{ch + ";messageid=" + msg, msg})
		return card.Ref{Kind: card.KindTeams, ID: id}, nil
	}
	return card.Ref{}, errors.New("not a message link")
}

// InTarget is whether the card is in the channel (card.Locator).
func (f *FakeBot) InTarget(ref card.Ref, target string) bool {
	var r BotRef
	return json.Unmarshal(ref.ID, &r) == nil && strings.HasPrefix(r.ConversationID, target+";")
}

func (f *FakeBot) Post(_ context.Context, target string, n card.Notice) (card.Ref, error) {
	f.Calls = append(f.Calls, PostCard)
	if target == "" {
		target = "19:chan@thread.tacv2"
	}
	if target != "19:chan@thread.tacv2" && target != "19:app-a@thread.tacv2" && target != "19:app-b@thread.tacv2" {
		return card.Ref{}, errors.New("bad channel") // a channel in a team without the bot
	}
	f.Posts++
	dropped := ""
	if f.Refuse && len(n.Notify) > 0 {
		n.Notify, dropped = nil, "a tag was refused"
	}
	f.PostTags = append(f.PostTags, n.Notify)
	f.PostedTo = append(f.PostedTo, target)
	id, _ := json.Marshal(BotRef{"19:chan@thread.tacv2;messageid=" + string(rune('0'+f.Posts)), string(rune('0' + f.Posts))})
	// A link that names the notice's space, as a channel's own would name the team
	link := "https://chat.example/m/" + string(rune('0'+f.Posts)) + "?space=" + n.Space
	return card.Ref{Kind: card.KindTeams, ID: id, Link: link, Dropped: dropped}, nil
}

func (f *FakeBot) activity(method string, ref card.Ref) bool {
	var r BotRef
	if json.Unmarshal(ref.ID, &r) != nil || ref.Kind != card.KindTeams || r.ConversationID == "" {
		return false
	}
	f.Calls = append(f.Calls, method+" /teams/v3/conversations/"+url.PathEscape(r.ConversationID)+"/activities/"+url.PathEscape(r.ActivityID))
	return !f.Gone
}

func (f *FakeBot) Update(_ context.Context, ref card.Ref, n card.Notice) error {
	if !f.activity(http.MethodPut, ref) {
		return card.ErrCardGone
	}
	if f.RefuseUpdate && len(n.Notify) > 0 {
		n.Notify = nil
		f.Updates = append(f.Updates, card.AdaptiveMessage(n))
		return card.ErrTagsDropped
	}
	f.Updates = append(f.Updates, card.AdaptiveMessage(n))
	return nil
}

func (f *FakeBot) Reply(ctx context.Context, ref card.Ref, lines []card.ThreadLine, at time.Time) error {
	_, err := f.ReplyMentioning(ctx, ref, lines, at, nil)
	return err
}

// ReplyMentioning is card.Mentioner: the reply with its tags, which Refuse leaves out.
func (f *FakeBot) ReplyMentioning(_ context.Context, ref card.Ref, lines []card.ThreadLine, at time.Time, notify []card.Tag) (string, error) {
	if !f.activity(http.MethodPost, ref) {
		return "", errors.New("not found")
	}
	dropped := ""
	if f.Refuse && len(notify) > 0 {
		notify, dropped = nil, "a tag was refused"
	}
	f.ReplyTags = append(f.ReplyTags, notify)
	f.Replies = append(f.Replies, card.AdaptiveThread(lines, at, notify))
	return dropped, nil
}

// LastUpdate is the last card the bot was sent as an update, as JSON.
func LastUpdate(t *testing.T, f *FakeBot) string {
	t.Helper()
	if len(f.Updates) == 0 {
		t.Fatal("no update")
	}
	b, _ := json.Marshal(f.Updates[len(f.Updates)-1])
	return string(b)
}

// Count is how many of the calls are call.
func Count(calls []string, call string) int {
	n := 0
	for _, c := range calls {
		if c == call {
			n++
		}
	}
	return n
}

// PostOnly is a channel that can only post, like the Teams Workflow link: it records each card as JSON.
type PostOnly struct{ Posts []string }

var _ card.Poster = (*PostOnly)(nil)

func (p *PostOnly) Name() string { return "post only" }

func (p *PostOnly) Post(_ context.Context, _ string, n card.Notice) (card.Ref, error) {
	b, _ := json.Marshal(card.AdaptiveMessage(n))
	p.Posts = append(p.Posts, string(b))
	return card.Ref{Kind: card.KindTeams}, nil
}

// Alertmanager is what fires now, for releasing held notifications (notify.Options.FiringNow): each group's last
// notification seen in the test, as Grafana's Alertmanager would have it.
type Alertmanager struct {
	mu       sync.Mutex
	last     map[string]card.Payload
	silenced map[string]bool
}

// NewAlertmanager is an Alertmanager where nothing fires yet.
func NewAlertmanager() *Alertmanager { return &Alertmanager{last: map[string]card.Payload{}} }

// Seen makes p its group's last notification.
func (am *Alertmanager) Seen(p card.Payload) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.last[card.GroupKey(p)] = p
}

// Silence makes the group's alerts silenced: Read no longer has them, ActiveNow still does.
func (am *Alertmanager) Silence(p card.Payload) {
	am.mu.Lock()
	defer am.mu.Unlock()
	if am.silenced == nil {
		am.silenced = map[string]bool{}
	}
	am.silenced[card.GroupKey(p)] = true
}

// Read is the firing alerts with the labels (notify.Options.FiringNow): not the silenced ones.
func (am *Alertmanager) Read(ctx context.Context, labels map[string]string) ([]card.Alert, error) {
	return am.read(ctx, labels, false)
}

// ActiveNow is Read with the silenced alerts (notify.Options.ActiveNow).
func (am *Alertmanager) ActiveNow(ctx context.Context, labels map[string]string) ([]card.Alert, error) {
	return am.read(ctx, labels, true)
}

func (am *Alertmanager) read(_ context.Context, labels map[string]string, withSilenced bool) ([]card.Alert, error) {
	am.mu.Lock()
	defer am.mu.Unlock()
	var out []card.Alert
	for group, p := range am.last {
		if am.silenced[group] && !withSilenced {
			continue
		}
		for _, a := range p.Alerts {
			match := a.Status == "firing"
			for k, v := range labels {
				match = match && a.Labels[k] == v
			}
			if _, test := labels["test"]; !test && a.Labels["test"] != "" {
				match = false
			}
			if match {
				out = append(out, a)
			}
		}
	}
	return out, nil
}

// Fired is what the datasource's firedAlerts query would list for the model (notify.Options.Fired): the labels of
// each group's last notification's firing alerts, of every model when modelID is "".
func (am *Alertmanager) Fired(_ context.Context, modelID string) ([]map[string]string, bool, bool, error) {
	am.mu.Lock()
	defer am.mu.Unlock()
	var out []map[string]string
	for _, p := range am.last {
		for _, a := range p.Alerts {
			if a.Status == "firing" && a.Labels["test"] == "" && (modelID == "" || strings.EqualFold(a.Labels["model_id"], modelID)) {
				out = append(out, a.Labels)
			}
		}
	}
	return out, true, false, nil
}

// Send posts each notification to the notifier's webhook (notify.Notifier.HandleNotify), as Grafana does, after the
// Alertmanager has seen it; a failed answer fails the test.
func Send(t *testing.T, notify http.HandlerFunc, am *Alertmanager, ps ...card.Payload) {
	t.Helper()
	for _, p := range ps {
		am.Seen(p)
		body, _ := json.Marshal(p)
		w := httptest.NewRecorder()
		notify(w, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(body)))
		if w.Code != http.StatusNoContent {
			t.Fatalf("notify: %d %s", w.Code, w.Body.String())
		}
	}
}
