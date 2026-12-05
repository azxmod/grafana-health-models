package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJSONOnlyRefusesWhatAFormCouldSend(t *testing.T) {
	h := jsonOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, c := range []struct {
		method, path, ctype string
		want                int
	}{
		{"POST", "/model/owner", "application/json", 204},
		{"POST", "/model/owner", "application/json; charset=utf-8", 204},
		{"POST", "/resource-types/azure/upload", "application/yaml", 204},
		{"POST", "/model/owner", "application/x-www-form-urlencoded", 415},
		{"POST", "/model/owner", "text/plain", 415},
		{"POST", "/model/owner", "multipart/form-data; boundary=x", 415},
		{"POST", "/maintenance/abc/end", "", 415},
		{"POST", "/notify", "text/plain", 415},
		// The form resources check the frontend's header themselves
		{"POST", "/mute", "application/x-www-form-urlencoded", 204},
		{"POST", "/resolve", "application/x-www-form-urlencoded", 204},
		{"POST", "/handle", "application/x-www-form-urlencoded", 204},
		{"GET", "/model", "", 204},
		{"PUT", "/model", "", 204},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader("x"))
		if c.ctype != "" {
			r.Header.Set("Content-Type", c.ctype)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s %s (%q) = %d, want %d", c.method, c.path, c.ctype, w.Code, c.want)
		}
	}
}
