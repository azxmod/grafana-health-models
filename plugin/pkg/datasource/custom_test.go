package datasource

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	azurehm "github.com/azxmod/grafana-health-models/pkg/engine/sources/azure"
)

// checkedSource is a dstest.Source with a model file it couldn't load.
type checkedSource struct{ dstest.Source }

var _ healthmodels.DefinitionChecker = checkedSource{}

func (c checkedSource) InvalidDefinitions(context.Context) []healthmodels.InvalidDefinition {
	return []healthmodels.InvalidDefinition{{Name: "broken.yaml",
		Errors: []string{"broken.yaml:3: name: required", "broken.yaml:5: entities: should be a list, is a value"}}}
}

func TestModelStatusListsInvalidDefinitions(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}, checkedSource{dstest.Source{Prefix: "custom/", Model: "demo"}}}})
	r := query(t, d, `{"queryType":"modelStatus"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	if f.Rows() != 3 || dstest.Col(f, "Model").At(2) != "broken.yaml" || dstest.Col(f, "id").At(2) != "" ||
		dstest.Col(f, "Error").At(2) != "broken.yaml:3: name: required\nbroken.yaml:5: entities: should be a list, is a value" {
		t.Errorf("modelStatus rows = %d, last %v / %v; want the invalid file with its errors", f.Rows(),
			dstest.Col(f, "Model").At(f.Rows()-1), dstest.Col(f, "State").At(f.Rows()-1))
	}
}

// A datasource whose Azure settings don't work: Azure's reads and features answer with that error (the alert rule
// fails rather than going quiet), custom models still work.
func TestUnavailableAzureSaysWhy(t *testing.T) {
	cfg := errors.New("no Azure credentials configured")
	d := ds(core.Env{Sources: healthmodels.Sources{azurehm.Unavailable(cfg), checkedSource{dstest.Source{Prefix: "custom/", Model: "demo"}}}})
	for _, q := range []string{
		`{"queryType":"firedAlerts"}`,
		`{"queryType":"alerts","modelId":"/subscriptions/x/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"}`,
		`{"queryType":"graph","modelId":"/subscriptions/x/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"}`,
	} {
		if r := query(t, d, q); r.Error == nil || r.Error.Error() != cfg.Error() {
			t.Errorf("%s: %v; want the configuration error", q, r.Error)
		}
	}
	if _, err := d.Opt().AlertByID(context.Background(), "/subscriptions/x/providers/Microsoft.AlertsManagement/alerts/a"); err != cfg {
		t.Errorf("AlertByID = %v; want the configuration error", err)
	}
	if r := query(t, d, `{"queryType":"graph","modelId":"custom/demo"}`); r.Error != nil {
		t.Errorf("a custom model: %v", r.Error)
	}
}

// namedSource is a checkedSource with a name, or one that can't list its models.
type namedSource struct {
	checkedSource
	err error
}

func (n namedSource) SourceName() string { return "Custom health models" }
func (n namedSource) Models(ctx context.Context) ([]healthmodels.Model, error) {
	if n.err != nil {
		return nil, n.err
	}
	return n.checkedSource.Models(ctx)
}

func TestCheckHealthReportsEverySource(t *testing.T) {
	custom := namedSource{checkedSource: checkedSource{dstest.Source{Prefix: "custom/", Model: "demo"}}}
	missing := namedSource{checkedSource: custom.checkedSource, err: errors.New("custom health models directory: no such file")}
	azure := brokenSource{Source: dstest.Source{Prefix: "/", Model: "shop"}, n: 2}
	const loaded = "Custom health models: 1 loaded, 1 invalid (the plugin's Configuration page lists their errors)."
	for name, tc := range map[string]struct {
		srcs   healthmodels.Sources
		status backend.HealthStatus
		msg    string
	}{
		"Azure and custom": {healthmodels.Sources{azure, custom}, backend.HealthStatusOk,
			"Connected to Azure Resource Manager (); 2 subscription(s) visible. " + loaded},
		"Azure fails": {healthmodels.Sources{azurehm.Unavailable(errors.New("no Azure credentials configured")), custom},
			backend.HealthStatusError, "no Azure credentials configured " + loaded},
		"custom only": {healthmodels.Sources{custom}, backend.HealthStatusOk, loaded},
		"custom directory missing": {healthmodels.Sources{azure, missing}, backend.HealthStatusOk,
			"Connected to Azure Resource Manager (); 2 subscription(s) visible. Custom health models: custom health models directory: no such file."},
		"nothing works": {healthmodels.Sources{missing}, backend.HealthStatusError,
			"Custom health models: custom health models directory: no such file."},
	} {
		r, _ := (ds(core.Env{Sources: tc.srcs})).CheckHealth(context.Background(), nil)
		if r.Status != tc.status || r.Message != tc.msg {
			t.Errorf("%s: %v %q; want %v %q", name, r.Status, r.Message, tc.status, tc.msg)
		}
	}
}

// A source without alerts (custom models) gets an empty alerts table and no "alerts could not be read" notices.
func TestNoAlertsIsNotAnError(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "custom/", Model: "demo"}}})
	for _, qt := range []string{"alerts", "graph", "commitments"} {
		r := query(t, d, `{"queryType":"`+qt+`","modelId":"custom/demo","entity":"demo"}`)
		if r.Error != nil {
			t.Errorf("%s: %v", qt, r.Error)
			continue
		}
		for _, f := range r.Frames {
			if f.Meta != nil && len(f.Meta.Notices) > 0 {
				t.Errorf("%s: notices %v for a source without alerts", qt, f.Meta.Notices)
			}
		}
	}
}

// Save & test fails and says why when a setting of the datasource (the Grafana address, the custom history) is refused.
func TestCheckHealthReportsRefusedSettings(t *testing.T) {
	custom := namedSource{checkedSource: checkedSource{dstest.Source{Prefix: "custom/", Model: "demo"}}}
	d := ds(core.Env{Sources: healthmodels.Sources{custom}})
	d.settingErrs = []error{errors.New("Grafana's internal address must start with http:// or https://")}
	r, _ := d.CheckHealth(context.Background(), nil)
	if r.Status != backend.HealthStatusError || !strings.Contains(r.Message, "must start with http://") {
		t.Errorf("%v %q; want an error that names the setting's problem", r.Status, r.Message)
	}
}
