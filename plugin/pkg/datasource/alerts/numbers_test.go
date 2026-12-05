package alerts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

type numberAsk struct {
	Model     string `json:"model"`
	Incidents []struct {
		Entity string `json:"entity"`
		Fired  int64  `json:"fired"`
	} `json:"incidents"`
}

func appCtx(url string) context.Context {
	return config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: url, backend.AppClientSecret: "token"}))
}

// Incidents the app has no events for (never posted) are numbered by the app when listed: one request for the list, with
// the entity label (not the display name) and the start; the Firing list's alert takes the number of the incident row it
// falls in (an escalation is the one incident).
func TestListedIncidentsAreNumberedByTheApp(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 437_000_000, time.UTC) // (a source's time has milliseconds, the key whole seconds)
	t1, t2 := t0.Add(5*time.Minute), t0.Add(6*time.Minute)
	alerts := []healthmodels.Alert{
		{EntityName: "checkout", Entity: "Checkout commitment", Severity: "Sev2", SourceCreatedID: "m-k_Checkout_Degraded_1", Condition: "Resolved", Fired: t0, Resolved: &t1},
		{EntityName: "checkout", Entity: "Checkout commitment", Severity: "Sev3", SourceCreatedID: "m-k_Checkout_Unhealthy_1", Condition: "Fired", Fired: t1},
		{EntityName: "search", Entity: "Product search", Severity: "Sev2", SourceCreatedID: "m-k_Search_Degraded_1", Condition: "Resolved", Fired: t0, Resolved: &t2},
	}
	requests := 0
	var asked numberAsk
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/incidents") { // no events
			_, _ = w.Write([]byte(`[]`))
			return
		}
		requests++
		_ = json.NewDecoder(r.Body).Decode(&asked)
		out := make([]int64, len(asked.Incidents))
		for i := range out {
			out[i] = int64(41 + i)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	ctx := appCtx(srv.URL)
	d := ds(core.Env{AppHTTP: srv.Client()})

	rows := d.numberRows(ctx, "m", d.historyRows(ctx, "m", alerts, t0, t2))
	if requests != 1 || len(asked.Incidents) != 2 || asked.Model != "m" {
		t.Fatalf("requests %d, asked %+v", requests, asked)
	}
	for _, in := range asked.Incidents {
		if in.Entity != "checkout" && in.Entity != "search" {
			t.Errorf("asked for %q, want the entity label", in.Entity)
		}
	}
	for _, r := range rows {
		if r.Incident == 0 {
			t.Errorf("a row without a number: %+v", r)
		}
	}
	firing := d.numbered(ctx, "m", alerts[1:2], alerts, t0, t2)
	if len(firing) != 1 || firing[0].Incident == 0 {
		t.Fatalf("firing: %+v", firing)
	}
	for _, r := range rows {
		if r.EntityName == "checkout" && r.Incident != firing[0].Incident {
			t.Errorf("the firing alert has %d, its incident's row %d", firing[0].Incident, r.Incident)
		}
	}
}

// A number the app already made for an incident it has no events for is on the row without another request.
func TestNumberedIncidentsAreNotAskedAgain(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 437_000_000, time.UTC)
	t1 := t0.Add(5 * time.Minute)
	alerts := []healthmodels.Alert{{EntityName: "checkout", Entity: "Checkout commitment", SourceCreatedID: "m-k_Checkout_Degraded_1", Condition: "Resolved", Fired: t0, Resolved: &t1}}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/incidents") {
			_, _ = w.Write([]byte(`[{"entity":"Checkout","fired":` + strconv.FormatInt(t0.Unix()*1000, 10) + `,"number":77,"numberOnly":true}]`))
			return
		}
		requests++
	}))
	defer srv.Close()
	ctx := appCtx(srv.URL)
	d := ds(core.Env{AppHTTP: srv.Client()})
	rows := d.numberRows(ctx, "m", d.historyRows(ctx, "m", alerts, t0, t1))
	if len(rows) != 1 || rows[0].Incident != 77 || requests != 0 {
		t.Errorf("rows %+v, requests %d", rows, requests)
	}
}

// An app that doesn't answer leaves the lists without numbers; the rows still come.
func TestListsRenderWithoutNumbersWhenTheAppIsDown(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(5 * time.Minute)
	alerts := []healthmodels.Alert{{EntityName: "checkout", Entity: "Checkout", SourceCreatedID: "m-k_Checkout_Degraded_1", Condition: "Fired", Fired: t0}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	defer srv.Close()
	ctx := appCtx(srv.URL)
	d := ds(core.Env{AppHTTP: srv.Client()})
	rows := d.numberRows(ctx, "m", d.historyRows(ctx, "m", alerts, t0, t1))
	if len(rows) != 1 || rows[0].Incident != 0 {
		t.Errorf("history: %+v", rows)
	}
	firing := d.numbered(ctx, "m", alerts, alerts, t0, t1)
	if len(firing) != 1 || firing[0].Incident != 0 {
		t.Errorf("firing: %+v", firing)
	}
}
