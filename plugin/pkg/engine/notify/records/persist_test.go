package records

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// Ending a mute hands its held notification on in the mute's own document: one write, and no document of the held
// notification apart from it.
func TestEndingAMuteWithItsHeldNotificationIsOneDocument(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	r := newRecords(dir)
	group := card.TeamGroup("1", "shop|checkout")
	h := HeldRef{ModelID: "custom/shop", Entity: "checkout", At: time.Now().UTC()}
	if err := r.SetMute(group, Mute{Muted: card.Muted{By: "alice"}, At: time.Now(), Held: &h}); err != nil {
		t.Fatal(err)
	}
	ended, ok, err := r.EndMute(group, nil)
	if err != nil || !ok || !ended.Ended || ended.Held != nil {
		t.Fatalf("EndMute = %+v %v %v", ended, ok, err)
	}
	text := stateText(t, dir)
	if !strings.Contains(text, `"ended":true`) || !strings.Contains(text, `"hold":{"modelId":"custom/shop"`) {
		t.Errorf("the mute's document doesn't carry the hold: %s", text)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "records"))
	for _, e := range entries {
		if strings.Contains(e.Name(), "held") {
			t.Errorf("a document of held notifications: %s", e.Name())
		}
	}
	// A restart finds the ended mute and the notification it handed on
	again := newRecords(dir)
	if got := again.AllHeld(); len(got) != 1 || got[group].ModelID != "custom/shop" {
		t.Errorf("held after a restart = %+v", got)
	}
	if m := again.AllMutes()[group]; !m.Ended {
		t.Errorf("mute after a restart = %+v", m)
	}
	// Posting it and finishing the mute clears the document
	if err := again.ReleasedHeld(group, again.AllHeld()[group]); err != nil {
		t.Fatal(err)
	}
	if err := again.FinishMute(group); err != nil {
		t.Fatal(err)
	}
	if text := stateText(t, dir); strings.Contains(text, "custom/shop") {
		t.Errorf("the hold is still stored: %s", text)
	}
}

// What a maintenance window holds back, with no mute, is a document of its own kind in the mutes' file.
func TestAHoldWithoutAMuteSurvivesARestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	r := newRecords(dir)
	group := card.TeamGroup("1", "shop|checkout")
	p := card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"model_id": "custom/shop", "entity": "checkout"}}}}
	if err := r.Hold(group, p); err != nil {
		t.Fatal(err)
	}
	again := newRecords(dir)
	if got := again.AllHeld(); got[group].Entity != "checkout" {
		t.Fatalf("held = %+v", got)
	}
	if _, muted := again.AllMutes()[group]; muted {
		t.Error("the hold came back as a mute")
	}
	// A resolve drops it
	if err := again.DropHeld("shop|checkout"); err != nil {
		t.Fatal(err)
	}
	if got := newRecords(dir).AllHeld(); len(got) != 0 {
		t.Errorf("held after a resolve = %+v", got)
	}
}

// put writes the card before it drops the intent; a stop between leaves both, and the next holder finds the card
// recorded and the intent dropped.
func TestAStopBetweenTheCardAndItsIntentKeepsTheCard(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	before := state.Open(state.Use(statetest.At(dir)))
	statetest.Holding(t, before)
	key := CardKeyOf(card.KindTeams, "1|shop|checkout")
	r := New(before)
	if err := r.Intend(key, "firing"); err != nil {
		t.Fatal(err)
	}
	// The card's document is written, the intent's removal is not (a stop between the two files)
	if _, err := before.Put(state.KindCard, key, Card{At: time.Now().UTC().Add(time.Second)}, state.Any); err != nil {
		t.Fatal(err)
	}
	before.Release()

	after := state.Open(state.Use(statetest.At(dir)))
	r2 := New(after)
	statetest.Holding(t, after)
	if _, ok := r2.Get(key); !ok {
		t.Error("the card is gone")
	}
	if strings.Contains(kindText(t, dir, "intent"), key) {
		t.Error("the settled intent is still stored")
	}
	after.Release()
}

