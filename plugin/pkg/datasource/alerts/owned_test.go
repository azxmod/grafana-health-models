package alerts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// owners is a datasource's route: the models it owns.
type owners struct {
	ids []string
	err error
}

func (o owners) Owns(context.Context) (func(string) bool, error) {
	return func(id string) bool {
		for _, x := range o.ids {
			if strings.EqualFold(x, id) {
				return true
			}
		}
		return false
	}, o.err
}

// failing is an Azure-like source whose fired alerts can not be read.
type failing struct {
	dstest.AzureLike
	err error
}

func (f failing) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return nil, f.err
}

// sharedSource is a source every datasource serves alike
type sharedSource struct{ failing }

func (sharedSource) SharedAcrossDatasources() {}

// A rule on a datasource asks for the models it owns (owned): the alerts of a model another datasource owns are left
// out, so two datasources that list the same model raise its alert once; unscoped, the query is what it was.
func TestFiredAlertsOwned(t *testing.T) {
	src := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}
	env := func(o owners) core.Env {
		return core.Env{Sources: healthmodels.Sources{src}, App: dstest.Settings(dstest.AzureShop()), Routes: o}
	}
	const owned, unscoped = `{"queryType":"firedAlerts","owned":true}`, `{"queryType":"firedAlerts"}`
	if got := firedLabels(t, ds(env(owners{ids: []string{"/SHOP"}})), owned); len(got) != 1 {
		t.Errorf("owner: %v; want Azure's one alert", got)
	}
	if got := firedLabels(t, ds(env(owners{})), owned); len(got) != 0 {
		t.Errorf("not the owner: %v; want none", got)
	}
	if got := firedLabels(t, ds(env(owners{})), unscoped); len(got) != 1 {
		t.Errorf("unscoped: %v; want every model's", got)
	}
	// The route can't be read: the query fails (a guess could post an alert twice)
	if r := query(t, ds(env(owners{err: errors.New("app down")})), owned); r.Error == nil {
		t.Error("no route: want an error")
	}
}

// The errors rule of a datasource that owns nothing still reads its Azure source: its failure is what it alerts on. A
// shared source (custom models) it owns no model of is left alone.
func TestOwnedReadsTheAzureSourceAlways(t *testing.T) {
	broken := failing{dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}, errors.New("AADSTS7000215: invalid secret")}
	d := ds(core.Env{Sources: healthmodels.Sources{broken}, App: dstest.Settings(dstest.AzureShop()), Routes: owners{}})
	if r := query(t, d, `{"queryType":"firedAlerts","owned":true}`); r.Error == nil || !strings.Contains(r.Error.Error(), "AADSTS7000215") {
		t.Errorf("a failing datasource that owns nothing: %v; want its error", r.Error)
	}
	shared := sharedSource{failing{dstest.AzureLike{Source: dstest.Source{Prefix: "custom/", Model: "demo"}, Changed: time.Now()}, errors.New("custom is down")}}
	azure := dstest.AzureLike{Source: dstest.Source{Prefix: "/", Model: "shop"}, Changed: time.Now()}
	d = ds(core.Env{Sources: healthmodels.Sources{azure, shared}, App: dstest.Settings(dstest.AzureShop()), Routes: owners{ids: []string{"/shop"}}})
	if r := query(t, d, `{"queryType":"firedAlerts","owned":true}`); r.Error != nil {
		t.Errorf("shared source without an owned model is read: %v", r.Error)
	}
}
