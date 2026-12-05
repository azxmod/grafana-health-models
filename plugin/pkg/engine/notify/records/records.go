package records

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// Card is a card posted for one notification group (a commitment) by a channel that updates cards (updater),
// so later notifications of the same group update it instead of posting a new one.
type Card struct {
	// Which channel posted it, and its reference there
	card.Ref
	Resolved bool      `json:"resolved"`
	At       time.Time `json:"at"`
	// Phase is what the card last showed (phase()), so a change gets a reply in its thread
	Phase string `json:"phase,omitempty"`
	// Payload is the last notification, compact (CompactPayload): what the card shows, so the watcher and a mute
	// can redraw it; Timeline what its thread has said and the card drew (card.Timeline), which the watcher and
	// the next notification compare against
	Payload  *card.Payload  `json:"payload,omitempty"`
	Timeline *card.Timeline `json:"timeline,omitempty"`
	// Images are the card's graph images as last drawn (links), so muting redraws it without rendering again
	Images *Images `json:"images,omitempty"`
	// Follow marks a Following copy
	Follow *card.Following `json:"follow,omitempty"`
	// Closed: someone closed the card with Resolve (resolve.go); Resolved is set with it
	Closed *card.Closed `json:"closed,omitempty"`
	// Stale: the message differs from this record (a new card without its Resolve link, a closed one not yet redrawn):
	// the watcher draws it again from the record, so a stop in between redoes the step
	Stale bool `json:"stale,omitempty"`
	// Signed is when the Resolve link was last given a new term by the watcher (renewLinks); the term counts from the later
	// of this and At, the last notification (draw)
	Signed time.Time `json:"signed,omitempty"`
}

// Images are a card's image in the store: the blob names of the graph's images and its cause line.
// The links are signed again where one is needed (notify/images, Renderer.Restore), so the state holds no signature.
type Images struct {
	Dark    *BlobRef `json:"dark,omitempty"`
	Light   *BlobRef `json:"light,omitempty"`
	Stable  *BlobRef `json:"stable,omitempty"`
	Problem string   `json:"problem,omitempty"`
	Key     string   `json:"key,omitempty"`
	Cause   string   `json:"cause,omitempty"`
	// LinkProblem is why the drawn image has no link (card.GraphImage.LinkProblem)
	LinkProblem string `json:"linkProblem,omitempty"`
	// DarkPic and LightPic are the small copies a Teams card embeds (card.GraphImage), as ids of the stored images
	// (alertevents.Recorder: hm_images), the card's own copy and the timeline's one
	DarkPic  string `json:"darkPic,omitempty"`
	LightPic string `json:"lightPic,omitempty"`
	// Moment is the image the timeline shows for the moments this drawing belongs to (the first theme's), by id
	Moment string `json:"moment,omitempty"`
}

// ImageIDs are the ids of the stored images the card's record refers to.
func (p *Images) ImageIDs() []string {
	if p == nil {
		return nil
	}
	var ids []string
	for _, id := range []string{p.DarkPic, p.LightPic, p.Moment} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// ImageIDs are the ids of the stored images any card's record refers to: what the images' cleanup keeps.
func (s *Records) ImageIDs() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := map[string]bool{}
	for _, c := range s.cards {
		for _, id := range c.Images.ImageIDs() {
			ids[id] = true
		}
	}
	return ids
}

// BlobRef is an image in the images container: the blob's name and when its link stops working.
type BlobRef struct {
	Blob    string    `json:"blob"`
	Expires time.Time `json:"expires,omitzero"`
}

// Records are the plugin's records in the state (pkg/engine/state), one lock for all of them: the posted cards by channel
// kind and group (CardKeyOf), the intents, the mutes by group (mutes.go), the maintenance windows and what mutes and
// windows hold back (windows.go, held.go). The mute and maintenance packages change theirs through the exported methods. It
// keeps them in memory and writes the documents that changed on each change (persist.go: a document each, a mute's
// held notification inside the mute's document, so ending a mute is one write); the instance that doesn't hold the
// state's lock reads them again from it (Reload) and writes nothing.
type Records struct {
	st *state.Store

	mu      sync.Mutex
	cards   map[string]Card
	intents map[string]intent
	mutes   map[string]Mute
	// windows are the maintenance windows by ID and held the notifications held back by group (held.go)
	windows map[string]Window
	held    map[string]HeldRef
	// deliveries are the last results per team and channel kind (deliveries.go)
	deliveries map[string]map[string]Delivery
	// snap is the raw JSON of the documents as last read or written, and dirty the documents changed since the last
	// write (persist.go)
	snap  snapshot
	dirty map[string]map[string]struct{}
	// marshaled is how many documents the last flush marshalled (the tests count them)
	marshaled int
	// ver is the state's version of each kind when its maps were last decoded (Reload decodes only the kinds that moved)
	ver map[string]uint64
	// keepRecords and keepWindows are how long the records that are over are kept (save forgets the rest); 0 or less:
	// forever
	keepRecords, keepWindows time.Duration
}

