package reply

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

func TestSaveFailedAnswersEachRefusalWithItsStatus(t *testing.T) {
	for name, c := range map[string]struct {
		err    error
		status int
		text   string
	}{
		"invalid":    {Invalid("pick one"), http.StatusBadRequest, "pick one"},
		"forbidden":  {Forbidden("not yours"), http.StatusForbidden, "not yours"},
		"read-only":  {state.ErrReadOnly, http.StatusServiceUnavailable, "lost"},
		"conflict":   {state.ErrConflict, http.StatusConflict, "same moment"},
		"not holder": {state.ErrNotHolder, http.StatusServiceUnavailable, "another instance"},
		"other":      {errors.New("disk"), http.StatusInternalServerError, "Saving failed: disk"},
	} {
		w := httptest.NewRecorder()
		SaveFailed(w, c.err, func() string { return "lost" })
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.text) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
}

func TestAgo(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	for d, want := range map[time.Duration]string{10 * time.Second: "just now", time.Minute: "1 minute ago", 5 * time.Minute: "5 minutes ago"} {
		if got := Ago(now.Add(-d), now); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

func TestOrRead(t *testing.T) {
	if OrRead(nil, "m") != "m" || !strings.Contains(OrRead(errors.New("x"), "m"), "x") {
		t.Error("OrRead")
	}
}
