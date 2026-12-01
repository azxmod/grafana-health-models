package azurehm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

func tenantService(t *testing.T, h http.HandlerFunc) (*Service, *time.Time) {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }
	return svc, &now
}

// ARM's tenants come back by lower-case ID, named by their display name, and are kept for an hour.
func TestTenantNamesReadsARMOnceAnHour(t *testing.T) {
	var calls atomic.Int32
	svc, now := tenantService(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/tenants" || r.URL.Query().Get("api-version") != "2022-12-01" {
			t.Errorf("request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"value":[{"tenantId":"AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE","displayName":" Contoso "},{"tenantId":"11111111-2222-3333-4444-555555555555","displayName":""}]}`))
	})
	names, err := svc.TenantNames(context.Background())
	if err != nil || len(names) != 1 || names["aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"] != "Contoso" {
		t.Fatalf("names = %v, %v", names, err)
	}
	_, _ = svc.TenantNames(context.Background())
	if calls.Load() != 1 {
		t.Errorf("%d calls inside the hour", calls.Load())
	}
	*now = now.Add(time.Hour + time.Minute)
	_, _ = svc.TenantNames(context.Background())
	if calls.Load() != 2 {
		t.Errorf("%d calls after the hour", calls.Load())
	}
}

// A refusal is no error and no name: a page never fails because of it, and the identity isn't asked on every page.
func TestTenantNamesFailureIsAnEmptyAnswer(t *testing.T) {
	var calls atomic.Int32
	svc, _ := tenantService(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, `{"error":{"code":"AuthorizationFailed","message":"no"}}`, http.StatusForbidden)
	})
	for range 3 {
		if names, err := svc.TenantNames(context.Background()); err != nil || len(names) != 0 {
			t.Fatalf("names = %v, %v", names, err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("%d calls: a failure is kept for a while", calls.Load())
	}
}
