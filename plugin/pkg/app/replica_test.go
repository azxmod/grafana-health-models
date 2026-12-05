package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
	"github.com/azxmod/grafana-health-models/pkg/features/notifyinbox"
)

// replicaApp is an app whose state is held, and renewed, by another process: a Grafana replica.
func replicaApp(t *testing.T) (*App, *db.DB) {
	t.Helper()
	d := statetest.At(filepath.Join(t.TempDir(), "state"))
	renew := func() {
		exp := time.Now().Add(30 * time.Second).UnixMicro()
		res, err := d.SQL().Exec("UPDATE hm_lease SET holder = ?, expires_at = ? WHERE name = 'state'", "elsewhere", exp)
		if err != nil {
			t.Error(err)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := d.SQL().Exec("INSERT INTO hm_lease (name, holder, expires_at) VALUES ('state', ?, ?)", "elsewhere", exp); err != nil {
				t.Error(err)
			}
		}
	}
	renew()
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
				renew()
			}
		}
	}()
	st := state.Open(state.Use(d))
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = st.Run(ctx) }()
	t.Cleanup(func() { close(stop); cancel(); st.Release() })
	waitFor(t, "the replica sees the holder renew", st.OtherHolds)
	return &App{state: st}, d
}

// A writing request on a replica is refused at once, with a code the pages recognize and a hint to wait a second.
func TestWritesOnAReplicaAnswerNotHolder(t *testing.T) {
	a, _ := replicaApp(t)
	called := false
	h := a.writes(func(http.ResponseWriter, *http.Request) { called = true })
	w := httptest.NewRecorder()
	start := time.Now()
	h(w, httptest.NewRequest(http.MethodPut, "/model", nil))
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if called || w.Code != http.StatusServiceUnavailable || body["code"] != NotHolderCode || w.Header().Get("Retry-After") != "1" || body["message"] == "" {
		t.Errorf("answer = %d %q, Retry-After %q, handler called %v", w.Code, w.Body.String(), w.Header().Get("Retry-After"), called)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("the refusal took %v: it must not wait for the state", took)
	}
}

// A notification on a replica is stored for the holder and answered 204 at once; the notifier is not asked.
func TestNotifyOnAReplicaIsStoredForTheHolder(t *testing.T) {
	a, d := replicaApp(t)
	inbox := &notifyinbox.Inbox{H: func() (*db.DB, error) { return d, nil }, ExternalURL: func(context.Context) string { return "https://grafana.example" }}
	called := false
	h := a.notifyOrStore(inbox, func(http.ResponseWriter, *http.Request) { called = true })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(`{"status":"firing"}`)))
	rows, err := d.Inbox(context.Background(), 10)
	if err != nil || called || w.Code != http.StatusNoContent || len(rows) != 1 || rows[0].Body != `{"status":"firing"}` || rows[0].ExternalURL != "https://grafana.example" {
		t.Errorf("answer %d, rows %+v, %v, handler called %v", w.Code, rows, err, called)
	}
}
