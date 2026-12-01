package grafana

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestTeamMemberCalls(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/api/org/users" {
			_, _ = w.Write([]byte(`[{"userId":7,"login":"ann","email":"Ann@Example.com"}]`))
			return
		}
		if r.Method == http.MethodDelete && r.URL.Path == "/api/teams/3/members/9" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"message":"ok"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "sa", srv.Client())
	ctx := context.Background()
	users, err := c.OrgUsers(ctx)
	if err != nil || len(users) != 1 || users[0].ID != 7 || users[0].Email != "Ann@Example.com" {
		t.Fatalf("users %v, %v", users, err)
	}
	if err := c.AddTeamMember(ctx, 3, 7); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveTeamMember(ctx, 3, 7); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveTeamMember(ctx, 3, 9); err != nil {
		t.Errorf("a user who isn't a member is no error: %v", err)
	}
	want := []string{"GET /api/org/users", "POST /api/teams/3/members", "DELETE /api/teams/3/members/7", "DELETE /api/teams/3/members/9"}
	if !slices.Equal(got, want) {
		t.Errorf("calls %v, want %v", got, want)
	}
}