// Documents written by one instance are found by the next, kind by kind.
func TestRecordsAreWrittenAsDocuments(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	r := newRecords(dir)
	now := time.Now().UTC()
	w := Window{Created: now}
	w.ID, w.Start, w.End, w.Targets = "w1", now, now.Add(time.Hour), []maintenance.Target{{ModelID: "m"}}
	if err := r.PutWindow(w); err != nil {
		t.Fatal(err)
	}
	if err := r.Put(CardKeyOf(card.KindTeams, "1|g"), Card{At: now}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"card", "window"} {
		if kindText(t, dir, kind) == "" {
			t.Errorf("no %s document in the database", kind)
		}
	}
	again := newRecords(dir)
	if len(again.cards) != 1 || len(again.windows) != 1 {
		t.Errorf("read back: %d cards, %d windows", len(again.cards), len(again.windows))
	}
}

// A save marshals only the records that were changed, not every card.
func TestASaveMarshalsOnlyWhatChanged(t *testing.T) {
	r := newRecords(filepath.Join(t.TempDir(), "state"))
	now := time.Now().UTC()
	for i := range 50 {
		if err := r.Put(fmt.Sprintf("teams|g%d", i), Card{At: now, Phase: "Degraded"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Put("teams|g7", Card{At: now, Phase: "Unhealthy"}); err != nil {
		t.Fatal(err)
	}
	if r.marshaled != 1 {
		t.Errorf("marshalled %d documents for one card", r.marshaled)
	}
	if err := r.Intend("teams|g8", "Degraded"); err != nil {
		t.Fatal(err)
	}
	if r.marshaled != 1 {
		t.Errorf("marshalled %d documents for one intent", r.marshaled)
	}
	// the same card again: marshalled, found the same, not written
	if err := r.Put("teams|g7", Card{At: now, Phase: "Unhealthy"}); err != nil {
		t.Fatal(err)
	}
	if r.marshaled != 1 {
		t.Errorf("marshalled %d documents for a card that did not change", r.marshaled)
	}
}

// A write that fails keeps its documents touched: the next save tries them again.
func TestAFailedWriteKeepsItsDocumentsTouched(t *testing.T) {
	r := New(state.Open(state.Use(statetest.At(filepath.Join(t.TempDir(), "state"))))) // takes no lock: writes fail
	if err := r.Put("teams|g1", Card{Phase: "Degraded"}); !errors.Is(err, state.ErrNotHolder) {
		t.Fatalf("Put without the lock = %v", err)
	}
	if _, ok := r.dirty[state.KindCard]["teams|g1"]; !ok {
		t.Errorf("the card is not touched after a failed write: %v", r.dirty)
	}
}

// A change of thousands of records is written in several transactions, all of it.
func TestABigChangeIsWrittenInChunks(t *testing.T) {
	st := state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "state"))))
	r := New(st)
	r.mu.Lock()
	for i := range 2*flushChunk + 7 {
		key := fmt.Sprintf("teams|g%d", i)
		r.cards[key] = Card{Phase: "Degraded"}
		r.touch(state.KindCard, key)
	}
	before := st.Version(state.KindCard)
	err := r.flush()
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(st.Cached(state.KindCard)); n != 2*flushChunk+7 {
		t.Errorf("stored %d cards", n)
	}
	if got := st.Version(state.KindCard) - before; got != 3 {
		t.Errorf("written in %d transactions, want 3", got)
	}
}

// A card and its intent are written or removed in one transaction, whatever the chunks: forgetting thousands of cards
// never leaves an intent without its card.
func TestACardAndItsIntentAreNeverSplitByAChunk(t *testing.T) {
	st := state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "state"))))
	r := New(st)
	n := flushChunk/2 + 1 // 2n documents: the second chunk starts after a whole pair
	r.mu.Lock()
	for i := range n {
		key := fmt.Sprintf("teams|g%d", i)
		r.cards[key] = Card{Phase: "Degraded"}
		r.intents[key] = intent{Phase: "Degraded"}
		r.touch(state.KindCard, key)
		r.touch(state.KindIntent, key)
	}
	err := r.flush()
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	before := st.Version(state.KindCard)
	r.mu.Lock()
	for i := range n {
		key := fmt.Sprintf("teams|g%d", i)
		delete(r.cards, key)
		delete(r.intents, key)
		r.touch(state.KindCard, key)
		r.touch(state.KindIntent, key)
	}
	err = r.flush()
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Version(state.KindCard) - before; got != 2 {
		t.Errorf("written in %d transactions, want 2", got)
	}
	// every transaction held cards with their intents: none is left alone
	if len(st.Cached(state.KindCard)) != 0 || len(st.Cached(state.KindIntent)) != 0 {
		t.Errorf("left %d cards and %d intents", len(st.Cached(state.KindCard)), len(st.Cached(state.KindIntent)))
	}
}
