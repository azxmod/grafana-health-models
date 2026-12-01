package maintenance

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

func TestEndable(t *testing.T) {
	for status, want := range map[string]int{"active": 0, "upcoming": http.StatusConflict, "past": http.StatusConflict} {
		bad := endable(status)
		if (bad == nil) != (want == 0) || (bad != nil && bad.Status != want) {
			t.Errorf("%s: %+v", status, bad)
		}
	}
}

func TestStaleEdit(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		cur  windowView
		text string
	}{
		"stale":      {records.ErrStaleWindow, windowView{}, "was changed since you opened it. The form"},
		"stale, who": {records.ErrStaleWindow, windowView{LastChange: &windowChange{By: "ann"}}, "changed by ann"},
		"ended":      {records.ErrWindowEnded, windowView{}, "has ended since you opened it."},
	} {
		bad := staleEdit(c.err, c.cur)
		if bad.Status != http.StatusConflict || !strings.Contains(bad.Msg, c.text) {
			t.Errorf("%s: %+v", name, bad)
		}
		w := httptest.NewRecorder()
		bad.Send(w)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"conflict"`) || !strings.Contains(w.Body.String(), `"current"`) {
			t.Errorf("%s: body %s", name, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	reply.Refuse(http.StatusForbidden, "no").Send(w)
	if w.Code != http.StatusForbidden || strings.TrimSpace(w.Body.String()) != `{"message":"no"}` {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}
