package card

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The thread names entities only, Azure's words: a nested model is an entity too, and its state is its root entity's.
// One line says an entity and its new state (Healthy, Degraded, Unhealthy, Unknown). The lines are for the card's
// entity, which the notification's phase says (PhaseLine), and for the failing ends of what it depends on, the cause
// (Path): the entities that fail with nothing failing below them, through relationships and nesting. Entities on the
// way between say nothing, and not every entity that recovers does.

// End is one entity of a card's failing path: its name and state.
type End struct {
	Title string `json:"title"`
	State string `json:"state"`
}

// Path is what a card's entity depends on, as the expanded graph says (notify/graph Failing): Ends are the failing
// entities with no failing entity below them (keyed by the graph's node ID), Seen every entity below the card's.
type Path struct {
	Ends map[string]End
	Seen map[string]End
}

// Sig is the path's signature: its ends and their states. Two paths with the same signature draw the same cause.
func (p *Path) Sig() string {
	if p == nil {
		return ""
	}
	var parts []string
	for k, e := range p.Ends {
		parts = append(parts, k+"="+e.State)
	}
	slices.Sort(parts)
	return strings.Join(parts, "\n")
}

// Flapping: an end that changes state three times within flapWindow isn't told change by change; one line closes
// the window ("Lookups  Degraded ⇄ Healthy · 4× in 10 min").
const (
	flapWindow  = 10 * time.Minute
	flapChanges = 3
)

// Flap is an end's open flapping window: its first and last change, how many changes, and the states it moved between.
type Flap struct {
	Title  string    `json:"title"`
	First  time.Time `json:"first"`
	Last   time.Time `json:"last"`
	Count  int       `json:"count"`
	States []string  `json:"states"`
}

// Timeline is what a card's thread has said and what the card drew, kept on the card's record so a stop loses
// nothing (the next evaluation compares against it, so a change made while the plugin was stopped is one reply):
// the ends last said, the signature of the path last drawn and when, the last reply and the open flapping windows.
type Timeline struct {
	// Since is when the card opened (Azure's start when known): a recovery says how long it took from there
	Since time.Time `json:"since,omitzero"`
	// Number is the incident's running number (0: none, a card from before the numbers or without a recorder)
	Number int64 `json:"number,omitempty"`
	// Ends are the failing ends the thread last said
	Ends map[string]End `json:"ends,omitempty"`
	// Drawn is the signature of the path the card was last drawn with, Redrawn when
	Drawn   string    `json:"drawn,omitempty"`
	Redrawn time.Time `json:"redrawn,omitzero"`
	// Reply is the last reply posted
	Reply *LastReply `json:"reply,omitempty"`
	// Flaps are the ends' open flapping windows by key
	Flaps map[string]Flap `json:"flaps,omitempty"`
	// ResolveHeld is when a resolve was held back because the entity was still failing (a source resolves the Degraded
	// alert before it raises the Unhealthy one): the next alert of the card ends the wait, else the watcher closes the
	// card after resolveGrace
	ResolveHeld time.Time `json:"resolveHeld,omitzero"`
	// ResolveAlerts are the resolved alerts of that resolve, with their end times, labels and annotations
	ResolveAlerts []Alert `json:"resolveAlerts,omitempty"`
	// Missing is when the watcher first found the card's alert gone from Grafana's Alertmanager without a resolve
	// (zero: it is there); the card is closed once that has lasted missingGrace
	Missing time.Time `json:"missing,omitzero"`
	// Misses is in how many looks in a row it was missing (endings.Look)
	Misses int `json:"misses,omitempty"`
	// Pending are the lines waiting for their minute to end (Release)
	Pending *Pending `json:"pending,omitempty"`
	// Told are the "tag|state" pairs a Once rule mentioned already, MentionedAt when the thread last mentioned anyone
	Told        []string  `json:"told,omitempty"`
	MentionedAt time.Time `json:"mentionedAt,omitzero"`
	// MentionedState is the health state of the last message that mentioned; Replied says the thread has had its
	// first reply (the opening one, which says what the card already mentioned, mentions no one for the same state)
	MentionedState string `json:"mentionedState,omitempty"`
	Replied        bool   `json:"replied,omitempty"`
	// ErrorCause is the read error card's last cause sentence (ReadErrorCause), so a reopened card says "again" only for the same one
	ErrorCause string `json:"errorCause,omitempty"`
	// Cause is the text the card showed while it fired (CauseOf), for its resolved card
	Cause string `json:"cause,omitempty"`
	// Flapped is how many times the alert fired again within the cooldown of the card recovering (the flap rule), FlapFrom
	// when the first recovery of the series was; FlapEnded says the thread has told the series' end
	Flapped   int       `json:"flapped,omitempty"`
	FlapFrom  time.Time `json:"flapFrom,omitzero"`
	FlapEnded bool      `json:"flapEnded,omitempty"`
	// FlapRecovered is when the entity recovered before the latest flap; FlapPending says the card was stored open for
	// that flap and its update is not finished (a stop or a failed redraw in between: the next notification finishes it
	// as the same flap); FlapMuted: the series ran under a mute, so its end is not told either
	FlapRecovered time.Time `json:"flapRecovered,omitzero"`
	FlapPending   bool      `json:"flapPending,omitempty"`
	FlapMuted     bool      `json:"flapMuted,omitempty"`
	// Notified are the tags the card's first post mentioned and the replies of its thread (AddNotified): the card keeps them in its meta line while it fires and after it resolves (until the chat refuses one)
	Notified []Tag `json:"notified,omitempty"`
}