// SetRetention sets how long closed cards, ended mutes and old deliveries (records) and ended maintenance windows
// (windows) are kept; 0 or less keeps them forever. Records is the one place that forgets them: the next save
// deletes their documents.
func (s *Records) SetRetention(records, windows time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keepRecords, s.keepWindows = records, windows
}

// The default retentions, as the app's settings recordsRetention and historyRetention default.
const (
	// DefaultRecordsRetention is how long a closed card, an ended mute and an old delivery are remembered; after that a
	// group posts a new card anyway.
	DefaultRecordsRetention = 90 * 24 * time.Hour
	// DefaultHistoryRetention is how long an ended maintenance window stays listed (the Maintenance page's Past).
	DefaultHistoryRetention = 400 * 24 * time.Hour
	// DefaultTimelineRetention is how long the alert events (the alert timeline) and their images are kept.
	DefaultTimelineRetention = 400 * 24 * time.Hour
)

// New is the store on the state st: read now, and again (handling the intents left) each time st takes
// the lock.
func New(st *state.Store) *Records {
	s := &Records{st: st, keepRecords: DefaultRecordsRetention, keepWindows: DefaultHistoryRetention}
	s.load()
	st.OnAcquire(func() {
		s.load()
		s.settleIntents()
	})
	return s
}

// load reads the records from the state.
func (s *Records) load() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadRecords()
}

// Reload brings the records up to date when another instance holds the state (and may have changed them): the state
// looks for changed kinds (Refresh), and only the kinds that changed are decoded again.
func (s *Records) Reload() {
	if s.st.Holding() {
		return
	}
	s.st.Refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	var moved []string
	for _, k := range recordKinds {
		if s.st.Version(k) != s.ver[k] {
			moved = append(moved, k)
		}
	}
	if len(moved) > 0 {
		s.loadKinds(moved)
	}
}

// CardKeyOf is a card's key in the store: the channel kind and the notification group (groupKey), so a group's
// cards in different channels are apart.
func CardKeyOf(kind, group string) string { return kind + "|" + group }

// GroupOfKey is the notification group of a card's key.
func GroupOfKey(key string) string {
	_, group, _ := strings.Cut(key, "|")
	return group
}

// State is the state the records are kept in (the watcher's rounds are work on it).
func (s *Records) State() *state.Store { return s.st }

// Get is the card by key.
func (s *Records) Get(key string) (Card, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.cards[key]
	return c, ok
}

// KeyOf is the key of the record of the message (the newest when several have it).
func (s *Records) KeyOf(ref card.Ref) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, found := "", false
	var at time.Time
	for k, c := range s.cards {
		if c.Ref.Same(ref) && (!found || c.At.After(at)) {
			key, at, found = k, c.At, true
		}
	}
	return key, found
}

// Open is a copy of the cards not yet resolved, by group.
func (s *Records) Open() map[string]Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Card{}
	for k, c := range s.cards {
		if !c.Resolved {
			out[k] = c
		}
	}
	return out
}

// Resolved is a copy of the cards resolved and not closed (one that recovers and fires again within the cooldown is a
// flap of the same incident), by key.
func (s *Records) Resolved() map[string]Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Card{}
	for k, c := range s.cards {
		if c.Resolved && c.Closed == nil {
			out[k] = c
		}
	}
	return out
}

// Flapped are the resolved cards that flapped and whose end the thread hasn't told yet, by key.
func (s *Records) Flapped() map[string]Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Card{}
	for k, c := range s.cards {
		if c.Resolved && c.Closed == nil && c.Timeline != nil && c.Timeline.Flapped > 0 && !c.Timeline.FlapEnded {
			out[k] = c
		}
	}
	return out
}

