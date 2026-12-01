package alerts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
)

func TestOpenCardsFrames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/open-cards" || r.URL.Query().Get("team") != "7" ||
			r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`[{"labels":{"azxmod_enriched":"true","commitment":"Checkout","state":"Unhealthy","summary":"Checkout is unhealthy","image_url":"https://img/s.png?sig=a%2Fb"}}]`))
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	d := ds(core.Env{AppHTTP: srv.Client()})

	frames, err := d.openCards(ctx, core.Query{Team: "7"}, backend.DataQuery{})
	if err != nil || len(frames) != 1 {
		t.Fatalf("frames = %v, %v; want one per card", frames, err)
	}
	f := dstest.Col(frames[0], "Card")
	if v, _ := f.At(0).(float64); v != 1 {
		t.Errorf("value = %v, want 1", f.At(0))
	}
	if f.Labels["commitment"] != "Checkout" || f.Labels["azxmod_enriched"] != "true" || f.Labels["summary"] != "Checkout is unhealthy" {
		t.Errorf("labels = %v", f.Labels)
	}
	if f.Labels["image_url"] != "https://img/s.png?sig=a%2Fb" {
		t.Errorf("image_url = %s", f.Labels["image_url"])
	}

	// A refused read fails the query (the rule maps that to Normal)
	denied := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL, backend.AppClientSecret: "other"}))
	if _, err := d.openCards(denied, core.Query{Team: "7"}, backend.DataQuery{}); err == nil {
		t.Error("refused read: want an error")
	}
}

// A rule without a team asks the app nothing.
func TestOpenCardsWithoutATeamAreNone(t *testing.T) {
	d := ds(core.Env{AppHTTP: http.DefaultClient})
	if frames, err := d.openCards(context.Background(), core.Query{}, backend.DataQuery{}); err != nil || len(frames) != 0 {
		t.Errorf("%v, %v; want none", frames, err)
	}
}

func TestOpenCardsNeedsNoModel(t *testing.T) {
	if (core.Query{QueryType: core.QueryTypeOpenCards}).NeedsModel() {
		t.Error("openCards reads the app's cards, not a model")
	}
}
