package timeline

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
)

// imageGrace is how long a stored image is kept whatever refers to it: it may be on its way into a record.
const imageGrace = time.Hour

// Store keeps the alert events and the tree images in the plugin's database (tables hm_alert_events and hm_images).
// The handle is taken at each call: the database may still be opening, or failed (the call then fails, and the
// notifier only logs it).
type Store struct{ H func() (*db.DB, error) }

var _ alertevents.Recorder = Store{}

// Record stores the event, with the names of the alert (its commitment and model) in the detail.
func (s Store) Record(ctx context.Context, e alertevents.Event) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	detail := map[string]any{}
	for k, v := range e.Detail {
		detail[k] = v
	}
	if e.Commitment != "" {
		detail["commitment"] = e.Commitment
	}
	if e.ModelName != "" {
		detail["model"] = e.ModelName
	}
	text := "{}"
	if len(detail) > 0 {
		b, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		text = string(b)
	}
	// The incident's end follows its events, in the transaction that stores the event: what ends it sets the time, what
	// opens it again clears it
	var change db.IncidentChange
	switch e.Kind {
	case alertevents.Recovered, alertevents.Closed, alertevents.Resolved:
		change = db.EndsIncident
	case alertevents.Fired, alertevents.Back, alertevents.Flapping, alertevents.State:
		change = db.ReopensIncident
	}
	return d.AddAlertEvent(ctx, db.AlertEvent{Model: e.Model, Entity: e.Entity, Fired: e.Fired, Key: e.NaturalKey(), At: e.At,
		Kind: string(e.Kind), Actor: e.Actor, Card: e.Card, Team: e.Team, Detail: text, ImageID: e.Image, Incident: change})
}

// Prune forgets the events before the time, and the images that no event shows and no card's record names.
func (s Store) Prune(ctx context.Context, before time.Time, keep map[string]bool) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	if _, err = d.PruneAlertEvents(ctx, before); err != nil {
		return err
	}
	if _, err = d.PruneIncidents(ctx, before); err != nil {
		return err
	}
	_, err = d.PruneImages(ctx, time.Now().Add(-imageGrace), keep)
	return err
}

// PutImage stores the PNG under the hash of its bytes.
func (s Store) PutImage(ctx context.Context, theme string, data []byte) (string, error) {
	d, err := s.H()
	if err != nil {
		return "", err
	}
	p := db.Image{Theme: theme, PNG: data}
	if c, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
		p.Width, p.Height = c.Width, c.Height
	}
	return d.PutImage(ctx, p)
}

// IncidentNumber is the running number of the incident (hm_incidents).
func (s Store) IncidentNumber(ctx context.Context, model, entity string, fired time.Time) (int64, error) {
	d, err := s.H()
	if err != nil {
		return 0, err
	}
	return d.IncidentNumber(ctx, model, entity, fired)
}

// EndIncident records when the incident ended (hm_incidents), for an incident no card was posted for.
func (s Store) EndIncident(ctx context.Context, model, entity string, fired, ended time.Time) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.EndIncident(ctx, model, entity, fired, ended)
}

// IncidentStartNear is the start of the entity's incident the alert at fired is part of: one that opened within gap
// before it and has no end, or ended no more than gap before it (hm_incidents).
func (s Store) IncidentStartNear(ctx context.Context, model, entity string, fired time.Time, gap time.Duration) (time.Time, bool, error) {
	d, err := s.H()
	if err != nil {
		return time.Time{}, false, err
	}
	return d.IncidentStartNear(ctx, model, entity, fired, gap)
}

// Image is the stored PNG.
func (s Store) Image(ctx context.Context, id string) ([]byte, bool, error) {
	d, err := s.H()
	if err != nil {
		return nil, false, err
	}
	p, ok, err := d.Image(ctx, id)
	return p.PNG, ok, err
}

// read is the alert's events and the time the record is complete from.
func (s Store) read(ctx context.Context, model, entity string, fired time.Time) ([]db.AlertEvent, time.Time, error) {
	d, err := s.H()
	if err != nil {
		return nil, time.Time{}, err
	}
	// An alert raised again within an incident (Degraded to Unhealthy) is read as the incident it belongs to
	if !fired.IsZero() {
		if incident, ok, err := d.AlertIncidentAt(ctx, model, entity, fired); err != nil {
			return nil, time.Time{}, err
		} else if ok {
			fired = incident
		}
	}
	events, err := d.AlertEvents(ctx, model, entity, fired)
	if err != nil {
		return nil, time.Time{}, err
	}
	from, err := d.AlertEventsFrom(ctx)
	return events, from, err
}
