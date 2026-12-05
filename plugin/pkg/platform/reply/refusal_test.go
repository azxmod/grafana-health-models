package reply

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRefusalSend(t *testing.T) {
	w := httptest.NewRecorder()
	Refuse(http.StatusForbidden, "no").Send(w)
	if w.Code != http.StatusForbidden || strings.TrimSpace(w.Body.String()) != `{"message":"no"}` {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	(&Refusal{Status: http.StatusConflict, Msg: "stale", Body: map[string]any{"message": "stale", "conflict": 1}}).Send(w)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"conflict":1`) {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}
