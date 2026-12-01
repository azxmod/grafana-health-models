package mute

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// request calls the mute resource as a user with that role (as Grafana passes it to the plugin).
func request(x fixture, role, method, query string, form url.Values, accept string) *httptest.ResponseRecorder {
	body := strings.NewReader("")
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, "/mute"+query, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Grafana-Org-Id", "1")
	}
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "editor", Role: role}))
	w := httptest.NewRecorder()
	x.m.HandleMute(w, r)
	return w
}

func TestMuteRefusesAFormWithoutTheFrontendsHeader(t *testing.T) {
	x := newFixture(t, &notifytest.FakeBot{})
	x.send(t, firing)
	r := httptest.NewRequest(http.MethodPost, "/mute", strings.NewReader(url.Values{"card": {card.MuteKey(group)}, "action": {"mute"}, "for": {"1h"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r = r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "admin", Role: "Admin"}))
	w := httptest.NewRecorder()
	x.m.HandleMute(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("cross-site form: %d %s, want 403", w.Code, w.Body.String())
	}
}

func TestMuteResource(t *testing.T) {
	f := &notifytest.FakeBot{}
	x := newFixture(t, f)
	x.send(t, firing)
	key := card.MuteKey(group)
	if strings.ContainsAny(key, "/&%") || strings.Contains(key, "shop") {
		t.Errorf("key %q: want it opaque, without slashes or &", key)
	}
	answer := func(w *httptest.ResponseRecorder) muteState {
		t.Helper()
		var s muteState
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || json.Unmarshal(w.Body.Bytes(), &s) != nil {
			t.Fatalf("not JSON: %d %s", w.Code, w.Body.String())
		}
		return s
	}

	// Everyone reads; a Viewer (not in the card's team) may not mute
	if w := request(x, "Viewer", http.MethodGet, "?card="+key, nil, ""); w.Code != http.StatusOK || answer(w).CanMute {
		t.Errorf("Viewer reads: %d %s, want 200 without canMute", w.Code, w.Body.String())
	}
	if w := request(x, "Viewer", http.MethodPost, "", url.Values{"card": {key}, "action": {"mute"}, "for": {"1h"}}, ""); w.Code != http.StatusForbidden ||
		!strings.Contains(w.Body.String(), `"message":"Muting this card`) {
		t.Errorf("Viewer mutes: %d %s, want 403 with a message", w.Code, w.Body.String())
	}
	if w := request(x, "Editor", http.MethodGet, "?card=0000", nil, ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown card: %d, want 404", w.Code)
	}
	w := request(x, "Editor", http.MethodGet, "?card="+key, nil, "")
	if s := answer(w); w.Code != http.StatusOK || s.Card != key || s.Commitment != "Checkout" || s.Model != "shop" ||
		s.Mute != nil || s.Recovered {
		t.Errorf("details: %d %+v", w.Code, s)
	}
	if w := request(x, "Editor", http.MethodPost, "", url.Values{"card": {key}, "action": {"mute"}, "for": {"2h"}}, ""); w.Code != http.StatusBadRequest {
		t.Errorf("unknown duration: %d, want 400", w.Code)
	}
	before := time.Now()
	w = request(x, "Editor", http.MethodPost, "", url.Values{"card": {key}, "action": {"mute"}, "for": {"4h"},
		"reason": {" fixing it "}}, "")
	m, ok := x.n.Records().MuteOf(group, time.Now())
	if w.Code != http.StatusOK || !ok || m.By != "editor" || m.Reason != "fixing it" || m.Commitment != "Checkout" ||
		m.Until.Before(before.Add(4*time.Hour-time.Second)) {
		t.Fatalf("mute: %d %+v %v\n%s", w.Code, m, ok, w.Body.String())
	}
	if s := answer(w); s.Mute == nil || s.Mute.By != "editor" || s.Message == "" || s.Warning != "" ||
		!strings.Contains(notifytest.LastUpdate(t, f), mutedText) {
		t.Errorf("after muting: %+v\ncard\n%s", s, notifytest.LastUpdate(t, f))
	}
	// A new incident after the card resolved is held back with the mute: the details have the mute, without it
	x.send(t, resolved, firing)
	if held, _ := x.n.Records().MuteOf(group, time.Now()); held.Held == nil {
		t.Fatal("nothing held with the mute")
	}
	w = request(x, "Admin", http.MethodGet, "?card="+key, nil, "application/json, text/plain, */*")
	if s := answer(w); s.Mute == nil || s.Mute.Reason != "fixing it" || strings.Contains(w.Body.String(), "held") {
		t.Errorf("muted details: %s", w.Body.String())
	}
	w = request(x, "Admin", http.MethodPost, "", url.Values{"card": {key}, "action": {"unmute"}}, "application/json, text/plain, */*")
	if s := answer(w); w.Code != http.StatusOK || s.Mute != nil || s.Message == "" {
		t.Errorf("unmute: %d %s", w.Code, w.Body.String())
	}
	if _, ok := x.n.Records().MuteOf(group, time.Now()); ok {
		t.Error("still muted after Unmute")
	}
	// The incident held back is posted
	if notifytest.Count(f.Calls, postCard) != 2 {
		t.Errorf("calls %v; want the held-back card posted", f.Calls)
	}
}

func TestMuteResourceRefusesTheErrorCard(t *testing.T) {
	x := newFixture(t, &notifytest.FakeBot{})
	p := card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"}}}}
	x.send(t, p)
	if w := request(x, "Admin", http.MethodGet, "?card="+card.MuteKey(card.GroupKey(p)), nil, ""); w.Code != http.StatusBadRequest {
		t.Errorf("error card: %d, want 400", w.Code)
	}
}

func TestMuteWithTheWorkflowLink(t *testing.T) {
	wf := &notifytest.PostOnly{}
	x := newFixture(t, wf)
	p := card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{notifytest.Alert("firing", "Unhealthy")}}
	x.send(t, p)
	// The Mute link finds the commitment of a card the Workflow posted
	key := card.MuteKey(card.GroupKey(p))
	if len(wf.Posts) != 1 || !strings.Contains(wf.Posts[0], "/a/azxmod-healthmodels-app/mute?card="+key) {
		t.Fatalf("posts: %v", wf.Posts)
	}
	if w := request(x, "Editor", http.MethodPost, "", url.Values{"card": {key}, "action": {"mute"}, "for": {"1h"}}, ""); w.Code != http.StatusOK {
		t.Fatalf("mute: %d %s", w.Code, w.Body.String())
	}
	// Muted: the next notification posts nothing
	x.send(t, p)
	if len(wf.Posts) != 1 {
		t.Errorf("posts while muted: %d, want none", len(wf.Posts)-1)
	}
}
