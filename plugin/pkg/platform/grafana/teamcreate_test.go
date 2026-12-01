package grafana

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateTeamPostsTheNameAndReturnsTheTeam(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = r.Method + " " + r.URL.Path + " " + strings.TrimSpace(string(raw))
		_, _ = w.Write([]byte(`{"teamId":12,"uid":"u12","message":"Team created"}`))
	}))
	defer srv.Close()
	team, err := NewClient(srv.URL, "sa", srv.Client()).CreateTeam(context.Background(), "Payments team")
	if err != nil || team.ID != 12 || team.UID != "u12" || team.Name != "Payments team" {
		t.Fatalf("%+v %v", team, err)
	}
	if body != `POST /api/teams {"name":"Payments team"}` {
		t.Errorf("request: %s", body)
	}
}

func TestCreateTeamSaysWhyItFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Team name taken"}`, http.StatusConflict)
	}))
	defer srv.Close()
	_, err := NewClient(srv.URL, "sa", srv.Client()).CreateTeam(context.Background(), "Payments team")
	if err == nil || !strings.Contains(err.Error(), "409") {
		t.Errorf("%v", err)
	}
}
