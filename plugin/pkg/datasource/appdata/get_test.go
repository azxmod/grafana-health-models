package appdata

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGetJSONAnswersAndErrors(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/plugins/"+AppID+"/resources/x" || r.URL.Query().Get("a") != "b" || r.Header.Get("Authorization") != "Bearer token" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		if status != http.StatusOK {
			http.Error(w, "boom", status)
			return
		}
		_, _ = w.Write([]byte(`{"n":3}`))
	}))
	defer srv.Close()
	g := getJSON{HTTP: srv.Client(), Path: Resource("x"), Query: url.Values{"a": {"b"}}, Limit: 1 << 10, Prefix: "reading x: "}
	var out struct{ N int }
	if err := g.get(promCtx(srv.URL), &out); err != nil || out.N != 3 {
		t.Fatalf("got %+v, %v", out, err)
	}

	status = http.StatusBadGateway
	err := g.get(promCtx(srv.URL), &out)
	var st statusError
	if err == nil || !strings.HasPrefix(err.Error(), "reading x: the plugin answered 502 Bad Gateway: boom") || !errors.As(err, &st) || st.code != 502 {
		t.Fatalf("a status is a statusError under the prefix: %v", err)
	}

	g.Who = "Grafana"
	if err := g.get(promCtx(srv.URL), &out); err == nil || !strings.Contains(err.Error(), "Grafana answered 502") {
		t.Fatalf("who answered: %v", err)
	}
}

func TestGetJSONStatusHook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "", http.StatusConflict) }))
	defer srv.Close()
	errNotReady := errors.New("not ready")
	g := getJSON{HTTP: srv.Client(), Path: Resource("x"), Limit: 1 << 10,
		Status: func(code int) (bool, error) { return code == http.StatusConflict, errNotReady }}
	var out struct{}
	if err := g.get(promCtx(srv.URL), &out); !errors.Is(err, errNotReady) {
		t.Fatalf("the hook ends the call: %v", err)
	}
	g.Status = func(int) (bool, error) { return true, nil }
	if err := g.get(promCtx(srv.URL), &out); err != nil {
		t.Fatalf("a handled status with no error is no error: %v", err)
	}
	g.Status = func(int) (bool, error) { return false, nil }
	if err := g.get(promCtx(srv.URL), &out); err == nil {
		t.Fatal("an unhandled status is an error")
	}
}
