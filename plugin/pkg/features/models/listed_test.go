package models

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// listed reads the datasource's modelList frame through Grafana's query API: the "value" field holds the IDs.
func TestListedReadsTheModelListFrame(t *testing.T) {
	reply := `{"results":{"A":{"status":200,"frames":[{"schema":{"fields":[{"name":"value"},{"name":"text"}]},
		"data":{"values":[["/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/Shop","custom/shop"],["Shop","Shop (custom)"]]}}]}}}`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/datasources" {
			_, _ = w.Write([]byte(`[{"uid":"azxmod-healthmodels-datasource","type":"azxmod-healthmodels-datasource"}]`))
			return
		}
		if r.URL.Path != "/api/ds/query" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	a := &API{Lists: dsroute.New(grafana.NewClient(srv.URL, "t", srv.Client()))}
	ctx := context.Background()

	const azure = "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/Shop"
	for in, want := range map[string]string{
		"custom/shop":          "custom/shop",
		"Custom/Shop":          "custom/shop",
		" custom/shop ":        "custom/shop",
		strings.ToLower(azure): azure, // the source's casing is stored
	} {
		if got, err := a.listed(ctx, in); err != nil || got != want {
			t.Errorf("modelListed(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := a.listed(ctx, "custom/ghost"); !errors.Is(err, ErrUnlisted) {
		t.Errorf("an unlisted model: %v, want ErrUnlisted", err)
	}
	status, reply = http.StatusInternalServerError, `{"message":"down"}`
	if _, err := a.listed(ctx, "custom/shop"); err == nil || errors.Is(err, ErrUnlisted) {
		t.Errorf("an unreadable list: %v, want a read error", err)
	}
	if _, err := (&API{}).listed(ctx, "custom/shop"); err == nil {
		t.Error("without a service account the list can't be read")
	}
}
