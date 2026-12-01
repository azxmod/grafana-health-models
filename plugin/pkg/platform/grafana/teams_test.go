package grafana

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// The teams are read page by page; a list short of Grafana's total is an error, not a shorter list.
func TestTeamsAreReadPageByPage(t *testing.T) {
	old := teamsPerPage
	teamsPerPage = 2
	defer func() { teamsPerPage = old }()
	total, lie := 5, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		out := ""
		for i := (page-1)*2 + 1; i <= page*2 && i <= total; i++ {
			if lie && page > 1 {
				break
			}
			if out != "" {
				out += ","
			}
			out += fmt.Sprintf(`{"id":%d,"name":"t%d"}`, i, i)
		}
		fmt.Fprintf(w, `{"totalCount":%d,"teams":[%s]}`, total, out)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "sa", srv.Client())
	teams, err := c.Teams(context.Background())
	if err != nil || len(teams) != 5 || teams[4].ID != 5 {
		t.Fatalf("teams %v, %v; want all 5 over 3 pages", teams, err)
	}
	lie = true
	if teams, err = c.Teams(context.Background()); err == nil {
		t.Errorf("a short list was accepted: %v", teams)
	}
}
