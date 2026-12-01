package alerts

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const shopID = "/shop"

func firedLabels(t *testing.T, d *Views, q string) []data.Labels {
	t.Helper()
	r := query(t, d, q)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	var out []data.Labels
	for _, f := range r.Frames {
		if l := dstest.Col(f, "Alert").Labels; len(l) > 0 {
			out = append(out, l)
		}
	}
	return out
}

// An Azure Monitor model reads Azure's alerts by default; set to Grafana alerts its states raise them instead, and
// Azure's own are not read, so nothing is posted twice.
func TestFiredAlertsFollowTheModelsAlertsSource(t *testing.T) {
	changed := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: changed}
	const q = `{"queryType":"firedAlerts"}`

	azure := firedLabels(t, ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(dstest.AzureShop())}), q)
	if len(azure) != 1 || azure[0]["source"] != "azure" || azure[0]["azure_alert_id"] != "/azure/alert/1" {
		t.Fatalf("default: %v; want Azure's one alert", azure)
	}

	grafana := firedLabels(t, ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())}), q)
	if len(grafana) != 2 {
		t.Fatalf("Grafana alerts: %v; want the two Unhealthy entities with alerts (not quiet) and not Azure's alert", grafana)
	}
	for _, l := range grafana {
		if l["source"] != "grafana" || l["state"] != "Unhealthy" || l["severity"] != "Sev1" || l["model_id"] != shopID {
			t.Errorf("labels = %v; want source grafana, Unhealthy, Sev1", l)
		}
		for _, k := range []string{"azure_alert_id", "azure_alert_url", "azure_state"} {
			if _, ok := l[k]; ok {
				t.Errorf("label %s on a Grafana alert; nothing to acknowledge", k)
			}
		}
		if l["fired"] != changed.Format(time.RFC3339) {
			t.Errorf("fired = %q; want the state's change %s", l["fired"], changed.Format(time.RFC3339))
		}
		if l["entity"] == "checkout" && (l["description"] != "Error rate" || l["commitment"] != "Checkout") {
			t.Errorf("checkout: description %q, commitment %q; want the failing signal's name, no reading", l["description"], l["commitment"])
		}
	}
}

// A model's row sets its alerts source, ignoring case; a model without one has Azure's.
func TestAlertsSourceOfAModel(t *testing.T) {
	on := true
	s := appdata.AppSettings{Models: map[string]appdata.ModelSettings{"/shop": {AlertsSource: "azure", Owner: "1", Notifications: &on}, "/other": {AlertsSource: "grafana"}}}
	if got := s.AlertsSourceOf(shopID); got != "azure" {
		t.Errorf("model set to azure = %s", got)
	}
	if got := s.AlertsSourceOf("/OTHER"); got != "grafana" {
		t.Errorf("model set to grafana = %s", got)
	}
	if got := (appdata.AppSettings{}).AlertsSourceOf("/x"); got != "azure" {
		t.Errorf("unset = %s; want azure", got)
	}
	if got := (appdata.AppSettings{Models: map[string]appdata.ModelSettings{"/x": {AlertsSource: "bogus"}}}).AlertsSourceOf("/x"); got != "azure" {
		t.Errorf("unknown value = %s; want azure", got)
	}

	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(s)})
	got := firedLabels(t, d, `{"queryType":"firedAlerts"}`)
	if len(got) != 1 || got[0]["source"] != "azure" {
		t.Errorf("default grafana, model overridden to azure: %v; want Azure's alert", got)
	}
}

// With Grafana alerts only the entities that define alerts for their state alert, each with its own severity; a
// single-model query follows the model's source too.
func TestGrafanaAlertsFollowTheEntitiesOwnSettings(t *testing.T) {
	state := "Degraded"
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now(), State: &state}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())})
	if l := labelsOf(t, d, "checkout"); l["state"] != "Degraded" || l["severity"] != "Sev3" {
		t.Errorf("degraded checkout: %v; want its Degraded setting, Sev3", l)
	}
	if l := labelsOf(t, d, "quiet"); l != nil {
		t.Errorf("quiet has no alerts but alerts: %v", l)
	}
	state = "Unhealthy"
	if l := labelsOf(t, d, "checkout"); l["severity"] != "Sev1" {
		t.Errorf("unhealthy checkout: %v; want Sev1", l)
	}
	got := firedLabels(t, d, `{"queryType":"firedAlerts","modelId":"/shop"}`)
	if len(got) != 2 || got[0]["source"] != "grafana" {
		t.Errorf("one model: %v; want its two Grafana alerts", got)
	}
}

func labelsOf(t *testing.T, d *Views, entity string) data.Labels {
	t.Helper()
	for _, l := range firedLabels(t, d, `{"queryType":"firedAlerts"}`) {
		if l["entity"] == entity {
			return l
		}
	}
	return nil
}

// An episode is read once: many reads of an unchanged state give identical labels and one history read per entity.
func TestStateAlertsReadTheHistoryOncePerEpisode(t *testing.T) {
	var reads atomic.Int32
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC), Reads: &reads}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())})
	first := labelsOf(t, d, "checkout")
	for i := 0; i < 5; i++ {
		if got := labelsOf(t, d, "checkout"); !maps.Equal(got, first) {
			t.Fatalf("read %d: labels %v differ from %v", i, got, first)
		}
	}
	if reads.Load() != 2 || first["fired"] != "2026-10-22T12:00:00Z" {
		t.Errorf("history reads = %d, fired = %q; want 2 (shop and checkout, once) and the change", reads.Load(), first["fired"])
	}
}

