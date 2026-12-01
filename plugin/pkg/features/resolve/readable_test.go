package resolve

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// The read that says whether a datasource reads again is the rule's: for the models it owns only when there are several
// datasources, else the plain query (as the rule is).
func TestReadableAsksForOwnedModelsOnlyWithSeveralDatasources(t *testing.T) {
	for _, tc := range []struct {
		list  string
		owned bool
	}{
		{`[{"uid":"azxmod-healthmodels-datasource","type":"azxmod-healthmodels-datasource"}]`, false},
		{`[{"uid":"azxmod-healthmodels-datasource","type":"azxmod-healthmodels-datasource"},{"uid":"b","type":"azxmod-healthmodels-datasource"}]`, true},
	} {
		var asked string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/datasources" {
				_, _ = w.Write([]byte(tc.list))
				return
			}
			b, _ := io.ReadAll(r.Body)
			asked = string(b)
			_, _ = w.Write([]byte(`{"results":{"A":{"frames":[]}}}`))
		}))
		c := grafana.NewClient(srv.URL, "sa", srv.Client())
		if err := DatasourceReadable(c, dsroute.New(c))(context.Background(), "b"); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if has := strings.Contains(asked, `"owned":true`); has != tc.owned || !strings.Contains(asked, `"uid":"b"`) {
			t.Errorf("asked %s; want owned %v on b", asked, tc.owned)
		}
	}
}
