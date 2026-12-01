package alerts

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// grafanaAlerted says whether the plugin raises m's alerts from its health states (states.StateAlert): its
// source lets the model choose (Azure Monitor health models) and the app's settings choose Grafana alerts for it.
func (d *Views) grafanaAlerted(s appdata.AppSettings, m healthmodels.Model) bool {
	src, err := d.Sources.For(m.ID)
	return err == nil && healthmodels.HasAlertsChoice(src) && s.AlertsSourceOf(m.ID) == healthmodels.AlertFromGrafana
}

// stateAlerts are the alerts of the models set to Grafana alerts, from their health states: one for each entity that is
// Degraded or Unhealthy now. Models whose notifications are off and entities that define no alert for their
// state are left out before any history is read; the alert's severity is the entity's setting for the state. A model whose entities can't be read fails the answer, like Azure's alert read would.
func (d *Views) stateAlerts(ctx context.Context, models []healthmodels.Model, s appdata.AppSettings) ([]healthmodels.Alert, error) {
	var out []healthmodels.Alert
	for _, m := range models {
		if !d.grafanaAlerted(s, m) || !s.NotificationsOnFor(m.ID) {
			continue
		}
		// A model whose poll is overdue has its states shown Unknown; an alert query must not read that as the model
		// recovering (it would resolve the alerts and post Recovered cards), so it fails and the alerts are held
		if at, ok := d.Opt().ReadAt(ctx, m.ID); ok && healthmodels.Stale(at, time.Now()) {
			return nil, fmt.Errorf("%s was not read by the poll since %s: its states are unknown, so its alerts are held", m.Name, at.Format(time.RFC3339))
		}
		entities, err := d.Sources.Entities(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		prefix := strings.ToLower(m.ID) + "|"
		active := map[string]bool{}
		var open []healthmodels.Entity
		for _, e := range entities {
			if healthmodels.AlertFor(e, e.Properties.HealthState) == nil {
				continue
			}
			active[prefix+e.Name] = true
			open = append(open, e)
		}
		d.episodes.retain(prefix, active)
		eps := d.readEpisodes(ctx, m.ID, prefix, open)
		for _, e := range open {
			ep := eps[e.Name]
			out = append(out, states.StateAlert(healthmodels.ModelKindAzure, m.ID, m, e, ep.state, ep.at, ep.description))
		}
	}
	healthmodels.SortAlerts(out)
	return out, nil
}

// episode is one stretch of an entity in a state: when it began, and what was wrong when it was first seen. Both
// stay as they are for the whole stretch, so the alert's labels don't change and Grafana keeps one alert. A zero
// start (the history had nothing, or couldn't be read) stays zero too: the alert has no fired label.
type episode struct {
	state       string
	at          time.Time
	description string
}

// readEpisodes gives each entity's episode: the cached one while its state is the entity's, else a new one, started
// by the entity's last change into the state (one getHistory; the main and the enriched rule asking together share it).
// A history that can't be read is logged and gives a start of zero.
func (d *Views) readEpisodes(ctx context.Context, modelID, prefix string, entities []healthmodels.Entity) map[string]episode {
	out := make(map[string]episode, len(entities))
	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for _, e := range entities {
		state := e.Properties.HealthState
		key := prefix + e.Name
		if ep, ok := d.episodes.get(key); ok && ep.state == state {
			out[e.Name] = ep
			continue
		}
		g.Go(func() error {
			v, _, _ := d.episodes.flight.Do(key+"|"+state, func() (any, error) {
				now := time.Now()
				ep := episode{state: state, description: states.Cause(gctx, causeSource{d}, modelID, e)}
				_, transitions, _, err := d.Sources.EntityHistory(gctx, modelID, e.Name, d.Sources.LookBackFor(modelID, now), now)
				if err != nil {
					log.DefaultLogger.Warn("Reading an entity's history for its Grafana alert failed; the alert has no start", "entity", e.Name, "error", err)
				} else if n := len(transitions); n > 0 && transitions[n-1].NewState == state {
					ep.at = transitions[n-1].OccurredAt
				}
				d.episodes.put(key, ep)
				return ep, nil
			})
			mu.Lock()
			out[e.Name] = v.(episode)
			mu.Unlock()
			return nil
		})
	}
	_ = g.Wait()
	return out
}

// episodeCache keeps each Degraded or Unhealthy entity's episode (key: lower-case model ID, "|", entity name) until the
// entity leaves the state, with no time limit: the history is read once per change of state, and again only after
// a restart.
type episodeCache struct {
	mu     sync.Mutex
	m      map[string]episode
	flight singleflight.Group
}

func (c *episodeCache) get(key string) (episode, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ep, ok := c.m[key]
	return ep, ok
}

func (c *episodeCache) put(key string, ep episode) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]episode{}
	}
	c.m[key] = ep
}

// retain forgets the model's episodes (keys with prefix) of entities that are no longer in active.
func (c *episodeCache) retain(prefix string, active map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if strings.HasPrefix(k, prefix) && !active[k] {
			delete(c.m, k)
		}
	}
}

// causeSource is the datasource's sources as states.Cause reads them.
type causeSource struct{ *Views }

func (c causeSource) Entities(ctx context.Context, id string) ([]healthmodels.Entity, error) {
	return c.Sources.Entities(ctx, id)
}

func (c causeSource) Relationships(ctx context.Context, id string) ([]healthmodels.Relationship, error) {
	return c.Sources.Relationships(ctx, id)
}

func (c causeSource) NestedModel(id string, e healthmodels.Entity) (string, string) {
	n := c.Opt().NestedModel(id, e)
	return n.ID, n.Entity
}

func (c causeSource) ModelName(id string) string { return c.Sources.ModelName(id) }
