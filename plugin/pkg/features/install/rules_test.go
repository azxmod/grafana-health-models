package install

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// azureAlerts is the alerts rule of the test datasource's one source.
var azureAlerts = ids.AlertsRuleUIDOf(ids.DatasourceUID, "azure")

func TestInstallRules(t *testing.T) {
	stored := map[string]map[string]any{}
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		const collection = "/apis/rules.alerting.grafana.app/v0alpha1/namespaces/default/alertrules"
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/folders"):
			_, _ = w.Write([]byte(`{"title":"` + ids.FolderTitle + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == collection:
			items := []any{}
			for name := range stored {
				items = append(items, map[string]any{"metadata": map[string]any{"name": name}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, collection+"/"):
			rule, ok := stored[strings.TrimPrefix(r.URL.Path, collection+"/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(rule)
		case r.Method == http.MethodDelete:
			name := strings.TrimPrefix(r.URL.Path, collection+"/")
			if _, ok := stored[name]; !ok {
				http.NotFound(w, r)
				return
			}
			delete(stored, name)
		case r.Method == http.MethodPost || r.Method == http.MethodPut:
			// Stored like Grafana does: only its own annotations, added defaults, durations rewritten
			var rule map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rule)
			metadata := rule["metadata"].(map[string]any)
			kept := map[string]any{}
			for k, v := range metadata["annotations"].(map[string]any) {
				if strings.HasPrefix(k, "grafana.") {
					kept[k] = v
				}
			}
			metadata["annotations"] = kept
			spec := rule["spec"].(map[string]any)
			if spec["paused"] == false {
				delete(spec, "paused") // Grafana leaves out false
			}
			if ns, ok := spec["notificationSettings"].(map[string]any); ok {
				ns["repeatInterval"] = "1d"
			}
			a := spec["expressions"].(map[string]any)["A"].(map[string]any)
			a["relativeTimeRange"].(map[string]any)["from"] = "10m0s"
			a["model"].(map[string]any)["intervalMs"] = 1000
			stored[metadata["name"].(string)] = rule
		}
	}))
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa", srv.Client())
	ctx := context.Background()

	for _, step := range []struct {
		every  time.Duration
		paused bool
		want   string
	}{
		{30 * time.Second, false, "azxmod-healthmodels-alerts-azure created"},
		{30 * time.Second, false, "azxmod-healthmodels-alerts-azure unchanged"},
		// The Notifications setting off pauses the rules, on again unpauses them
		{30 * time.Second, true, "azxmod-healthmodels-alerts-azure updated"},
		{30 * time.Second, true, "azxmod-healthmodels-alerts-azure unchanged"},
		{30 * time.Second, false, "azxmod-healthmodels-alerts-azure updated"},
		{time.Minute, false, "azxmod-healthmodels-alerts-azure updated"},
	} {
		done, err := Rules(ctx, c, one(step.every), step.paused, nil)
		if err != nil || len(done) != 2 || done[0] != step.want {
			t.Fatalf("installRules(%s, paused %v) = %v, %v; want %s first", step.every, step.paused, done, err, step.want)
		}
		if paused := stored[ids.ErrorsRuleUID]["spec"].(map[string]any)["paused"] == true; paused != step.paused {
			t.Errorf("errors rule paused = %v, want %v", paused, step.paused)
		}
	}
	rule := stored[azureAlerts]
	spec := rule["spec"].(map[string]any)
	annotations := rule["metadata"].(map[string]any)["annotations"].(map[string]any)
	if spec["trigger"].(map[string]any)["interval"] != "1m0s" || annotations["grafana.com/provenance"] != "api" ||
		annotations["grafana.app/folder"] != ids.FolderUID {
		t.Errorf("rule: %+v; want the 1m interval, locked, in the app's folder", rule)
	}
	if g := fmt.Sprint(spec["notificationSettings"].(map[string]any)["groupBy"]); g != "[alertname model_id entity]" {
		t.Errorf("groupBy = %s; want one group per model (by ID: names aren't unique across sources) and entity", g)
	}
	if spec["notificationSettings"].(map[string]any)["receiver"] != "AzX Health Models cards" {
		t.Errorf("rule: %+v; want the card's contact point", spec)
	}
}

// Each team with a contact point has a rule of its own (routed to the contact point, querying its open cards, errors
// keeping the last state); a team that loses its contact point or is deleted loses it.
func TestEnrichedRulesFollowTheTeams(t *testing.T) {
	stored := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const collection = "/apis/rules.alerting.grafana.app/v0alpha1/namespaces/default/alertrules"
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
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa", srv.Client())
	ctx := context.Background()

	app := EnrichedTeam{ID: "1", Name: "Application team", ContactPoint: "Mail"}
	plat := EnrichedTeam{ID: "2", Name: "Platform team", ContactPoint: "Hook"}
	done, err := Rules(ctx, c, one(30*time.Second), false, []EnrichedTeam{app, plat})
	if err != nil || len(done) != 4 {
		t.Fatalf("two teams: %v, %v; want both created", done, err)
	}
	spec := stored[ids.EnrichedRuleUID+"-1"]["spec"].(map[string]any)
	route, _ := spec["notificationSettings"].(map[string]any)
	query := spec["expressions"].(map[string]any)["A"].(map[string]any)["model"].(map[string]any)
	if spec["title"] != "AzX Health Models enriched: Application team" || route["receiver"] != "Mail" ||
		fmt.Sprint(route["groupBy"]) != "[alertname model commitment]" || route["groupInterval"] != "30s" ||
		spec["for"] != "0s" || spec["noDataState"] != "Ok" || spec["execErrState"] != "KeepLast" ||
		spec["labels"].(map[string]any)["azxmod_enriched"] != "true" || spec["annotations"].(map[string]any)["image_url"] != `{{ index $labels "image_url" }}` ||
		spec["annotations"].(map[string]any)["description"] != `{{ index $labels "next_step" }}` ||
		query["queryType"] != "openCards" || query["team"] != "1" {
		t.Errorf("enriched rule: %+v; want openCards of the team, routed to its contact point, errors keep the last state, labeled", spec)
	}
	if stored[ids.EnrichedRuleUID+"-2"]["spec"].(map[string]any)["expressions"].(map[string]any)["A"].(map[string]any)["model"].(map[string]any)["team"] != "2" {
		t.Errorf("the other team's rule: %+v", stored[ids.EnrichedRuleUID+"-2"])
	}
	if main := stored[azureAlerts]["spec"].(map[string]any)["notificationSettings"].(map[string]any); main["receiver"] != "AzX Health Models cards" {
		t.Errorf("main rule's route: %v; want it unchanged", main)
	}
	// Another contact point and a renamed team: updated
	app.Name, app.ContactPoint = "App team", "Pager"
	if done, err = Rules(ctx, c, one(30*time.Second), false, []EnrichedTeam{app, plat}); err != nil || done[2] != ids.EnrichedRuleUID+"-1 updated" ||
		done[3] != ids.EnrichedRuleUID+"-2 unchanged" ||
		stored[ids.EnrichedRuleUID+"-1"]["spec"].(map[string]any)["notificationSettings"].(map[string]any)["receiver"] != "Pager" {
		t.Errorf("another contact point: %v, %v", done, err)
	}
	// One team without a contact point (or deleted): its rule is removed, the other stays
	done, err = Rules(ctx, c, one(30*time.Second), false, []EnrichedTeam{plat})
	if err != nil || done[len(done)-1] != ids.EnrichedRuleUID+"-1 removed" || stored[ids.EnrichedRuleUID+"-1"] != nil || stored[ids.EnrichedRuleUID+"-2"] == nil {
		t.Errorf("one left: %v, %v; want team 1's rule removed", done, err)
	}
	// None: all removed; again: nothing to remove
	if done, err = Rules(ctx, c, one(30*time.Second), false, nil); err != nil || stored[ids.EnrichedRuleUID+"-2"] != nil {
		t.Errorf("none: %v, %v", done, err)
	}
	if done, err = Rules(ctx, c, one(30*time.Second), false, nil); err != nil || len(done) != 2 {
		t.Errorf("none twice: %v, %v", done, err)
	}
	// A team ID that makes the UID too long has no rule
	if got := alertRules(one(time.Minute), false, []EnrichedTeam{{ID: strings.Repeat("9", 20), Name: "x", ContactPoint: "Mail"}}); len(got) != 2 {
		t.Errorf("a UID over %d characters: %d rules, want the two main ones", ids.MaxRuleUIDLength, len(got))
	}
}
