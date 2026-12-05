package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const rhResource = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.Foo/bars/b"

func entityOf(t *testing.T, resourceID string) healthmodels.Entity {
	t.Helper()
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"properties":{"signalGroups":{"azureResource":{"azureResourceId":"`+resourceID+`"}}}}`), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestResourceHealthUnsupportedType(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"code":"UnsupportedResourceType","message":"Resource type not supported."}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	from, to := time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC)

	e := entityOf(t, rhResource)
	if !svc.ResourceHealthCovers(e) {
		t.Fatal("a type is covered until Resource Health refuses it")
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.ResourceHealthEvents(context.Background(), rhResource, from, to); !errors.Is(err, healthmodels.ErrResourceHealthUnsupported) {
			t.Fatalf("call %d: err = %v, want unsupported", i, err)
		}
	}
	if calls != 1 {
		t.Errorf("Resource Health was asked %d times, want once (the type is remembered)", calls)
	}
	if svc.ResourceHealthCovers(e) {
		t.Error("the refused type is still offered")
	}
}

func TestResourceHealthNotAskedForAHealthModel(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	if svc.ResourceHealthCovers(entityOf(t, nestedModelID)) {
		t.Error("an entity whose resource is a health model is offered Resource Health")
	}
	now := time.Now()
	if _, err := svc.ResourceHealthEvents(context.Background(), nestedModelID, now.Add(-time.Hour), now); !errors.Is(err, healthmodels.ErrResourceHealthUnsupported) {
		t.Errorf("err = %v", err)
	}
	if calls != 0 {
		t.Errorf("%d calls to Azure, want none", calls)
	}
}

func TestResourceHealthForbiddenStaysAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthorizationFailed","message":"No permission."}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Now()
	_, err := svc.ResourceHealthEvents(context.Background(), rhResource, now.Add(-time.Hour), now)
	if err == nil || errors.Is(err, healthmodels.ErrResourceHealthUnsupported) || !strings.Contains(err.Error(), "No permission.") {
		t.Errorf("err = %v, want the 403 with its text", err)
	}
	if !svc.resourceHealthCoversType("Microsoft.Foo/bars") {
		t.Error("a 403 must not mark the type unsupported")
	}
}
