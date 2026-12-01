package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeAz struct {
	calls   [][]string
	err     error
	expires time.Time
}

func (f *fakeAz) run(_ context.Context, args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	if f.err != nil {
		return nil, f.err
	}
	b, _ := json.Marshal(map[string]any{"accessToken": "tok" + args[2], "expires_on": f.expires.Unix()})
	return b, nil
}

func get(s *server, query, header string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/msi/token?"+query, nil)
	r.Host = "127.0.0.1:9777"
	if header != "" {
		r.Header.Set(headerName, header)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

const okQuery = "api-version=2019-08-01&resource=https%3A%2F%2Fmanagement.azure.com"

func TestTokenResponseShape(t *testing.T) {
	az := &fakeAz{expires: time.Now().Add(time.Hour)}
	w := get(newServer("s3cret", az.run), okQuery+"&client_id=ignored", "s3cret")
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var got map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["access_token"] != "tok--resource=https://management.azure.com" || got["token_type"] != "Bearer" ||
		got["resource"] != "https://management.azure.com" || got["expires_on"] != strconv.FormatInt(az.expires.Unix(), 10) {
		t.Errorf("response %v", got)
	}
}

func TestHeaderRequired(t *testing.T) {
	az := &fakeAz{expires: time.Now().Add(time.Hour)}
	s := newServer("s3cret", az.run)
	for _, h := range []string{"", "wrong", "s3cre"} {
		if w := get(s, okQuery, h); w.Code != http.StatusForbidden {
			t.Errorf("header %q: status %d", h, w.Code)
		}
	}
	if len(az.calls) != 0 {
		t.Errorf("az ran for a refused request")
	}
}

func TestBadRequests(t *testing.T) {
	az := &fakeAz{expires: time.Now().Add(time.Hour)}
	s := newServer("k", az.run)
	for name, q := range map[string]string{
		"version":  "api-version=2017-09-01&resource=https%3A%2F%2Fx.com",
		"noRes":    "api-version=2019-08-01",
		"option":   "api-version=2019-08-01&resource=--foo",
		"notHTTPS": "api-version=2019-08-01&resource=http%3A%2F%2Fx.com",
	} {
		if w := get(s, q, "k"); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/other?"+okQuery, nil)
	r.Host = "127.0.0.1:9777"
	r.Header.Set(headerName, "k")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("path: status %d", w.Code)
	}
}

func TestCachePerResource(t *testing.T) {
	now := time.Now()
	az := &fakeAz{expires: now.Add(time.Hour)}
	s := newServer("k", az.run)
	s.now = func() time.Time { return now }
	get(s, okQuery, "k")
	get(s, okQuery, "k")
	get(s, "api-version=2019-08-01&resource=https%3A%2F%2Fapi.loganalytics.io", "k")
	if len(az.calls) != 2 {
		t.Fatalf("az ran %d times, want 2 (one per resource)", len(az.calls))
	}
	// Within five minutes of expiry the token is asked for again
	now = az.expires.Add(-4 * time.Minute)
	get(s, okQuery, "k")
	if len(az.calls) != 3 {
		t.Errorf("az ran %d times, want 3 after the refresh margin", len(az.calls))
	}
}

func TestDefaultScopeUsesScopeFlag(t *testing.T) {
	az := &fakeAz{expires: time.Now().Add(time.Hour)}
	get(newServer("k", az.run), "api-version=2019-08-01&resource=https%3A%2F%2Fapi.loganalytics.io%2F.default", "k")
	if !strings.HasPrefix(az.calls[0][2], "--scope=") {
		t.Errorf("args %v", az.calls[0])
	}
}

func TestAzFailureIsBadGateway(t *testing.T) {
	az := &fakeAz{err: errors.New("Please run 'az login'")}
	s := newServer("k", az.run)
	var logged []string
	s.logf = func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	w := get(s, okQuery, "k")
	if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "az login") || !strings.Contains(w.Body.String(), "msimock log") {
		t.Errorf("status %d body %s: az's text must stay in the log", w.Code, w.Body)
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "az login") {
		t.Errorf("log %v", logged)
	}
	// A failure isn't cached
	az.err = nil
	az.expires = time.Now().Add(time.Hour)
	if w := get(s, okQuery, "k"); w.Code != 200 {
		t.Errorf("after recovery: status %d", w.Code)
	}
}

func TestLoadSecretKeepsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "s.secret")
	a, err := loadSecret(path)
	if err != nil || len(a) != 64 {
		t.Fatalf("%q %v", a, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := loadSecret(path); b != a {
		t.Error("secret changed on restart")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode after reuse %v", info.Mode())
	}
}

func TestAudienceAllowList(t *testing.T) {
	az := &fakeAz{expires: time.Now().Add(time.Hour)}
	s := newServer("k", az.run)
	for _, r := range []string{"https://management.azure.com", "https://management.azure.com/", "https://management.azure.com/.default", "https://api.loganalytics.io", "https://api.loganalytics.io/.default"} {
		if w := get(s, "api-version=2019-08-01&resource="+url.QueryEscape(r), "k"); w.Code != 200 {
			t.Errorf("%s: status %d", r, w.Code)
		}
	}
	for _, r := range []string{"https://graph.microsoft.com", "https://vault.azure.net", "https://storage.azure.com/", "https://management.azure.com.other.example", "00000003-0000-0000-c000-000000000000"} {
		w := get(s, "api-version=2019-08-01&resource="+url.QueryEscape(r), "k")
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "-allow") {
			t.Errorf("%s: status %d body %s", r, w.Code, w.Body)
		}
	}
	// -allow adds one
	s = newServer("k", az.run, "https://vault.azure.net/")
	if w := get(s, "api-version=2019-08-01&resource="+url.QueryEscape("https://vault.azure.net"), "k"); w.Code != 200 {
		t.Errorf("allowed extra: status %d", w.Code)
	}
}

func TestBrowserAndHostRefused(t *testing.T) {
	az := &fakeAz{expires: time.Now().Add(time.Hour)}
	s := newServer("k", az.run)
	for name, mod := range map[string]func(*http.Request){
		"origin":  func(r *http.Request) { r.Header.Set("Origin", "http://other.example") },
		"badhost": func(r *http.Request) { r.Host = "other.example:9777" },
	} {
		r := httptest.NewRequest(http.MethodGet, "/msi/token?"+okQuery, nil)
		r.Host = "127.0.0.1:9777"
		r.Header.Set(headerName, "k")
		mod(r)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
	for _, h := range []string{"host.docker.internal:9780", "localhost:1", "[::1]:9", "127.0.0.1"} {
		if !hostAllowed(h) {
			t.Errorf("%s refused", h)
		}
	}
	if len(az.calls) != 0 {
		t.Error("az ran for a refused request")
	}
}

func TestParseAz(t *testing.T) {
	_, exp, err := parseAz([]byte(`{"accessToken":"a","expiresOn":"2030-01-02 03:04:05.000000"}`))
	if err != nil || exp.Year() != 2030 {
		t.Errorf("legacy expiresOn: %v %v", exp, err)
	}
	if _, _, err := parseAz([]byte(`{"accessToken":"a"}`)); err == nil {
		t.Error("no expiry accepted")
	}
	if _, _, err := parseAz([]byte(`{"expires_on":1}`)); err == nil {
		t.Error("no token accepted")
	}
}
