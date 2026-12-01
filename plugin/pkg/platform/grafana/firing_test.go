package grafana

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func TestWhatStillFiresIsReadAmongTheAppsRules(t *testing.T) {
	var query url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		_, _ = w.Write([]byte(`[{"labels":{"alertname":"DatasourceError","` + card.EnrichedLabel + `":""},"startsAt":"2026-10-22T09:00:00Z"}]`))
	}))
	defer srv.Close()
	alerts, err := NewClient(srv.URL, "sa", srv.Client()).FiringNow(context.Background(), map[string]string{"alertname": "DatasourceError"})
	if err != nil || len(alerts) != 1 {
		t.Fatalf("FiringNow = %v, %v", alerts, err)
	}
	filters := strings.Join(query["filter"], " ")
	if !strings.Contains(filters, `__alert_rule_uid__=~"(azxmod-healthmodels-alerts|azxmod-healthmodels-errors)(-[0-9a-f]{8})?"`) ||
		!strings.Contains(filters, `alertname="DatasourceError"`) || query.Get("silenced") != "false" {
		t.Errorf("query = %v", query)
	}
}

func TestActiveNowIncludesTheAlertsASilenceHoldsBack(t *testing.T) {
	var query url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		_, _ = w.Write([]byte(`[{"labels":{"model_id":"m"},"startsAt":"2026-10-22T09:00:00Z"}]`))
	}))
	defer srv.Close()
	alerts, err := NewClient(srv.URL, "sa", srv.Client()).ActiveNow(context.Background(), map[string]string{"model_id": "m"})
	if err != nil || len(alerts) != 1 || query.Get("silenced") != "true" || query.Get("inhibited") != "true" || query.Get("active") != "true" {
		t.Errorf("ActiveNow = %v, %v; query %v", alerts, err, query)
	}
}
