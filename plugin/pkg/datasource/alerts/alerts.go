package alerts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// commitments lists the entities with the commitment tag: state, health objective, the share of the time
// range they were healthy, time degraded and unhealthy, and active alerts.
func (d *Views) commitments(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	commitments, err := d.commitmentEntities(ctx, q)
	if err != nil {
		return nil, err
	}
	gaps := d.ObjectiveGaps(ctx, q.ModelID, dq.TimeRange.From, dq.TimeRange.To)
	times, failed, err := d.StateTimes(ctx, q, commitments, dq.TimeRange.From, dq.TimeRange.To, gaps)
	if err != nil {
		return nil, err
	}
	alerts, alertsErr := d.Opt().Alerts(ctx, q.ModelID, "", dq.TimeRange.From, dq.TimeRange.To)
	if core.IsNotSupported(alertsErr) {
		alertsErr = nil
	}
	// Incidents, as the History view lists them (an alert per state change within one is not another alert)
	alerts = d.historyRows(ctx, q.ModelID, alerts, dq.TimeRange.From, dq.TimeRange.To)
	f := commitmentsFrame(commitments, times, alerts, core.LeftOut(gaps, commitments, dq.TimeRange.From, dq.TimeRange.To))
	if alertsErr != nil || len(failed) > 0 {
		f.Meta = &data.FrameMeta{}
		if alertsErr != nil {
			f.Meta.Notices = append(f.Meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
				Text: "Alerts could not be read: " + alertsErr.Error()})
		}
		if len(failed) > 0 {
			f.Meta.Notices = append(f.Meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
				Text: fmt.Sprintf("History could not be read for: %v", failed)})
		}
	}
	return data.Frames{f}, nil
}

// commitmentEntities returns the model's commitments (healthmodels.IsCommitment), by display name.
func (d *Views) commitmentEntities(ctx context.Context, q core.Query) ([]healthmodels.Entity, error) {
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	var commitments []healthmodels.Entity
	for _, e := range entities {
		if healthmodels.IsCommitment(e, healthmodels.ModelName(q.ModelID)) {
			commitments = append(commitments, e)
		}
	}
	sort.Slice(commitments, func(i, j int) bool { return core.DisplayName(commitments[i]) < core.DisplayName(commitments[j]) })
	return commitments, nil
}

// alerts lists the model's alerts raised in the time range, or with q.ActiveOnly those firing now, however long ago
// they fired (read back as far as healthmodels.LookBack). With q.ModelIDs it lists those of every model in one table
// (alertsOfModels).
func (d *Views) alerts(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	ctx, stale := healthmodels.WithStaleNotes(ctx)
	if len(q.ModelIDs) > 0 {
		return d.alertsOfModels(ctx, q, dq, stale)
	}
	alerts, err := d.alertRows(ctx, q, dq)
	if err != nil {
		return nil, err
	}
	// A source without alerts: an empty table
	f := alertsFrame(q.ModelID, alerts)
	core.NoteReads(f, stale())
	return data.Frames{f}, nil
}

// alertRows is the model's rows of the alerts view (alerts).
func (d *Views) alertRows(ctx context.Context, q core.Query, dq backend.DataQuery) ([]healthmodels.Alert, error) {
	from := dq.TimeRange.From
	if q.ActiveOnly {
		from = d.Sources.LookBackFor(q.ModelID, time.Now())
		// what is firing needs the fired alerts only, a smaller read than the resolved ones too
		ctx = healthmodels.AsFiringOnly(ctx)
	}
	alerts, err := d.Opt().Alerts(ctx, q.ModelID, q.Entity, from, dq.TimeRange.To)
	if err != nil && !core.IsNotSupported(err) {
		return nil, err
	}
	if q.ActiveOnly {
		firing := slices.DeleteFunc(slices.Clone(alerts), func(a healthmodels.Alert) bool { return !isFiring(a) })
		return d.numbered(ctx, q.ModelID, firing, alerts, from, dq.TimeRange.To), nil
	}
	// the history: a row per incident, not per alert raised within it, each with its number
	return d.numberRows(ctx, q.ModelID, d.historyRows(ctx, q.ModelID, alerts, from, dq.TimeRange.To)), nil
}

