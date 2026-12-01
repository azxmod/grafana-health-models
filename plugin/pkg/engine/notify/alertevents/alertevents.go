// Package alertevents is what happened to an alert, one event at a time, as the notifier tells it (the mute feature
// adds the mutes it sets and ends, the timeline feature the acknowledgement a user made; a hold by a maintenance window is
// the notifier's own): fired, posted, muted, resolved and the rest (the Kind constants). The
// timeline of an alert's drawer (pkg/features/timeline) is these events, oldest first.
//
// An alert is its model, entity and the time it fired; an event also names the card (its key) and team where it
// belongs to one. The package defines the Recorder the engine writes to and keeps the facts of the kinds in one place;
// it stores nothing (pkg/features/timeline puts the events into the plugin's database, table hm_alert_events) and
// imports no other package of ours.
//
// Invariants:
//   - An event is written when it happens, after the work it tells of (after the record it follows is kept: a stop between
//     can lose it), and never blocks or fails that work: Send logs a failure and goes on. No recorder (nil) records nothing.
//   - An event that a retry could write twice carries a natural key (Event.Key, else the kind, the card and the time in
//     milliseconds); the store keeps the first of the same alert and key.
//   - Events say what was decided, not what the chat showed: the thread's lines are text in the detail of the
//     `updated` kind.
package alertevents

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Kind is what happened.
type Kind string

// The kinds of event.
const (
	// Fired: the alert started (detail: state, severity, cause, source).
	Fired Kind = "fired"
	// State: an open alert went between Degraded and Unhealthy (detail: from, to).
	State Kind = "state"
	// Posted: a card was posted to a team's channel (detail: channel kind, route: assigned, following or owner, mentions).
	Posted Kind = "posted"
	// Updated: what changed below the alert while it was open, as the thread says it (detail: text).
	Updated Kind = "updated"
	// Acknowledged: the Azure alert was acknowledged (detail: azureState).
	Acknowledged Kind = "acknowledged"
	// Muted and Unmuted: a mute was set or ended (detail: until, reason, expired).
	Muted   Kind = "muted"
	Unmuted Kind = "unmuted"
	// Held: a notification was held back by a mute or a maintenance window; Released: it was posted when that ended (detail: by, name, until).
	Held     Kind = "held"
	Released Kind = "released"
	// Resolved: a person resolved the alert manually (detail: reason).
	Resolved Kind = "resolved"
	// DeliveryFailed: the channel refused a post or an update (detail: channel kind, error); DeliveredAfterRetry: it took the next one.
	DeliveryFailed      Kind = "delivery_failed"
	DeliveredAfterRetry Kind = "delivered_after_retry"
	// Recovered: the alert resolved (detail: open for, in seconds); Closed: its cards were closed with notifications off.
	Recovered Kind = "recovered"
	Closed    Kind = "closed"
	// Back: the alert came back on a card closed for a reason (detail: state, severity, after, why); the incident goes on
	Back Kind = "back"
	// Flapping: the alert fired again within the cooldown of its card recovering, so the same incident goes on (detail:
	// afterSeconds since the recovery, count of flaps so far)
	Flapping Kind = "flapping"
)

// Actors that are not a person's login.
const (
	Plugin  = "plugin"
	Grafana = "Grafana"
	Azure   = "Azure"
)

// Event is one thing that happened to an alert.
type Event struct {
	// Model, Entity and Fired are the alert; Fired is zero when the alert has no fired time
	Model, Entity string
	Fired         time.Time
	// Key makes the event one row when it is written again; empty: the kind, the card and At (milliseconds)
	Key  string
	At   time.Time
	Kind Kind
	// Actor is a login, or Plugin, Grafana, Azure
	Actor string
	// Card is the card's key and Team the Grafana team's ID, where the event belongs to one
	Card, Team string
	Detail     map[string]any
	// Commitment and ModelName are the names the timeline shows for the alert (the entity as its card names it, and the model);
	// the store keeps them in the detail
	Commitment, ModelName string
	// Image is the id of the image of the alert's tree at the event (Recorder.PutImage); "" none
	Image string
}

// NaturalKey is what identifies the event within its alert.
func (e Event) NaturalKey() string {
	if e.Key != "" {
		return e.Key
	}
	return fmt.Sprintf("%s|%s|%d", e.Kind, e.Card, e.At.UnixMilli())
}

// Recorder is where the events go (pkg/features/timeline, the plugin's database).
type Recorder interface {
	// Record stores the event; the same alert and natural key once.
	Record(ctx context.Context, e Event) error
	// Prune forgets the events before the time, and the images no event shows, that keep doesn't name (the ids the
	// cards' records refer to) and that are older than the time too.
	Prune(ctx context.Context, before time.Time, keep map[string]bool) error
	// PutImage stores an image (a PNG of the tree, drawn in the theme) under the hash of its bytes, and returns that id;
	// one already stored stays. The cards' records and the timeline's events refer to it by the id.
	PutImage(ctx context.Context, theme string, png []byte) (id string, err error)
	// Image is the stored PNG; ok is false when there is none.
	Image(ctx context.Context, id string) (png []byte, ok bool, err error)
	// IncidentNumber is the running number of the incident (the model, the entity, the time its card opened): made the first
	// time it is asked for, the same after, so asking again after a stop never numbers it twice.
	IncidentNumber(ctx context.Context, model, entity string, fired time.Time) (int64, error)
	// EndIncident records when the incident ended, for an incident no card was posted for (a card's events end it
	// themselves); an end only moves forward. An incident that was never numbered is left alone.
	EndIncident(ctx context.Context, model, entity string, fired, ended time.Time) error
	// IncidentStartNear is the start of the entity's numbered incident the alert at fired is part of, whole seconds as an
	// incident's key is: one that opened within gap before it and has no end, or ended no more than gap before it. ok is
	// false when there is none.
	IncidentStartNear(ctx context.Context, model, entity string, fired time.Time, gap time.Duration) (start time.Time, ok bool, err error)
}

// sendTimeout is how long an event may take: it never holds up what it tells of for longer.
const sendTimeout = 3 * time.Second

// Send records the event; a failure is logged and nothing else (an event never fails the work it tells of). An event
// of no model (a card of no alert) is not recorded; the "can't read" card's are of the model ID the notifier gives them
// (card.ReadErrorModel).
func Send(rec Recorder, e Event) {
	if rec == nil || e.Model == "" || e.Kind == "" {
		return
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	if err := rec.Record(ctx, e); err != nil {
		slog.Warn("Recording an alert's event failed", "kind", e.Kind, "error", err)
	}
}
