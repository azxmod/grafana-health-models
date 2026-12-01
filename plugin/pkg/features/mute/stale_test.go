package mute

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// Two mutes made at once from pages that both showed no mute: one wins, the other is refused (the check and the change
// are one step).
func TestTwoMutesAtOnceFromThePageOneWins(t *testing.T) {
	x := newFixture(t, &notifytest.FakeBot{})
	x.send(t, firing)
	key := card.MuteKey(group)
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for _, d := range []string{"1h", "4h", "24h", "1h", "4h", "24h"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := request(x, "Editor", http.MethodPost, "", url.Values{"card": {key}, "action": {"mute"}, "for": {d}, "seen": {"none"}}, "")
			mu.Lock()
			codes[w.Code]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if codes[http.StatusOK] != 1 || codes[http.StatusConflict] != 5 {
		t.Errorf("codes = %v; want one 200 and five 409", codes)
	}
}

// A mute or an unmute made from a page that showed another mute than the one standing is refused with 409 and the
// state as it is now.
func TestAMuteFromAStalePageIsRefused(t *testing.T) {
	x := newFixture(t, &notifytest.FakeBot{})
	x.send(t, firing)
	key := card.MuteKey(group)
	post := func(form url.Values) *httptest.ResponseRecorder {
		form.Set("card", key)
		return request(x, "Editor", http.MethodPost, "", form, "")
	}
	// Two pages read "not muted"; the first mutes
	if w := post(url.Values{"action": {"mute"}, "for": {"1h"}, "seen": {"none"}}); w.Code != http.StatusOK {
		t.Fatalf("first mute: %d %s", w.Code, w.Body)
	}
	w := post(url.Values{"action": {"mute"}, "for": {"24h"}, "seen": {"none"}})
	var got struct {
		Message  string
		Conflict struct{ Current muteState }
	}
	if w.Code != http.StatusConflict || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Conflict.Current.Mute == nil ||
		!strings.Contains(got.Message, "editor muted this commitment") {
		t.Fatalf("second mute from the stale page: %d %s", w.Code, w.Body)
	}
	// With the mute the page now shows, an unmute goes through
	seen := got.Conflict.Current.Mute.At.UTC().Format(time.RFC3339Nano)
	if w := post(url.Values{"action": {"unmute"}, "seen": {seen}}); w.Code != http.StatusOK {
		t.Errorf("unmute of the mute shown: %d %s", w.Code, w.Body)
	}
	// A page that still shows the lifted mute is refused too
	if w := post(url.Values{"action": {"unmute"}, "seen": {seen}}); w.Code != http.StatusConflict {
		t.Errorf("unmute of a lifted mute: %d %s", w.Code, w.Body)
	}
}
