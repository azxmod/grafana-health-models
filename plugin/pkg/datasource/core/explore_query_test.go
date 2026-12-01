package core

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// plainSource owns "m/" models and says nothing about signal queries; querySource also gives a signal its datasource.
type plainSource struct{ healthmodels.Source }

func (plainSource) Owns(id string) bool { return strings.HasPrefix(id, "m/") }

type querySource struct {
	plainSource
	q healthmodels.SignalDataQuery
}

func (s querySource) DataQuery(context.Context, string, healthmodels.Entity, healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	return s.q, nil
}

func TestExploreLinksASignalByItsSourcesDatasource(t *testing.T) {
	var e healthmodels.Entity
	dq := backend.DataQuery{TimeRange: backend.TimeRange{From: time.UnixMilli(1000), To: time.UnixMilli(2000)}}
	prom := healthmodels.SignalDataQuery{Datasource: &healthmodels.DatasourceRef{Type: "prometheus", UID: "amw"},
		Query: json.RawMessage(`{"expr":"up","range":true}`), Recorded: true}
	sig := healthmodels.Signal{SignalKind: "PrometheusMetricsQuery"}

	// No Azure Monitor datasource: a source that has signal queries still links, one that has none does not
	none := Env{App: appWithAzureMonitor("")}
	none.Sources = healthmodels.Sources{plainSource{}}
	if none.Explore(context.Background(), "m/shop", &e, dq) != nil {
		t.Error("a source without signal queries and no Azure Monitor datasource: want no links")
	}
	env := Env{Sources: healthmodels.Sources{querySource{q: prom}}, App: appWithAzureMonitor("")}
	link := env.Explore(context.Background(), "m/shop", &e, dq)
	if link == nil {
		t.Fatal("a source with signal queries: want links")
	}
	got, unfiltered := link(sig)
	u, err := url.Parse(got)
	if err != nil || u.Path != "/explore" || unfiltered != "" {
		t.Fatalf("link %q, %q: %v", got, unfiltered, err)
	}
	var panes map[string]struct {
		Datasource string            `json:"datasource"`
		Queries    []map[string]any  `json:"queries"`
		Range      map[string]string `json:"range"`
	}
	if err := json.Unmarshal([]byte(u.Query().Get("panes")), &panes); err != nil {
		t.Fatal(err)
	}
	p := panes["signal"]
	ds, _ := p.Queries[0]["datasource"].(map[string]any)
	if p.Datasource != "amw" || p.Queries[0]["expr"] != "up" || p.Queries[0]["refId"] != "A" || ds["type"] != "prometheus" ||
		p.Range["from"] != "1000" || p.Range["to"] != "2000" {
		t.Errorf("pane %+v; want the datasource, its query and the time range", p)
	}

	// A signal with no datasource or query (the source reads it itself) has no link
	env.Sources = healthmodels.Sources{querySource{q: healthmodels.SignalDataQuery{Reads: true}}}
	if got, _ := env.Explore(context.Background(), "m/shop", &e, dq)(sig); got != "" {
		t.Errorf("link %q for a signal the source reads itself; want none", got)
	}
}
