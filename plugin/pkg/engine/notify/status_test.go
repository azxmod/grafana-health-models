package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

func TestNotificationsOff(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = offOps
	body, _ := json.Marshal(card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}})
	w := httptest.NewRecorder()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(string(body))))
	if w.Code != http.StatusNoContent || len(f.Calls) != 0 {
		t.Errorf("off: %d, calls %v; want nothing posted", w.Code, f.Calls)
	}
}

func TestNothingIsRenderedWithRenderingDisabled(t *testing.T) {
	renders := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { renders++ }))
	t.Cleanup(srv.Close)
	store, err := images.NewImageStore("account", "a2V5", "images")
	if err != nil {
		t.Fatal(err)
	}
	n := &Notifier{pics: images.Renderer{Graphs: newHTTPGraphs(srv.URL, srv.Client()), Images: store, NoImages: true}}
	if img := n.pics.Image(context.Background(), "shop", "/m", "checkout", "", images.Stable{}); img != (card.GraphImage{}) || renders != 0 {
		t.Errorf("off: %+v after %d renders; want nothing rendered and no problem line", img, renders)
	}
	// The card then has no Image and no status line
	s := cardJSON(t, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{})
	if strings.Contains(s, `"type":"Image"`) || strings.Contains(s, "Graph not shown") {
		t.Errorf("card without the graph:\n%s", s)
	}
}

func TestNotificationsStatus(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.pics.NoImages = true
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, p)
	if err := n.messages.SetMute(card.GroupKey(p), records.Mute{Muted: card.Muted{By: "editor"}, Commitment: "Checkout", Model: "shop"}); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.SetMute("other|gone", records.Mute{Muted: card.Muted{Until: time.Now().Add(-time.Minute), By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/notifications", nil)
	n.HandleNotifications(w, req)
	var s struct {
		Notifications, RenderingOn, ImageStorage, ServiceAccount bool
		Channels                                                 []string
		Mutes                                                    []map[string]any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if !s.Notifications || s.RenderingOn || s.ImageStorage || s.ServiceAccount || strings.Join(s.Channels, ",") != "Teams bot" {
		t.Errorf("status: %s", w.Body.String())
	}
	if len(s.Mutes) != 1 || s.Mutes[0]["card"] != card.MuteKey(card.GroupKey(p)) || s.Mutes[0]["commitment"] != "Checkout" ||
		s.Mutes[0]["until"] != nil {
		t.Errorf("mutes: want the active one only, until it recovers: %s", w.Body.String())
	}
}

func TestNotificationsOffStillClosesCards(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	if err := n.messages.SetMute(card.GroupKey(firing), records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	n.ops = offOps
	notify := func(p card.Payload) int {
		code, _ := notifyCall(t, n, p)
		return code
	}
	// Pausing the rules resolves their alerts: the open card is closed in place as "notifications turned off", with one thread line
	f.Calls = nil
	if code := notify(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}); code != http.StatusNoContent {
		t.Fatalf("resolve while off: %d", code)
	}
	if notifytest.Count(f.Calls, notifytest.PutCard1) != 1 || len(f.Replies) != 1 || !strings.Contains(threadOf(f), "Notifications turned off") {
		t.Errorf("calls: %v, thread %s; want the card's update and one line", f.Calls, threadOf(f))
	}
	if s := notifytest.LastUpdate(t, f); !strings.Contains(s, "Checkout: notifications turned off") || strings.Contains(s, "recovered") || strings.Contains(s, "Muted") {
		t.Errorf("closed card:\n%s", s)
	}
	if c, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.GroupKey(firing))); !c.Resolved {
		t.Error("the card is still open, so the watcher would redraw it")
	}
	if _, ok := n.messages.MuteOf(card.GroupKey(firing), time.Now()); ok {
		t.Error("the until-recovered mute outlived the resolve")
	}
	// A firing notification while off: nothing
	f.Calls = nil
	if code := notify(firing); code != http.StatusNoContent || len(f.Calls) != 0 {
		t.Errorf("firing while off: %d, %v", code, f.Calls)
	}
}
