package notify

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// The alert's timeline (pkg/features/timeline) is the events the notifier writes where things happen (alertevents):
// each is told after the work it is about, and a failed write is only logged.

// Events is the recorder the notifier writes the alert events to; nil: none.
func (n *Notifier) Events() alertevents.Recorder { return n.events }

// emit records an event.
func (n *Notifier) emit(e alertevents.Event) {
	if n.events == nil {
		return
	}
	// The team's name is kept with the event, so it reads after the team is gone
	if f := n.operations().TeamName; e.Team != "" && f != nil {
		if name := f(e.Team); name != "" {
			detail := map[string]any{"teamName": name}
			for k, v := range e.Detail {
				detail[k] = v
			}
			e.Detail = detail
		}
	}
	alertevents.Send(n.events, e)
}

// storeImages is the card's images for its record (images.Store): the drawn PNGs go to the images table.
func (n *Notifier) storeImages(img card.GraphImage, keepPNG bool) *records.Images {
	if n.once != nil {
		return images.Store(img, keepPNG, n.once)
	}
	return images.Store(img, keepPNG, n.pics.Blobs)
}

// onceBlobs stores each image of one notification once, however many teams and channels it goes to: the second card
// of the same drawing gets the id of the first.
type onceBlobs struct {
	images.Blobs
	ids map[[32]byte]string
}

func (o *onceBlobs) PutImage(ctx context.Context, theme string, png []byte) (string, error) {
	k := sha256.Sum256(append([]byte(theme+"|"), png...))
	if id, ok := o.ids[k]; ok {
		return id, nil
	}
	id, err := o.Blobs.PutImage(ctx, theme, png)
	if err == nil {
		o.ids[k] = id
	}
	return id, err
}

// eventOf is an event of the notification's alert: its model, entity and the time it fired.
func eventOf(p card.Payload, kind alertevents.Kind, at time.Time) alertevents.Event {
	lead, _ := p.Lead()
	e := alertevents.Event{Model: lead.Labels["model_id"], Entity: lead.Labels["entity"], Kind: kind, At: at, Actor: alertevents.Plugin,
		Commitment: lead.Labels["commitment"], ModelName: lead.Labels["model"]}
	if lead.Labels["alertname"] == "DatasourceError" {
		// A read error is of no model: its events are the datasource's, one timeline per read error group
		e.Model, e.Entity, e.Commitment, e.ModelName = card.ReadErrorModel, card.GroupKey(p), card.ReadErrorTitle(lead), ""
	}
	if t, err := time.Parse(time.RFC3339, lead.Labels["fired"]); err == nil {
		e.Fired = t
	}
	return e
}

// eventFor is eventOf for an alert with a card: the alert is the card's incident, which it keeps under the time it opened
// (Timeline.Since) while Azure or Grafana raises it again with another severity and fired time (Degraded to
// Unhealthy), so the events of one card's incident are one timeline.
func (n *Notifier) eventFor(key string, p card.Payload, kind alertevents.Kind, at time.Time) alertevents.Event {
	e := eventOf(p, kind, at)
	if c, ok := n.messages.Get(key); ok && c.Timeline != nil && !c.Timeline.Since.IsZero() {
		e.Fired = c.Timeline.Since
	}
	return e
}

// sourceActor is who raised the alert: Azure Monitor, or Grafana for an alert the plugin raised from health states.
func sourceActor(p card.Payload) string {
	lead, _ := p.Lead()
	if lead.Labels["source"] == "grafana" || lead.Labels["azure_alert_id"] == "" {
		return alertevents.Grafana
	}
	return alertevents.Azure
}

// EventOfGroup is an event of the alert a team group's newest card is of (for the mute and maintenance packages, which
// know a group): its model, entity and fired time, the group's team and the card's key. ok is false when the group has
// no card of an alert.
func (n *Notifier) EventOfGroup(group string, kind alertevents.Kind, at time.Time) (alertevents.Event, bool) {
	var best records.Card
	var key string
	for k, c := range n.messages.CardsOf(group) {
		if c.Payload != nil && (key == "" || c.At.After(best.At)) {
			best, key = c, k
		}
	}
	if key == "" {
		return alertevents.Event{}, false
	}
	e := n.eventFor(key, *best.Payload, kind, at)
	e.Card, e.Team = key, plainTeam(TeamOfKey(key))
	return e, e.Model != ""
}

// EmitGroup records the event of kind for the group's alert, with the actor and the detail.
func (n *Notifier) EmitGroup(group string, kind alertevents.Kind, key, actor string, detail map[string]any) {
	if n.events == nil {
		return
	}
	if e, ok := n.EventOfGroup(group, kind, time.Now()); ok {
		// A mute set for an alert is one event whichever team's group it was found by: no team
		e.Key, e.Actor, e.Detail, e.Team = key, actor, detail, ""
		n.emit(e)
	}
}

// routeOf is how the destination's team got the alert: as a Following copy, as the model's owner (not acting
// on the entity), or as an Assigned subscriber.
func (n *Notifier) routeOf(d dest, p card.Payload) string {
	if _, copied := card.FollowOf(d.team); copied {
		return "following"
	}
	lead, _ := p.Lead()
	if lead.Labels["alertname"] == "DatasourceError" && lead.Labels["model_id"] == "" {
		// A read error goes to the teams that own a model; with none able to receive it, to every team with a chat
		if f := n.operations().Owners; f != nil && slices.Contains(f(), plainTeam(d.team)) {
			return "owner"
		}
		return ""
	}
	if f := n.operations().OwnerCard; f != nil && f(lead.Labels["model_id"], lead.Labels["entity"]) == d.team {
		return "owner"
	}
	return "assigned"
}

// plainTeam is the Grafana team's ID of a destination's team: a Following copy's is the followed team's.
func plainTeam(team string) string {
	if id, copied := card.FollowOf(team); copied {
		return id
	}
	return team
}

// eventsEvery is how often the lock holder forgets the events that are over (the watcher's round).
const eventsEvery = time.Hour

// pruneEvents forgets the alert events older than the timeline retention, at most once an hour.
func (n *Notifier) pruneEvents(ctx context.Context) {
	if n.events == nil || n.eventsKeep <= 0 || time.Since(n.eventsPruned) < eventsEvery {
		return
	}
	n.eventsPruned = time.Now()
	if err := n.events.Prune(ctx, time.Now().Add(-n.eventsKeep), n.messages.ImageIDs()); err != nil {
		n.eventsPruned = time.Time{}
		slog.Warn("Forgetting the alert events that are over failed", "error", err)
	}
}