// A history that lags (its last change isn't the entity's state yet) gives an alert without a start, and the labels
// stay the same for the episode even once the history catches up.
func TestStateAlertsKeepAZeroStartForTheEpisode(t *testing.T) {
	var reads atomic.Int32
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now(), LastChange: "Healthy", Reads: &reads}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())})
	first := labelsOf(t, d, "checkout")
	if _, ok := first["fired"]; !ok && first == nil {
		t.Fatal("no alert")
	}
	if _, ok := first["fired"]; ok {
		t.Errorf("fired = %q; a lagging history gives no start", first["fired"])
	}
	src.LastChange = "" // caught up
	d.Sources = healthmodels.Sources{src}
	if got := labelsOf(t, d, "checkout"); !maps.Equal(got, first) {
		t.Errorf("labels changed within the episode: %v, was %v", got, first)
	}
	if reads.Load() != 2 {
		t.Errorf("history reads = %d; want 2", reads.Load())
	}
}

// A new state, or the same state after a recovery, is a new episode with its own start; the old one is forgotten.
func TestStateAlertsNewEpisodeGetsANewStart(t *testing.T) {
	state := "Degraded"
	var reads atomic.Int32
	at := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: at, State: &state, Reads: &reads}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())})
	if l := labelsOf(t, d, "checkout"); l["state"] != "Degraded" || l["fired"] != "2026-10-22T12:00:00Z" {
		t.Fatalf("degraded: %v", l)
	}
	state = "Unhealthy"
	src.Changed = at.Add(time.Hour)
	d.Sources = healthmodels.Sources{src}
	if l := labelsOf(t, d, "checkout"); l["state"] != "Unhealthy" || l["fired"] != "2026-10-22T13:00:00Z" {
		t.Errorf("worse: %v; want a new start", l)
	}
	state = "Healthy"
	if l := labelsOf(t, d, "checkout"); l != nil {
		t.Errorf("recovered: %v", l)
	}
	if _, ok := d.episodes.get("/shop|checkout"); ok {
		t.Error("the recovered entity's episode is kept")
	}
	state = "Unhealthy"
	src.Changed = at.Add(2 * time.Hour)
	d.Sources = healthmodels.Sources{src}
	if l := labelsOf(t, d, "checkout"); l["fired"] != "2026-10-22T14:00:00Z" {
		t.Errorf("again unhealthy: %v; want the new start", l)
	}
}

// A history that can't be read doesn't fail the answer: the alert has no start, for the episode.
func TestStateAlertsSurviveAFailedHistory(t *testing.T) {
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now(), HistoryErr: errors.New("throttled")}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())})
	l := labelsOf(t, d, "checkout")
	if l == nil || l["source"] != "grafana" {
		t.Fatalf("labels = %v; want the alert", l)
	}
	if _, ok := l["fired"]; ok {
		t.Errorf("fired = %q; want none", l["fired"])
	}
}

// Entities that define no alert cost no history read.
func TestStateAlertsReadNoHistoryForWhatIsNotPosted(t *testing.T) {
	var reads atomic.Int32
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now(), Reads: &reads}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())})
	firedLabels(t, d, `{"queryType":"firedAlerts"}`)
	if reads.Load() != 2 {
		t.Errorf("history reads = %d; want 2 (shop and checkout, not quiet)", reads.Load())
	}
}

// grafanaShop is the settings of the tests that run the shop model on Grafana alerts: owned, notifications on.
func grafanaShop() appdata.AppSettings {
	on := true
	return appdata.AppSettings{Models: map[string]appdata.ModelSettings{
		"/shop": {AlertsSource: "grafana", Owner: "1", Notifications: &on}}}
}

// polledAzure is an Azure-like source with a poll that last read its model at readAt.
type polledAzure struct {
	dstest.AzureLike
	readAt time.Time
}

func (polledAzure) PollModels(context.Context) ([]healthmodels.Model, error) { return nil, nil }
func (polledAzure) PollModel(context.Context, string) (healthmodels.ModelSnapshot, error) {
	return healthmodels.ModelSnapshot{}, nil
}
func (p polledAzure) ReadAt(context.Context, string) (time.Time, bool) { return p.readAt, true }

// A model the poll hasn't read for SnapshotStaleAfter has its states shown Unknown; the alerts query fails for it, so
// its alerts are held and not resolved, instead of answering with no alerts (the cards would turn Recovered).
func TestStateAlertsFailForAModelThePollDoesNotRead(t *testing.T) {
	src := polledAzure{AzureLike: dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}}
	const q = `{"queryType":"firedAlerts"}`
	src.readAt = time.Now().Add(-time.Minute)
	if got := firedLabels(t, ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())}), q); len(got) != 2 {
		t.Fatalf("fresh poll: %v; want the two alerts", got)
	}
	src.readAt = time.Now().Add(-healthmodels.SnapshotStaleAfter - time.Minute)
	r := query(t, ds(core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(grafanaShop())}), q)
	if r.Error == nil || !strings.Contains(r.Error.Error(), "alerts are held") {
		t.Fatalf("stale poll: error %v, frames %d; want the query to fail", r.Error, len(r.Frames))
	}
}