// alertCount is one row, never an empty frame: Active (the alerts firing now, whatever the time range) and Raised
// (the alerts that fired in the time range, firing or resolved), for the model or q.Entity.
func (d *Views) alertCount(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	from := d.Sources.LookBackFor(q.ModelID, time.Now())
	if dq.TimeRange.From.Before(from) {
		from = dq.TimeRange.From
	}
	alerts, err := d.Opt().Alerts(ctx, q.ModelID, q.Entity, from, dq.TimeRange.To)
	if err != nil && !core.IsNotSupported(err) {
		return nil, err
	}
	f := alertCountFrame(alerts, dq.TimeRange.From, dq.TimeRange.To)
	// Raised counts incidents, as the History view lists them
	inRange := slices.DeleteFunc(slices.Clone(alerts), func(a healthmodels.Alert) bool {
		return a.Fired.Before(dq.TimeRange.From) || a.Fired.After(dq.TimeRange.To)
	})
	f.Fields[1].Set(0, int64(len(d.historyRows(ctx, q.ModelID, inRange, dq.TimeRange.From, dq.TimeRange.To))))
	return data.Frames{f}, nil
}

// isFiring reports whether the alert is firing now.
func isFiring(a healthmodels.Alert) bool { return a.Condition == "Fired" && a.Resolved == nil }

// firedAlertsHeartbeat is logged on every successful firedAlerts query; the Container Apps example's heartbeat alert searches
// Grafana's console logs for it.
const firedAlertsHeartbeat = "Fired Azure alerts read"

// firedAlerts returns the Azure Monitor alerts that are currently fired (raised in the last 30 days, AlertLookback), for the
// alert rule that posts them to Teams: Azure decides what alerts, Grafana delivers it. Every visible model's
// (one Resource Graph query), or only q.ModelID's; models opted out or in maintenance (tags) are left out, and
// every alert Azure fires of a model on Azure alerts is delivered, while a model on Grafana alerts (and a custom
// model) alerts for the entities that define alerts, each on its own state. With a Source (its key) only that source's models and
// alerts are read: each source has its own rule, so a source that fails holds back only its own alerts. Errors fail
// the whole query, so the rule alerts on them rather than going quiet. A source that isn't ready yet (healthmodels.ErrNotReady) makes the whole answer no frames for a grace
// period (notReady), the other sources' alerts included, then it is an error. "Nothing fired" is one series at 0:
// the first rule keeps its alerts on no data and resolves them on 0.
func (d *Views) firedAlerts(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	ctx = healthmodels.AsRuleRead(ctx)
	now := time.Now()
	settings, err := d.Settings(ctx)
	if err != nil {
		return nil, err
	}
	sources := d.Sources
	if q.Source != "" {
		if sources = d.sourceByKey(q.Source); len(sources) == 0 {
			return nil, fmt.Errorf("no source %q", q.Source)
		}
	}
	// A list that can't be read fails the answer below, after the alert read (its error is the more telling)
	list, listErr := sources.Models(ctx)
	opt := core.Optional{Sources: sources}
	if bool(q.Owned) && d.Routes != nil {
		// Only the models this datasource owns (the route), so that no alert is raised by two datasources' rules; a
		// shared source (custom models) is read only when it has such a model, an Azure source always, so that its errors alert
		owns, err := d.Routes.Owns(ctx)
		if err != nil {
			return nil, err
		}
		list = slices.DeleteFunc(slices.Clone(list), func(m healthmodels.Model) bool { return !owns(m.ID) })
		opt = core.Optional{Sources: sourcesWith(sources, list)}
	}
	// The models set to Grafana alerts: their alerts come from their health states below, Azure's own are not read
	grafana := map[string]bool{}
	for _, m := range list {
		if d.grafanaAlerted(settings, m) {
			grafana[strings.ToLower(m.ID)] = true
		}
	}
	var alerts []healthmodels.Alert
	skipped := 0
	if q.ModelID != "" {
		if !grafana[strings.ToLower(q.ModelID)] {
			alerts, err = d.Opt().Alerts(ctx, q.ModelID, "", d.Sources.LookBackFor(q.ModelID, now), now)
			for i := range alerts {
				alerts[i].ModelID = q.ModelID
			}
			if errors.Is(err, healthmodels.ErrNotReady) && d.notReady().Waiting(q.ModelID) {
				alerts, err, skipped = nil, nil, 1
			} else if err == nil {
				d.notReady().Ready(q.ModelID)
			}
		}
	} else {
		if len(opt.Sources) > 0 {
			alerts, skipped, err = opt.FiredAlerts(ctx, now, d.notReady())
		}
		alerts = slices.DeleteFunc(alerts, func(a healthmodels.Alert) bool { return grafana[strings.ToLower(a.ModelID)] })
	}
	if err == nil {
		err = listErr
	}
	if err != nil {
		return nil, err
	}
	var forModels []healthmodels.Model
	for _, m := range list {
		if grafana[strings.ToLower(m.ID)] && (q.ModelID == "" || strings.EqualFold(m.ID, q.ModelID)) {
			forModels = append(forModels, m)
		}
	}
	fromStates, err := d.stateAlerts(ctx, forModels, settings)
	if err != nil {
		return nil, err
	}
	alerts = append(alerts, fromStates...)
	posted := postedAlerts(alerts, list, settings.NotificationsOnFor)
	// The heartbeat: the Container Apps example's Azure log alert fires when this line stops (the rule isn't running)
	log.DefaultLogger.Info(firedAlertsHeartbeat, "fired", len(alerts), "posted", len(posted), "notReady", skipped)
	if skipped > 0 {
		// A source is not ready yet: the image is partial, and the alerts of the others would make the missing
		// ones look resolved. No data for everything, so the rules keep every alert as it is (new ones wait).
		return data.Frames{}, nil
	}
	frames := firedAlertFrames(posted)
	if len(frames) == 0 {
		// Nothing fired is an answer, unlike no frames: a series at 0, which no rule fires on
		frames = data.Frames{noAlertsFrame()}
	}
	return frames, nil
}

