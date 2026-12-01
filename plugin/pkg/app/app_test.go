package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// testStateEnv names the folder of the SQLite database the test's instances use, set with t.Setenv; without it they
// get a SQLite database of their own (newInstanceWith sets it).
const testStateEnv = "AZXMOD_TEST_STATE_DIR"

func newInstance(t *testing.T) *App { return newInstanceWith(t, nil) }

// newInstanceWith is an instance with the secrets in secureJsonData.
func newInstanceWith(t *testing.T, secure map[string]string) *App {
	t.Helper()
	var jsonData []byte
	dir := os.Getenv(testStateEnv)
	if dir == "" {
		dir = filepath.Join(t.TempDir(), "state")
		t.Setenv(testStateEnv, dir)
	}
	jsonData, _ = json.Marshal(map[string]any{"database": map[string]string{"sqlitePath": filepath.Join(dir, db.SQLiteFile)}})
	inst, err := NewApp(context.Background(), backend.AppInstanceSettings{JSONData: jsonData, DecryptedSecureJSONData: secure})
	if err != nil {
		t.Fatal(err)
	}
	return inst.(*App)
}

func waitHolding(t *testing.T, a *App) {
	t.Helper()
	select {
	case <-a.state.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("the instance never took the state")
	}
}

func asAdmin(r *http.Request) *http.Request {
	return r.WithContext(backend.WithUser(r.Context(), &backend.User{Login: "admin", Role: "Admin"}))
}

// A settings save makes a new instance next to the old one: the old one hands the state over at once, after the
// work it has in progress, so the two never post at once and the new one doesn't wait for Dispose.
func TestASettingsSaveHandsOverAfterTheWorkInProgress(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	old := newInstance(t)
	waitHolding(t, old)
	inProgress := make(chan struct{})
	released := make(chan time.Time, 1)
	go old.writes(func(http.ResponseWriter, *http.Request) {
		close(inProgress)
		time.Sleep(300 * time.Millisecond) // a card being posted
		released <- time.Now()
	})(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/notify", nil))
	<-inProgress
	start := time.Now()
	next := newInstance(t)
	ran := make(chan time.Time, 1)
	next.writes(func(http.ResponseWriter, *http.Request) { ran <- time.Now() })(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/notify", nil))
	at := <-ran
	if done := <-released; at.Before(done) {
		t.Error("the new instance worked while the old one's post was in progress")
	}
	if took := at.Sub(start); took > 2*time.Second {
		t.Errorf("the new instance waited %v; want the hand-over at once, not after Dispose", took)
	}
	old.Dispose()
	next.Dispose()
}

// disposeAndWait disposes the instance and waits until its lease is out of the database, so the temporary folder
// can go.
func disposeAndWait(t *testing.T, a *App) {
	t.Helper()
	a.Dispose()
	sql := statetest.At(os.Getenv(testStateEnv)).SQL()
	waitFor(t, "the lease is released", func() bool {
		var n int
		return sql.QueryRow("SELECT COUNT(*) FROM hm_lease").Scan(&n) == nil && n == 0
	})
}