// Put keeps the card, compact, and ends its intent.
func (s *Records) Put(key string, c Card) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.Payload != nil {
		p := CompactPayload(*c.Payload)
		c.Payload = &p
	}
	s.cards[key] = c
	delete(s.intents, key)
	s.touch(state.KindCard, key)
	s.touch(state.KindIntent, key)
	err := s.save()
	if errors.Is(err, state.ErrNotHolder) {
		// The post or update finished after this instance let the state go (its work outlasted the release): it
		// isn't recorded, and the next holder lists a new post's intent as interrupted
		slog.Error("A card was posted or updated after this instance let the state go; it isn't recorded, "+
			"and the instance holding the file lists a new post as interrupted", "card", key)
	}
	return err
}

// StaleCards are the cards whose message must be drawn again from the record (Card.Stale), by key.
func (s *Records) StaleCards() map[string]Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]Card{}
	for k, c := range s.cards {
		if c.Stale {
			out[k] = c
		}
	}
	return out
}

// save writes the records (s.mu held), leaving out the records that are over: cards closed, mutes ended and deliveries
// made longer ago than keepRecords, windows ended longer ago than keepWindows. Their documents are deleted by the
// flush. Mutes are mostly forgotten sooner by the watcher once ended and applied (the mute package's watcher step).
func (s *Records) save() error {
	s.forgetOver(time.Now())
	err := s.flush()
	switch {
	case errors.Is(err, state.ErrReadOnly):
		return nil // a newer or unreadable file: in memory only, logged by the store
	case err != nil && !errors.Is(err, state.ErrNotHolder):
		// A file that can't be written (no volume, a full disk): the records stay in memory, until a restart
		slog.Warn("Writing the state failed; the records are kept in memory only", "error", err)
		return nil
	}
	return err
}

// CompactPayload is what a card keeps of its notification: the lead alert only (what the card shows), without
// Grafana's internal labels ("__…") and with only the annotations the card reads (Error, datasource).
func CompactPayload(p card.Payload) card.Payload {
	if len(p.Alerts) == 0 {
		return p
	}
	a, _ := p.Lead()
	labels := make(map[string]string, len(a.Labels))
	for k, v := range a.Labels {
		if !strings.HasPrefix(k, "__") {
			labels[k] = v
		}
	}
	a.Labels = labels
	// (the datasource's name stays: the "can't read" card of one of several datasources names it)
	kept := map[string]string{}
	for _, k := range []string{"Error", "datasource"} {
		if v, ok := a.Annotations[k]; ok {
			kept[k] = v
		}
	}
	a.Annotations = nil
	if len(kept) > 0 {
		a.Annotations = kept
	}
	return card.Payload{Status: p.Status, ExternalURL: p.ExternalURL, Alerts: []card.Alert{a}}
}

// forgetOver drops from memory the records that are over at now (s.mu held).
func (s *Records) forgetOver(now time.Time) {
	if s.keepRecords > 0 {
		for k, c := range s.cards {
			closed := c.At
			if c.Closed != nil && c.Closed.At.After(closed) {
				closed = c.Closed.At
			}
			if (c.Resolved || c.Closed != nil) && now.Sub(closed) > s.keepRecords {
				delete(s.cards, k)
				s.touch(state.KindCard, k)
			}
		}
		for g, m := range s.mutes {
			// An ended mute with no end time (stopped early) is the watcher's to forget
			if m.Ended && !m.Until.IsZero() && now.Sub(m.Until) > s.keepRecords {
				delete(s.mutes, g)
				s.touch(state.KindMute, g)
			}
		}
		for team, kinds := range s.deliveries {
			for kind, d := range kinds {
				if !d.At.IsZero() && now.Sub(d.At) > s.keepRecords {
					delete(kinds, kind)
					s.touch(state.KindDelivery, team+"/"+kind)
				}
			}
			if len(kinds) == 0 {
				delete(s.deliveries, team)
			}
		}
	}
	if s.keepWindows > 0 {
		for id, w := range s.windows {
			if now.Sub(w.End) > s.keepWindows {
				delete(s.windows, id)
				s.touch(state.KindWindow, id)
			}
		}
	}
}
