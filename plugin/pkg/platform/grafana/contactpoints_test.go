package grafana

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// The names are sorted and each once, however many integrations a contact point has.
func TestContactPointNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/provisioning/contact-points" || r.Header.Get("Authorization") != "Bearer sa" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`[{"name":"Pager"},{"name":"Email"},{"name":"Pager"},{"name":""}]`))
	}))
	defer srv.Close()
	got, err := NewClient(srv.URL, "sa", srv.Client()).ContactPointNames(context.Background())
	if err != nil || !slices.Equal(got, []string{"Email", "Pager"}) {
		t.Errorf("%v, %v", got, err)
	}
	if _, err := NewClient(srv.URL, "other", srv.Client()).ContactPointNames(context.Background()); err == nil {
		t.Error("a refused read: want an error")
	}
}
