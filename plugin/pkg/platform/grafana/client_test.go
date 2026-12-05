package grafana

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
)

// An error answer says why: Grafana's message, or without one (a failed query) the start of the answer.
func TestErrorsSayWhy(t *testing.T) {
	answers := map[string]string{
		"/api/folders/x": `{"message":"missing permission"}`,
		"/api/ds/query":  `{"results":{"A":{"error":"parse error at char 3","status":400}}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(answers[r.URL.Path]))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "sa", srv.Client())
	if err := c.Do(context.Background(), http.MethodGet, "/api/folders/x", nil, nil); err == nil ||
		!strings.HasSuffix(err.Error(), "400 Bad Request missing permission") {
		t.Errorf("err = %v, want Grafana's message", err)
	}
	if _, err := c.QueryFrames(context.Background(), map[string]any{"queryType": "graph"}); err == nil ||
		!strings.Contains(err.Error(), "parse error at char 3") {
		t.Errorf("err = %v, want the query's error from the answer", err)
	}
}

// The app's grafanaUrl setting is the address Grafana is called at; without it Grafana's own (AppURL).
func TestNewUsesTheGrafanaURLSetting(t *testing.T) {
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL:          "https://public.example/",
		backend.AppClientSecret: "token",
	}))
	for json, want := range map[string]string{
		`{"grafanaUrl":" http://localhost:3000/ "}`: "http://localhost:3000",
		`{}`: "https://public.example",
		``:   "https://public.example",
	} {
		c, err := New(ctx, []byte(json))
		if err != nil || c.baseURL != want {
			t.Errorf("New(%q) = %v, %v; want %s", json, c, err, want)
		}
	}
}

// A grafanaUrl that could send the token somewhere else is refused.
func TestNewRefusesAnUnsafeGrafanaURL(t *testing.T) {
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL:          "https://public.example/",
		backend.AppClientSecret: "token",
	}))
	for _, u := range []string{"ftp://h/", "localhost:3000", "http://u:p@h/", "http://h/?x=1", "http://h/#f"} {
		if _, err := New(ctx, []byte(`{"grafanaUrl":"`+u+`"}`)); err == nil {
			t.Errorf("New with grafanaUrl %q: want an error", u)
		}
	}
}
