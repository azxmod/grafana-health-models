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
	return []Datasource{{UID: ids.DatasourceUID, Name: "AzX Health Models", Every: every}}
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

// With one datasource the rules are what they always were: the same UIDs and titles, the query unscoped. Each datasource
// that comes has a rule set of its own, on its own UID and its own check interval, asking for the models it owns; one that
// goes takes its rules with it, and the provisioned datasource's go back to the unscoped query.
func TestARuleSetPerDatasource(t *testing.T) {
	stored := map[string]map[string]any{}
	c := rulesServer(t, stored)
	ctx := context.Background()
	prov := Datasource{UID: ids.DatasourceUID, Name: "AzX Health Models", Every: 30 * time.Second}
	other := Datasource{UID: "tenant-b", Name: "Tenant B", Every: time.Minute}

	if _, err := Rules(ctx, c, []Datasource{prov}, false, nil); err != nil || len(stored) != 2 {
		t.Fatalf("one datasource: %v, %v", stored, err)
	}
	if q := queryOf(stored[ids.AlertsRuleUID])["model"].(map[string]any); q["owned"] != false || q["datasource"].(map[string]any)["uid"] != ids.DatasourceUID {
		t.Errorf("single datasource's query = %v; want unscoped on the provisioned datasource", q)
	}
	if got := stored[ids.AlertsRuleUID]["spec"].(map[string]any)["title"]; got != "Health model alert" {
		t.Errorf("title = %v", got)
	}

	done, err := Rules(ctx, c, []Datasource{prov, other}, false, []EnrichedTeam{{ID: "1", Name: "A", ContactPoint: "Mail"}})
	if err != nil || len(stored) != 5 {
		t.Fatalf("two datasources: %v, %v, %v", done, stored, err)
	}
	alerts, errs := ids.AlertsRuleUIDOf("tenant-b"), ids.ErrorsRuleUIDOf("tenant-b")
	if len(alerts) > ids.MaxRuleUIDLength || alerts == ids.AlertsRuleUID || stored[alerts] == nil || stored[errs] == nil {
		t.Fatalf("rules %v; want a set on %s and %s", stored, alerts, errs)
	}
	for _, uid := range []string{ids.AlertsRuleUID, alerts, ids.ErrorsRuleUID, errs} {
		if queryOf(stored[uid])["model"].(map[string]any)["owned"] != true {
			t.Errorf("%s: query %v; want the models the datasource owns", uid, queryOf(stored[uid]))
		}
	}
	bSpec := stored[alerts]["spec"].(map[string]any)
	if queryOf(stored[alerts])["datasourceUID"] != "tenant-b" || bSpec["title"] != "Health model alert: Tenant B" ||
		bSpec["trigger"].(map[string]any)["interval"] != "1m0s" {
		t.Errorf("tenant B's alerts rule: %v", bSpec)
	}
	eSpec := stored[errs]["spec"].(map[string]any)
	if eSpec["annotations"].(map[string]any)["datasource"] != "Tenant B" || eSpec["execErrState"] != "Error" {
		t.Errorf("tenant B's errors rule: %v; want it to name the datasource", eSpec)
	}
	// The provisioned datasource's alerts keep their name; its errors rule names it
	if stored[ids.AlertsRuleUID]["spec"].(map[string]any)["title"] != "Health model alert" ||
		stored[ids.ErrorsRuleUID]["spec"].(map[string]any)["annotations"].(map[string]any)["datasource"] != "AzX Health Models" {
		t.Errorf("provisioned rules: %v", stored[ids.AlertsRuleUID])
	}
	// The team's rule is one, on the first datasource: its open cards are the app's, whichever datasource read the model
	if got := queryOf(stored[ids.EnrichedRuleUID+"-1"])["datasourceUID"]; got != ids.DatasourceUID {
		t.Errorf("enriched rule on %v", got)
	}

	// The datasource goes: its rules are removed, the others unscoped again
	if done, err = Rules(ctx, c, []Datasource{prov}, false, nil); err != nil || len(stored) != 2 || stored[alerts] != nil || stored[errs] != nil {
		t.Fatalf("one again: %v, %v, %v", done, stored, err)
	}
	if queryOf(stored[ids.AlertsRuleUID])["model"].(map[string]any)["owned"] != false {
		t.Error("the provisioned datasource's query is still scoped")
	}
	if _, err := Rules(ctx, c, nil, false, nil); err == nil {
		t.Error("no datasource: rules written or removed")
	}
	if len(stored) != 2 {
		t.Errorf("no datasource removed the rules: %v", stored)
	}
}

// Without the provisioned datasource, the first one by UID has the custom models and the enriched rules.
func TestRuleUIDsStayWithTheDatasource(t *testing.T) {
	a, b := ids.AlertsRuleUIDOf("x"), ids.AlertsRuleUIDOf("y")
	if a == b || a != ids.AlertsRuleUIDOf("x") || ids.AlertsRuleUIDOf(ids.DatasourceUID) != ids.AlertsRuleUID {
		t.Errorf("%s %s", a, b)
	}
	long := strings.Repeat("u", 40)
	if uid := ids.ErrorsRuleUIDOf(long); len(uid) > ids.MaxRuleUIDLength || !ids.IsDatasourceRuleUID(uid) {
		t.Errorf("%s (%d)", uid, len(uid))
	}
	for _, other := range []string{"azxmod-healthmodels-enriched-3", "azxmod-healthmodels-alerts-zzzzzzzz", "azxmod-healthmodels-alerts-abc"} {
		if ids.IsDatasourceRuleUID(other) {
			t.Errorf("%s is no datasource's rule", other)
		}
	}
}
