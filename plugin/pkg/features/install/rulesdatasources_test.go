package install

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// one is the provisioned datasource alone, checking every every.
func one(every time.Duration) []Datasource {
	return []Datasource{{UID: ids.DatasourceUID, Name: "AzX Health Models", Every: every, Sources: []Source{{"azure", "Azure"}}}}
}

// rulesServer is Grafana's rules API over stored.
func rulesServer(t *testing.T, stored map[string]map[string]any) *grafana.Client {
	t.Helper()
	const collection = "/apis/rules.alerting.grafana.app/v0alpha1/namespaces/default/alertrules"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, collection+"/")
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/folders"):
			_, _ = w.Write([]byte(`{"title":"` + ids.FolderTitle + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == collection:
			items := []any{}
			for n := range stored {
				items = append(items, map[string]any{"metadata": map[string]any{"name": n}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		case r.Method == http.MethodGet || r.Method == http.MethodDelete:
			if _, ok := stored[name]; !ok {
				http.NotFound(w, r)
				return
			}
			if r.Method == http.MethodGet {
				_ = json.NewEncoder(w).Encode(stored[name])
			} else {
				delete(stored, name)
			}
		default:
			var rule map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rule)
			stored[rule["metadata"].(map[string]any)["name"].(string)] = rule
		}
	}))
	t.Cleanup(srv.Close)
	return grafana.NewClient(srv.URL, "sa", srv.Client())
}

func queryOf(rule map[string]any) map[string]any {
	return rule["spec"].(map[string]any)["expressions"].(map[string]any)["A"].(map[string]any)
}

// Each source of a datasource has an alerts rule of its own (UID and title name the source, the query asks for that
// source), and the datasource one errors rule over every source. A datasource that comes has its own rules, on its own
// UID and check interval, asking for the models it owns; one that goes takes its rules with it.
func TestARuleSetPerDatasource(t *testing.T) {
	stored := map[string]map[string]any{}
	c := rulesServer(t, stored)
	ctx := context.Background()
	two := []Source{{"azure", "Azure"}, {"custom", "Custom"}}
	prov := Datasource{UID: ids.DatasourceUID, Name: "AzX Health Models", Every: 30 * time.Second, Sources: two}
	other := Datasource{UID: "tenant-b", Name: "Tenant B", Every: time.Minute, Sources: two[:1]}

	if _, err := Rules(ctx, c, []Datasource{prov}, false, nil); err != nil || len(stored) != 3 {
		t.Fatalf("one datasource: %v, %v", stored, err)
	}
	custom := ids.AlertsRuleUIDOf(ids.DatasourceUID, "custom")
	if custom == azureAlerts || len(custom) > ids.MaxRuleUIDLength {
		t.Fatalf("rule UIDs %s, %s", azureAlerts, custom)
	}
	for src, uid := range map[string]string{"azure": azureAlerts, "custom": custom} {
		m := queryOf(stored[uid])["model"].(map[string]any)
		if m["source"] != src || m["owned"] != false || m["datasource"].(map[string]any)["uid"] != ids.DatasourceUID {
			t.Errorf("%s's query = %v; want its source, unscoped to models, on the provisioned datasource", src, m)
		}
		spec := stored[uid]["spec"].(map[string]any)
		if spec["execErrState"] != "KeepLast" || spec["labels"].(map[string]any)[ids.RuleLabel] != uid {
			t.Errorf("%s's rule: %v; want KeepLast and its UID as a label", src, spec)
		}
	}
	if got := stored[custom]["spec"].(map[string]any)["title"]; got != "Health model alert: Custom" {
		t.Errorf("title = %v", got)
	}
	// The errors rule reads every source: it is the one that fails when any does
	if m := queryOf(stored[ids.ErrorsRuleUID])["model"].(map[string]any); m["source"] != nil {
		t.Errorf("errors rule's query = %v; want every source", m)
	}

	done, err := Rules(ctx, c, []Datasource{prov, other}, false, []EnrichedTeam{{ID: "1", Name: "A", ContactPoint: "Mail"}})
	if err != nil || len(stored) != 6 {
		t.Fatalf("two datasources: %v, %v, %v", done, stored, err)
	}
	alerts, errs := ids.AlertsRuleUIDOf("tenant-b", "azure"), ids.ErrorsRuleUIDOf("tenant-b")
	if len(alerts) > ids.MaxRuleUIDLength || stored[alerts] == nil || stored[errs] == nil {
		t.Fatalf("rules %v; want a set on %s and %s", stored, alerts, errs)
	}
	for _, uid := range []string{azureAlerts, custom, alerts, ids.ErrorsRuleUID, errs} {
		if queryOf(stored[uid])["model"].(map[string]any)["owned"] != true {
			t.Errorf("%s: query %v; want the models the datasource owns", uid, queryOf(stored[uid]))
		}
	}
	bSpec := stored[alerts]["spec"].(map[string]any)
	if queryOf(stored[alerts])["datasourceUID"] != "tenant-b" || bSpec["title"] != "Health model alert: Tenant B / Azure" ||
		bSpec["trigger"].(map[string]any)["interval"] != "1m0s" {
		t.Errorf("tenant B's alerts rule: %v", bSpec)
	}
	eSpec := stored[errs]["spec"].(map[string]any)
	if eSpec["annotations"].(map[string]any)["datasource"] != "Tenant B" || eSpec["execErrState"] != "Error" {
		t.Errorf("tenant B's errors rule: %v; want it to name the datasource", eSpec)
	}
	// The team's rule is one, on the first datasource: its open cards are the app's, whichever datasource read the model
	if got := queryOf(stored[ids.EnrichedRuleUID+"-1"])["datasourceUID"]; got != ids.DatasourceUID {
		t.Errorf("enriched rule on %v", got)
	}

	// The datasource goes: its rules are removed, the others unscoped again
	if done, err = Rules(ctx, c, []Datasource{prov}, false, nil); err != nil || len(stored) != 3 || stored[alerts] != nil || stored[errs] != nil {
		t.Fatalf("one again: %v, %v, %v", done, stored, err)
	}
	if queryOf(stored[azureAlerts])["model"].(map[string]any)["owned"] != false {
		t.Error("the provisioned datasource's query is still scoped")
	}
	// A source that goes takes its rule with it; a source that comes gets one
	if _, err := Rules(ctx, c, []Datasource{{UID: ids.DatasourceUID, Name: "x", Every: time.Minute, Sources: two[:1]}}, false, nil); err != nil || stored[custom] != nil || len(stored) != 2 {
		t.Fatalf("custom gone: %v, %v", stored, err)
	}
	if _, err := Rules(ctx, c, []Datasource{prov}, false, nil); err != nil || stored[custom] == nil {
		t.Fatalf("custom back: %v, %v", stored, err)
	}
	if _, err := Rules(ctx, c, nil, false, nil); err == nil {
		t.Error("no datasource: rules written or removed")
	}
	if len(stored) != 3 {
		t.Errorf("no datasource removed the rules: %v", stored)
	}
}

