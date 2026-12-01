package install

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// The main rule keeps its alerts on errors and on no data (a source still starting) and resolves them on the first
// evaluation that works and no longer lists them; the errors rule errors on errors only and stays quiet on no data.
// A stored rule that has the number back counts as matching, so a sync doesn't rewrite it.
func TestRulesHandleNoDataErrorsAndResolve(t *testing.T) {
	rules := map[string]map[string]any{}
	for _, r := range alertRules(one(30*time.Second), false, []EnrichedTeam{{ID: "1", Name: "A", ContactPoint: "Mail"}}) {
		rules[r.name] = r.spec
	}
	main, errs := rules[alertRuleUID], rules[ids.ErrorsRuleUID]
	if main["noDataState"] != "KeepLast" || main["execErrState"] != "KeepLast" || main["missingSeriesEvalsToResolve"] != 1 {
		t.Errorf("main rule: no data %v, errors %v, missing series %v; want KeepLast, KeepLast, 1",
			main["noDataState"], main["execErrState"], main["missingSeriesEvalsToResolve"])
	}
	if errs["noDataState"] != "Ok" || errs["execErrState"] != "Error" {
		t.Errorf("errors rule: no data %v, errors %v; want Ok, Error", errs["noDataState"], errs["execErrState"])
	}
	stored := map[string]any{}
	b, _ := json.Marshal(main)
	_ = json.Unmarshal(b, &stored)
	if !specMatches(main, stored) {
		t.Error("a stored rule with missingSeriesEvalsToResolve doesn't match the app's")
	}
	stored["missingSeriesEvalsToResolve"] = float64(2)
	if specMatches(main, stored) {
		t.Error("a rule with another missingSeriesEvalsToResolve matches")
	}
}

// The errors rule keeps firing after its last failed read, so reads that work now and then are one outage: five
// minutes, and at least three checks for a slow check interval.
func TestErrorsRuleKeepsFiring(t *testing.T) {
	for every, want := range map[time.Duration]string{10 * time.Second: "5m0s", time.Minute: "5m0s", 5 * time.Minute: "15m0s"} {
		var errs map[string]any
		for _, r := range alertRules(one(every), false, nil) {
			if r.name == ids.ErrorsRuleUID {
				errs = r.spec
			}
		}
		if errs["keepFiringFor"] != want {
			t.Errorf("every %v: keepFiringFor %v; want %s", every, errs["keepFiringFor"], want)
		}
	}
}
