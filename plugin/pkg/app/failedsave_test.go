package app

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// A save the database refuses answers 500 and changes nothing in memory; the same save works once it accepts it.
func TestASaveThatCannotBeWrittenAnswersAnErrorAndChangesNothing(t *testing.T) {
	m := newModelApi(t)
	sql := statetest.At(os.Getenv(testStateEnv)).SQL()
	if _, err := sql.Exec("ALTER TABLE hm_teams RENAME TO hm_teams_away"); err != nil {
		t.Fatal(err)
	}
	restore := func() { _, _ = sql.Exec("ALTER TABLE hm_teams_away RENAME TO hm_teams") }
	t.Cleanup(restore)

	w := putTeam(m.a, "1", `{"defaultModels":["custom/shop"]}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("PUT = %d %s; want 500", w.Code, w.Body)
	}
	if got := m.a.ops.Get().Teams["1"].DefaultModels; len(got) != 0 {
		t.Errorf("default model = %q after a failed save", got)
	}
	restore()
	if w := putTeam(m.a, "1", `{"defaultModels":["custom/shop"]}`); w.Code != http.StatusOK {
		t.Fatalf("PUT after = %d %s", w.Code, w.Body)
	}
	if got := m.a.ops.Get().Teams["1"].DefaultModels; strings.Join(got, ",") != "custom/shop" {
		t.Errorf("default model = %q", got)
	}
}
