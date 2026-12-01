package azurehm

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

// fakeAnnotationsAPI lists entities web, db and gone, and serves getDataAnnotations: web has three notes in pages of
// two (a marker pages without startAt/endAt), db has none, gone answers 404.
func fakeAnnotationsAPI(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/entities"):
			_, _ = w.Write([]byte(`{"value":[{"name":"web"},{"name":"db"},{"name":"gone"}]}`))
		case strings.HasSuffix(r.URL.Path, "/entities/web/getDataAnnotations"):
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if _, ok := req["nextMarker"]; ok {
				if _, bad := req["startAt"]; bad {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				_, _ = w.Write([]byte(`{"entityName":"web","annotations":[{"createdAt":"2026-05-04T01:00:00Z","description":"first","annotationDetails":{}}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"entityName":"web","annotations":[
				{"createdAt":"2026-05-04T14:30:00Z","description":"Deployed 2.4.1","annotationDetails":{"environment":"production","changedBy":"pipeline"}},
				{"createdAt":"2026-05-04T03:15:00Z","description":"Scaled out","annotationDetails":{"instanceCount":"6"}}],"nextMarker":"m1"}`))
		case strings.HasSuffix(r.URL.Path, "/entities/db/getDataAnnotations"):
			_, _ = w.Write([]byte(`{"entityName":"db","annotations":[]}`))
		case strings.HasSuffix(r.URL.Path, "/getDataAnnotations"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"EntityNotFound","message":"no such entity"}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
}

func TestAnnotations(t *testing.T) {
	srv := httptest.NewServer(fakeAnnotationsAPI(t))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Date(2026, 5, 5, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	from := now.Add(-48 * time.Hour)

	t.Run("one entity pages and sorts", func(t *testing.T) {
		list, err := svc.Annotations(t.Context(), testModel, "web", from, now)
		if err != nil || len(list) != 3 {
			t.Fatalf("list = %v, %v", list, err)
		}
		if list[0].Text != "first" || list[2].Text != "Deployed 2.4.1" || list[2].Entity != "web" || list[2].Tags["changedBy"] != "pipeline" {
			t.Errorf("list = %+v", list)
		}
	})
	t.Run("the model skips an entity that is gone", func(t *testing.T) {
		list, err := svc.Annotations(t.Context(), testModel, "", from, now)
		if err != nil || len(list) != 3 {
			t.Fatalf("list = %v, %v", list, err)
		}
	})
	t.Run("a named entity that is gone is the error", func(t *testing.T) {
		_, err := svc.Annotations(t.Context(), testModel, "gone", from, now)
		var armErr *azure.Error
		if !errors.As(err, &armErr) || armErr.Status != http.StatusNotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("invalid names", func(t *testing.T) {
		if _, err := svc.Annotations(t.Context(), testModel, "../x", from, now); err == nil {
			t.Error("a bad entity name was accepted")
		}
		if _, err := svc.Annotations(t.Context(), "/subscriptions/x", "web", from, now); err == nil {
			t.Error("a bad model ID was accepted")
		}
	})
	t.Run("an empty range", func(t *testing.T) {
		list, err := svc.Annotations(t.Context(), testModel, "web", now, now)
		if err != nil || len(list) != 0 {
			t.Errorf("list = %v, %v", list, err)
		}
	})
}

func TestAnnotationsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthorizationFailed","message":"no getDataAnnotations"}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Now()
	_, err := svc.Annotations(t.Context(), testModel, "web", now.Add(-time.Hour), now)
	if err == nil || !strings.Contains(err.Error(), "AuthorizationFailed") {
		t.Errorf("err = %v", err)
	}
}