// The single alerts rule an older version installed is replaced by the per-source rules: written first, then the old
// one removed, so there is no time without a rule.
func TestTheSingleAlertsRuleIsReplacedPerSource(t *testing.T) {
	stored := map[string]map[string]any{ids.AlertsRuleUID: {}, ids.AlertsRuleUID + "-0123abcd": {}}
	c := rulesServer(t, stored)
	prov := Datasource{UID: ids.DatasourceUID, Name: "n", Every: time.Minute, Sources: []Source{{"azure", "Azure"}, {"custom", "Custom"}}}
	if _, err := Rules(context.Background(), c, []Datasource{prov}, false, nil); err != nil {
		t.Fatal(err)
	}
	if stored[ids.AlertsRuleUID] != nil || stored[ids.AlertsRuleUID+"-0123abcd"] != nil || stored[azureAlerts] == nil || stored[ids.ErrorsRuleUID] == nil || len(stored) != 3 {
		t.Errorf("stored %v; want the per-source rules and the errors rule, the old ones gone", stored)
	}
}

// Without the provisioned datasource, the first one by UID has the custom models and the enriched rules.
func TestRuleUIDsStayWithTheDatasource(t *testing.T) {
	a, b := ids.AlertsRuleUIDOf("x", "azure"), ids.AlertsRuleUIDOf("y", "azure")
	if a == b || a != ids.AlertsRuleUIDOf("x", "azure") || a == ids.AlertsRuleUIDOf("x", "custom") ||
		ids.AlertsRuleUIDOf(ids.DatasourceUID, "azure") != ids.AlertsRuleUID+"-azure" {
		t.Errorf("%s %s", a, b)
	}
	if uid := ids.AlertsRuleUIDOf(ids.DatasourceUID, strings.Repeat("k", 40)); len(uid) > ids.MaxRuleUIDLength {
		t.Errorf("%s (%d)", uid, len(uid))
	}
	long := strings.Repeat("u", 40)
	if uid := ids.ErrorsRuleUIDOf(long); len(uid) > ids.MaxRuleUIDLength || !ids.IsDatasourceRuleUID(uid) {
		t.Errorf("%s (%d)", uid, len(uid))
	}
	for _, other := range []string{"azxmod-healthmodels-enriched-3", "azxmod-healthmodels-alerts-", "azxmod-healthmodels-alerts-a_b"} {
		if ids.IsDatasourceRuleUID(other) {
			t.Errorf("%s is no datasource's rule", other)
		}
	}
	for _, uid := range []string{ids.AlertsRuleUID, azureAlerts, a} {
		if !ids.IsDatasourceRuleUID(uid) {
			t.Errorf("%s is a datasource's rule", uid)
		}
	}
}
