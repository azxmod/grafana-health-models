package alerts

import (
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// keyedFailing is a failing source that has a key.
type keyedFailing struct {
	failing
	key string
}

func (k keyedFailing) SourceKey() string { return k.key }

// keyedAzure is a source that answers, with a key.
type keyedAzure struct {
	dstest.AzureLike
	key string
}

func (k keyedAzure) SourceKey() string { return k.key }

// Each source has its own alerts rule, which asks for its source: a source that fails fails only its own query, and the
// other's alerts are read all the same. Without a source (the errors rule) every source is read, so the failure shows.
func TestFiredAlertsOfOneSource(t *testing.T) {
	good := keyedAzure{dstest.AzureLike{Source: dstest.Source{Prefix: "custom/", Model: "shop"}, Changed: time.Now()}, "custom"}
	bad := keyedFailing{failing{dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}, errors.New("no token")}, "azure"}
	d := ds(core.Env{Sources: healthmodels.Sources{bad, good}, App: dstest.Settings(dstest.AzureShop())})

	if got := firedLabels(t, d, `{"queryType":"firedAlerts","source":"custom"}`); len(got) != 1 {
		t.Errorf("custom's rule: %v; want its one alert, whatever Azure does", got)
	}
	if r := query(t, d, `{"queryType":"firedAlerts","source":"azure"}`); r.Error == nil {
		t.Error("azure's rule: no error, so its alerts would resolve")
	}
	if r := query(t, d, `{"queryType":"firedAlerts"}`); r.Error == nil {
		t.Error("every source: no error, so the errors rule would be quiet")
	}
	if r := query(t, d, `{"queryType":"firedAlerts","source":"nope"}`); r.Error == nil {
		t.Error("an unknown source: no error")
	}
}
