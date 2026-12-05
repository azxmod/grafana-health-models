package incidents

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// created is the sourceCreatedId of the alert of a state; in these tests Degraded carries Sev2 and Unhealthy Sev3, so that
// no code can take the worst state from the lower number.
func created(sev string) string {
	if sev == "Sev3" {
		return "m-k_Checkout_Unhealthy_1"
	}
	return "m-k_Checkout_Degraded_1"
}

var t0 = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

func at(m int) time.Time   { return t0.Add(time.Duration(m) * time.Minute) }
func end(m int) *time.Time { x := at(m); return &x }

func mk(entity, sev string, from int, to *time.Time) healthmodels.Alert {
	a := healthmodels.Alert{Entity: entity, EntityName: entity, Severity: sev, SourceCreatedID: created(sev), Condition: "Fired", Fired: at(from), Resolved: to,
		Description: "was " + sev, Name: "alert " + sev, State: "state " + sev}
	if to != nil {
		a.Condition = "Resolved"
	}
	return a
}

// An escalated and recovered incident the app has events for is one row: the timeline's start and end, the worst
// severity with its alert's description. Alerts it knows nothing of are merged by the gap.
func TestByKnownTakesTheIncidentsOfTheEvents(t *testing.T) {
	known := []Known{{Entity: "Checkout", Fired: at(0).UnixMilli(), Ended: at(30).UnixMilli(), State: "Unhealthy", Severity: "Sev3"}}
	got := ByKnown([]healthmodels.Alert{
		mk("Checkout", "Sev2", 0, end(10)), // Degraded
		mk("Checkout", "Sev3", 10, end(20)),
		mk("Checkout", "Sev2", 20, end(29)), // back to Degraded, recovered at 30
		mk("Search", "Sev2", 100, end(105)), // the plugin never posted these two
		mk("Search", "Sev2", 106, end(110)),
	}, known)
	if len(got) != 2 {
		t.Fatalf("%d rows, want 2: %+v", len(got), got)
	}
	search, checkout := got[0], got[1]
	if search.EntityName != "Search" || !search.Fired.Equal(at(100)) || !search.Resolved.Equal(at(110)) {
		t.Errorf("the gap fallback: %+v", search)
	}
	if checkout.Severity != "Sev3" || checkout.Description != "was Sev3" || checkout.Name != "alert Sev3" || checkout.State != "state Sev3" ||
		!checkout.Fired.Equal(at(0)) || checkout.Resolved == nil || !checkout.Resolved.Equal(at(30)) || checkout.Condition != "Resolved" {
		t.Errorf("the incident: %+v", checkout)
	}
}

// The row says how its incident ended, and nothing while it is open.
func TestByKnownCarriesTheEnding(t *testing.T) {
	known := []Known{{Entity: "Checkout", Fired: at(0).UnixMilli(), Ended: at(30).UnixMilli(), State: "Degraded", Severity: "Sev2", Ending: "resolved"}}
	got := ByKnown([]healthmodels.Alert{mk("Checkout", "Sev2", 0, end(29))}, known)
	if len(got) != 1 || got[0].Ending != "resolved" {
		t.Fatalf("ended: %+v", got)
	}
	open := []Known{{Entity: "Checkout", Fired: at(0).UnixMilli(), State: "Degraded", Severity: "Sev2"}}
	if got := ByKnown([]healthmodels.Alert{mk("Checkout", "Sev2", 0, nil)}, open); len(got) != 1 || got[0].Ending != "" {
		t.Errorf("open: %+v", got)
	}
}

// One team's manual Resolve ends the incident in the events while another's alert still fires: the row stays open.
func TestByKnownStaysOpenWhileAMemberFires(t *testing.T) {
	got := ByKnown([]healthmodels.Alert{mk("Checkout", "Sev2", 0, end(10)), mk("Checkout", "Sev3", 5, nil)},
		[]Known{{Entity: "checkout", Fired: at(0).UnixMilli(), Ended: at(10).UnixMilli()}})
	if len(got) != 1 || got[0].Resolved != nil || got[0].Condition != "Fired" || got[0].Severity != "Sev3" {
		t.Errorf("got %+v", got)
	}
}

// Every member resolved and no event that ended it: the row ends with the last member.
func TestByKnownEndsWithTheLastMember(t *testing.T) {
	got := ByKnown([]healthmodels.Alert{mk("Checkout", "Sev2", 0, end(10)), mk("Checkout", "Sev2", 5, end(12))},
		[]Known{{Entity: "checkout", Fired: at(0).UnixMilli()}})
	if len(got) != 1 || got[0].Resolved == nil || !got[0].Resolved.Equal(at(12)) || got[0].Condition != "Resolved" {
		t.Errorf("got %+v", got)
	}
}

func TestReadAsksTheAppForTheModelsIncidents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/timeline/incidents" || r.URL.Query().Get("model") != "m" ||
			r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`[{"entity":"checkout","fired":1000,"ended":2000,"state":"Unhealthy","severity":"Sev3"}]`))
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	got, err := Read(ctx, srv.Client(), appdata.Endpoint{}, "m", at(0), at(60))
	if err != nil || len(got) != 1 || got[0].Severity != "Sev3" || got[0].Ended != 2000 {
		t.Fatalf("got %+v, %v", got, err)
	}
	denied := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL, backend.AppClientSecret: "other"}))
	if _, err := Read(denied, srv.Client(), appdata.Endpoint{}, "m", at(0), at(60)); err == nil {
		t.Error("a refused read: want an error")
	}
}
