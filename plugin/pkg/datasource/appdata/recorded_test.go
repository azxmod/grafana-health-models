package appdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
)

func TestRecordedHistoryClient(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if r.Header.Get("Authorization") != "Bearer token" || r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/history/entity" ||
			q.Get("model") != "m" || q.Get("entity") != "web" || q.Get("from") != "2026-10-01T00:00:00Z" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"start":"Healthy","transitions":[{"occurredAt":"2026-10-01T01:00:00Z","previousState":"Healthy","newState":"Degraded","reason":"Latency"}],"end":"Degraded","covered":true,"first":"2026-09-01T00:00:00Z","through":"2026-10-01T00:30:00Z"}`))
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	r := &RecordedHistory{HTTP: srv.Client()}
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	rec, err := r.RecordedEntityHistory(ctx, "m", "web", from, from.Add(24*time.Hour))
	if err != nil || !rec.OK || rec.Start != "Healthy" || rec.End != "Degraded" || len(rec.Transitions) != 1 || rec.Transitions[0].Reason != "Latency" ||
		!rec.Transitions[0].OccurredAt.Equal(from.Add(time.Hour)) || !rec.First.Equal(from.AddDate(0, 0, -30)) || !rec.Through.Equal(from.Add(30*time.Minute)) {
		t.Fatalf("%+v %v", rec, err)
	}
	// the same read again within a few seconds is not another round trip
	if _, err := r.RecordedEntityHistory(ctx, "m", "web", from, from.Add(24*time.Hour)); err != nil || calls != 1 {
		t.Fatalf("calls = %d, %v", calls, err)
	}
	if _, err := r.RecordedEntityHistory(ctx, "other", "web", from, from); err == nil {
		t.Error("an error answer is an error")
	}
}
