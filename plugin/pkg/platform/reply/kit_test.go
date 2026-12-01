package reply

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFailAnswersTheMessage(t *testing.T) {
	w := httptest.NewRecorder()
	Fail(w, http.StatusForbidden, "not yours")
	if w.Code != http.StatusForbidden || strings.TrimSpace(w.Body.String()) != `{"message":"not yours"}` {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

func TestDecode(t *testing.T) {
	var in struct{ A int }
	w := httptest.NewRecorder()
	if !Decode(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"A":3}`)), 100, &in) || in.A != 3 {
		t.Errorf("valid body: %+v", in)
	}
	w = httptest.NewRecorder()
	if Decode(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"A":`)), 100, &in) ||
		w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Invalid JSON") {
		t.Errorf("bad body: %d %s", w.Code, w.Body.String())
	}
}

func TestFromFrontend(t *testing.T) {
	h := http.Header{}
	if FromFrontend(h) {
		t.Error("no header")
	}
	h.Set(OrgHeader, "1")
	if !FromFrontend(h) {
		t.Error("header")
	}
}
