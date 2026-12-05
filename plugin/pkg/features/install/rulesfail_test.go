package install

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// A rule Grafana refuses (a contact point it doesn't take) doesn't hold up the other rules or the removal of the
// enriched rules there is no team for: the failures come back together, and the rest is done.
func TestARuleThatFailsDoesNotBlockTheOthersOrTheCleanup(t *testing.T) {
	const collection = "/apis/rules.alerting.grafana.app/v0alpha1/namespaces/default/alertrules"
	stored := map[string]map[string]any{ids.EnrichedRuleUID + "-9": {}, "azxmod-health-model-alerts": {}, "azxmod-health-model-enriched-3": {}}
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
		case r.Method == http.MethodGet:
			http.NotFound(w, r)
		case r.Method == http.MethodDelete:
			delete(stored, name)
		default:
			var rule map[string]any
			_ = json.NewDecoder(r.Body).Decode(&rule)
			if strings.Contains(rule["spec"].(map[string]any)["title"].(string), "Broken") {
				http.Error(w, "unknown receiver", http.StatusBadRequest)
				return
			}
			stored[rule["metadata"].(map[string]any)["name"].(string)] = rule
		}
	}))
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "sa", srv.Client())
	teams := []EnrichedTeam{{ID: "1", Name: "Broken team", ContactPoint: "Nope"}, {ID: "2", Name: "Fine team", ContactPoint: "Mail"}}
	done, err := Rules(context.Background(), c, one(30*time.Second), false, teams)
	var failed RuleErrors
	if !errors.As(err, &failed) || len(failed) != 1 || !strings.Contains(err.Error(), "Broken team") {
		t.Fatalf("error = %v; want the one failed rule", err)
	}
	if stored[ids.EnrichedRuleUID+"-2"] == nil || stored[ids.EnrichedRuleUID+"-9"] != nil || stored["azxmod-health-model-alerts"] != nil || stored["azxmod-health-model-enriched-3"] != nil || len(done) < 4 {
		t.Errorf("stored %v, done %v; want the other rule written and the stale ones removed", stored, done)
	}
	// The team's name is in the rule's annotations, not in its alerts' labels
	spec := alertRules(one(time.Minute), false, teams[1:])[2].spec
	if spec["annotations"].(map[string]string)["team"] != "Fine team" {
		t.Errorf("annotations %v", spec["annotations"])
	}
}