// LastReply is the time and content of a thread's last reply.
type LastReply struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// Clone is a copy to change before it is kept: the stored record's own is never changed in place.
func (t *Timeline) Clone() *Timeline {
	c := *t
	c.Flaps = maps.Clone(t.Flaps)
	return &c
}

// Step takes the path as it is now and returns the lines for what changed since the last step: the worst first,
// recoveries last. It keeps the path as said. A nil path (it couldn't be read) changes nothing but the windows that
// ran out, which close with their one line.
func (t *Timeline) Step(now time.Time, p *Path) []ThreadLine {
	var lines []ThreadLine
	for _, key := range sortedKeys(t.Flaps) {
		f := t.Flaps[key]
		if now.Sub(f.First) < flapWindow {
			continue
		}
		if f.Count >= flapChanges {
			lines = append(lines, flapLine(f))
		}
		delete(t.Flaps, key)
	}
	if p == nil {
		return lines
	}
	type change struct{ key, title, from, to string }
	var changes []change
	for key, e := range p.Ends {
		if prev, had := t.Ends[key]; !had || prev.State != e.State {
			changes = append(changes, change{key, e.Title, cmp.Or(prev.State, "Healthy"), e.State})
		}
	}
	for key, prev := range t.Ends {
		if _, still := p.Ends[key]; still {
			continue
		}
		// No longer an end: healthy again (or gone from the graph), or still failing with something failing below
		// it now, which is the end that says so
		cur, seen := p.Seen[key]
		if !seen {
			cur = End{prev.Title, "Healthy"}
		}
		if cur.State != "Degraded" && cur.State != "Unhealthy" {
			changes = append(changes, change{key, prev.Title, prev.State, cmp.Or(cur.State, "Unknown")})
		}
	}
	slices.SortFunc(changes, func(a, b change) int {
		return cmp.Or(Severity(b.to)-Severity(a.to), strings.Compare(a.title, b.title))
	})
	for _, c := range changes {
		if !t.flapping(c.key, c.title, c.from, c.to, now) {
			lines = append(lines, StateLine(c.title, c.to, ""))
		}
	}
	t.Ends = p.Ends
	return lines
}

// flapping counts the change in the end's window and says whether it is part of a flap (told by the window's
// closing line, not now).
func (t *Timeline) flapping(key, title, from, to string, now time.Time) bool {
	f, ok := t.Flaps[key]
	if !ok {
		f = Flap{Title: title, First: now}
	}
	f.Last, f.Count = now, f.Count+1
	for _, s := range []string{from, to} {
		if !slices.Contains(f.States, s) {
			f.States = append(f.States, s)
		}
	}
	if t.Flaps == nil {
		t.Flaps = map[string]Flap{}
	}
	t.Flaps[key] = f
	return f.Count >= flapChanges
}