// noAlertsFrame is the series at 0 that says the read worked and nothing is fired.
func noAlertsFrame() *data.Frame {
	f := data.NewFrame("", data.NewField("Alert", data.Labels{}, []float64{0}))
	f.Meta = &data.FrameMeta{Type: data.FrameTypeNumericMulti, TypeVersion: data.FrameTypeVersion{0, 1}}
	return f
}

// postedAlerts keeps the fired alerts Grafana posts: raised by a visible model (models) that isn't opted out
// (notificationsOn false: its Notifications model setting switched off). Which entities alert is the entities' own
// setting, decided where the alerts are raised (healthmodels.AlertFor).
func postedAlerts(alerts []healthmodels.Alert, models []healthmodels.Model, notificationsOn func(modelID string) bool) []firedAlert {
	byID := map[string]healthmodels.Model{}
	for _, m := range models {
		byID[strings.ToLower(m.ID)] = m
	}
	var posted []firedAlert
	for _, a := range alerts {
		m, ok := byID[strings.ToLower(a.ModelID)]
		if !ok || !notificationsOn(m.ID) || a.Condition != "Fired" {
			continue
		}
		posted = append(posted, firedAlert{Alert: a, Model: m})
	}
	return posted
}

// sourcesWith are the sources a datasource reads the fired alerts of when it owns models: every source of sources but a
// shared one (healthmodels.Shared) that has none of them.
func sourcesWith(sources healthmodels.Sources, owned []healthmodels.Model) healthmodels.Sources {
	var out healthmodels.Sources
	for _, src := range sources {
		if _, shared := src.(healthmodels.Shared); shared && !slices.ContainsFunc(owned, func(m healthmodels.Model) bool { return healthmodels.Sources{src}.Owns(m.ID) }) {
			continue
		}
		out = append(out, src)
	}
	return out
}

// sourceByKey is the source with that key (Sources.Key), alone; none when there is no such source.
func (d *Views) sourceByKey(key string) healthmodels.Sources {
	for i, src := range d.Sources {
		if d.Sources.Key(i) == key {
			return healthmodels.Sources{src}
		}
	}
	return nil
}
