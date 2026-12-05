package azure

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A Log Analytics query is in the read counts (ReadStats), with the ones that failed.
func TestLogAnalyticsQueriesAreCounted(t *testing.T) {
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"tables":[{"name":"PrimaryResult","columns":[],"rows":[]}]}`))
	}))
	defer srv.Close()
	c := NewTestClient(srv.URL, srv.Client()).WithLogs(srv.URL, srv.Client())
	ws := "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg/providers/Microsoft.OperationalInsights/workspaces/w"
	for range 2 {
		if _, err := c.QueryLogs(t.Context(), ws, "x", time.Time{}, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	fail = true
	_, _ = c.QueryLogs(t.Context(), ws, "x", time.Time{}, time.Time{})
	for _, s := range c.ReadStats() {
		if s.Kind == "Log Analytics query" {
			if s.Requests != 3 || s.Failed != 1 {
				t.Errorf("%+v, want 3 requests and 1 failed", s)
			}
			return
		}
	}
	t.Errorf("no Log Analytics query in %+v", c.ReadStats())
}
