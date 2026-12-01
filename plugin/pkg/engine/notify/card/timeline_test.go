package card

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func texts(lines []ThreadLine) string {
	var out []string
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return strings.Join(out, "|")
}

func path(ends map[string]string, seen map[string]string) *Path {
	p := &Path{Ends: map[string]End{}, Seen: map[string]End{}}
	for k, s := range seen {
		p.Seen[k] = End{Title: strings.ToUpper(k[:1]) + k[1:], State: s}
	}
	for k, s := range ends {
		e := End{Title: strings.ToUpper(k[:1]) + k[1:], State: s}
		p.Ends[k], p.Seen[k] = e, e
	}
	return p
}

// The ends say themselves when they fail, change and recover; one reply holds a moment's changes, worst first.
func TestTimelineSaysTheFailingEnds(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	tl := &Timeline{}
	if got := texts(tl.Step(t0, path(map[string]string{"service": "Unhealthy", "lookups": "Degraded"}, nil))); got != "Service  Unhealthy|Lookups  Degraded" {
		t.Errorf("failing: %q", got)
	}
	if got := tl.Step(t0.Add(time.Minute), path(map[string]string{"service": "Unhealthy", "lookups": "Degraded"}, nil)); len(got) != 0 {
		t.Errorf("same path: %v", got)
	}
	// Service gets better (Degraded), lookups recover, in the same minute: one reply, no list of everything below
	got := texts(tl.Step(t0.Add(30*time.Minute), path(map[string]string{"service": "Degraded"}, map[string]string{"lookups": "Healthy", "other": "Healthy"})))
	if got != "Service  Degraded|Lookups  Healthy" {
		t.Errorf("recovering: %q", got)
	}
	if got := texts(tl.Step(t0.Add(31*time.Minute), path(nil, map[string]string{"service": "Healthy"}))); got != "Service  Healthy" {
		t.Errorf("recovered: %q", got)
	}
}

// An end that has something failing below it now isn't said as recovered: the new end says it.
func TestTimelineEndMovesDeeper(t *testing.T) {
	t0 := time.Now()
	tl := &Timeline{}
	tl.Step(t0, path(map[string]string{"orders": "Unhealthy"}, nil))
	got := texts(tl.Step(t0.Add(time.Minute), path(map[string]string{"baskets": "Unhealthy"}, map[string]string{"orders": "Unhealthy"})))
	if got != "Baskets  Unhealthy" {
		t.Errorf("got %q", got)
	}
}

func TestTimelineMergesFlapping(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	tl := &Timeline{}
	flap := func(min int, state string) []ThreadLine {
		if state == "Healthy" {
			return tl.Step(t0.Add(time.Duration(min)*time.Minute), path(nil, map[string]string{"lookups": "Healthy"}))
		}
		return tl.Step(t0.Add(time.Duration(min)*time.Minute), path(map[string]string{"lookups": state}, nil))
	}
	// Two changes are told; from the third on, they wait for the window to close
	if got := texts(flap(0, "Degraded")) + "|" + texts(flap(1, "Healthy")); got != "Lookups  Degraded|Lookups  Healthy" {
		t.Errorf("first changes: %q", got)
	}
	if got := flap(2, "Degraded"); len(got) != 0 {
		t.Errorf("third change told: %v", got)
	}
	if got := flap(3, "Healthy"); len(got) != 0 {
		t.Errorf("fourth change told: %v", got)
	}
	// The window is kept across a stop, and closes with one line
	b, _ := json.Marshal(tl)
	var back Timeline
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	got := texts(back.Step(t0.Add(11*time.Minute), path(nil, map[string]string{"lookups": "Healthy"})))
	if got != "Lookups  Degraded ⇄ Healthy · 4× in 3 min" {
		t.Errorf("closing line: %q", got)
	}
	if len(back.Flaps) != 0 {
		t.Errorf("window kept: %+v", back.Flaps)
	}
}

// Changes in one minute are one reply: the watcher's wait for the card's own change, which releases them.
func TestTimelineReleaseMergesAMinute(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 30, 5, 0, time.UTC)
	tl := &Timeline{}
	ends := []ThreadLine{{Text: "Lookups  Healthy"}}
	if got := tl.Release(t0, t0, ends, false); len(got) != 0 {
		t.Fatalf("released early: %+v", got)
	}
	if got := tl.Release(t0.Add(20*time.Second), t0.Add(20*time.Second), nil, false); len(got) != 0 {
		t.Fatalf("released within the minute: %+v", got)
	}
	got := tl.Release(t0.Add(30*time.Second), t0.Add(30*time.Second), []ThreadLine{{Text: "Chat  Healthy · 26 min"}}, true)
	if len(got) != 1 || texts(got[0].Lines) != "Lookups  Healthy|Chat  Healthy · 26 min" || tl.Pending != nil {
		t.Fatalf("got %+v", got)
	}
	// Alone, the watcher's lines go when their minute is over; the same reply again within the minute is skipped
	tl.Release(t0.Add(10*time.Minute), t0.Add(10*time.Minute), ends, false)
	next := t0.Add(11 * time.Minute)
	if got := tl.Release(next, next, nil, false); len(got) != 1 || texts(got[0].Lines) != "Lookups  Healthy" {
		t.Fatalf("after the minute: %+v", got)
	}
	if tl.said(Reply{Lines: ends, At: t0.Add(10*time.Minute + 20*time.Second)}) || !tl.said(Reply{Lines: ends, At: next.Add(2 * time.Minute)}) {
		t.Error("the same reply within the minute is posted, or a later one isn't")
	}
}

// A change the next minute's recovery supersedes isn't a reply of its own: the card's own change takes it, and each
// entity is said once, with its last state.
func TestTimelineReleaseCollapsesSuperseded(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 23, 43, 50, 0, time.UTC)
	tl := &Timeline{}
	tl.Release(t0, t0, []ThreadLine{{Text: "AI service  Degraded"}, {Text: "Chat  Degraded"}}, false)
	at := t0.Add(20 * time.Second) // the next minute, but not a minute later
	got := tl.Release(at, at, []ThreadLine{{Text: "AI service  Healthy"}, {Text: "Chat  Healthy · 9 min"}}, true)
	if len(got) != 1 || texts(got[0].Lines) != "AI service  Healthy|Chat  Healthy · 9 min" {
		t.Fatalf("got %+v", got)
	}
}

func TestPhaseLineRecoveryCountsFromTheCardsOpening(t *testing.T) {
	opened := time.Date(2026, 11, 20, 9, 5, 0, 0, time.UTC)
	now := opened.Add(26 * time.Minute)
	p := Payload{Alerts: []Alert{alert("resolved", "Degraded")}}
	p.Alerts[0].EndsAt = now
	line, _, ok := PhaseLine(p, "Degraded|new", "", opened, now)
	if !ok || line.Text != "Checkout  Healthy · 26 min" {
		t.Errorf("got %q, %v", line.Text, ok)
	}
}