func flapLine(f Flap) ThreadLine {
	states := slices.Clone(f.States)
	slices.SortStableFunc(states, func(a, b string) int { return Severity(b) - Severity(a) })
	if len(states) > 2 {
		states = states[:2]
	}
	span := max(f.Last.Sub(f.First), time.Minute)
	return ThreadLine{Text: f.Title + "  " + strings.Join(states, " ⇄ ") + " · " + strconv.Itoa(f.Count) + "× in " + duration(span),
		Icon: "Warning", Color: "Warning"}
}

// StateLine is the line for an entity's new state: "Chat  Degraded", with the rest after a dot ("26 min").
func StateLine(title, state, rest string) ThreadLine {
	state = cmp.Or(state, "Unknown")
	icon, color := stateLook(state)
	text := title + "  " + state
	if rest != "" {
		text += " · " + rest
	}
	return ThreadLine{Text: text, Icon: icon, Color: color, Entity: title, Rest: rest}
}

// OpenedAt is when the card's alert started: Azure's start (label fired, which survives Grafana restarts), else the
// alert's, else now.
func OpenedAt(p Payload, now time.Time) time.Time {
	c, _ := p.Lead()
	if t, err := time.Parse(time.RFC3339, c.Labels["fired"]); err == nil {
		return t
	}
	if !c.StartsAt.IsZero() {
		return c.StartsAt
	}
	return now
}

// Reply is one reply for the thread: the changes of one moment, and the time it shows.
type Reply struct {
	Lines []ThreadLine
	At    time.Time
}

// Pending are the lines waiting for their minute to end, so changes in the same minute share one reply.
type Pending struct {
	At    time.Time    `json:"at"`
	Lines []ThreadLine `json:"lines"`
}

// Release takes the lines of a step (at is the time they show) and returns the replies to post now: lines wait in the
// timeline's Pending until their minute is over, so what the watcher sees and the card's own change in the same
// minute are one reply; final (the card's own change, which comes from Grafana's notification) releases them at once.
// What waited a minute or more is a reply of its own, first. Within a reply an entity is said once, with its last
// state: a Degraded that the same minute's Healthy supersedes isn't told. A reply that repeats the last one within the minute
// is skipped (a stop between the record and the reply, or two paths seeing the same change).
func (t *Timeline) Release(now, at time.Time, lines []ThreadLine, final bool) []Reply {
	var out []Reply
	if p := t.Pending; p != nil && now.Sub(p.At) >= time.Minute {
		out, t.Pending = append(out, Reply{collapse(p.Lines), p.At}), nil
	}
	if len(lines) > 0 {
		if t.Pending == nil {
			t.Pending = &Pending{At: at}
		}
		t.Pending.Lines = append(t.Pending.Lines, lines...)
	}
	if p := t.Pending; p != nil && final {
		out, t.Pending = append(out, Reply{collapse(p.Lines), at}), nil
	}
	return slices.DeleteFunc(out, func(r Reply) bool { return !t.said(r) })
}

// collapse keeps an entity's last line only, where its first one stood.
func collapse(lines []ThreadLine) []ThreadLine {
	entity := func(l ThreadLine) string { return strings.SplitN(l.Text, "  ", 2)[0] }
	last := map[string]int{}
	for i, l := range lines {
		last[entity(l)] = i
	}
	var out []ThreadLine
	seen := map[string]bool{}
	for _, l := range lines {
		if e := entity(l); !seen[e] {
			seen[e] = true
			out = append(out, lines[last[e]])
		}
	}
	return out
}

// said keeps the reply as the thread's last one and says whether to post it.
func (t *Timeline) said(r Reply) bool {
	texts := make([]string, len(r.Lines))
	for i, l := range r.Lines {
		texts[i] = l.Text
	}
	text := strings.Join(texts, "\n")
	if last := t.Reply; last != nil && last.Text == text && r.At.Sub(last.At).Abs() < time.Minute {
		return false
	}
	t.Reply = &LastReply{At: r.At, Text: text}
	return true
}

// Drop forgets the lines waiting (a muted card says nothing).
func (t *Timeline) Drop() { t.Pending = nil }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
