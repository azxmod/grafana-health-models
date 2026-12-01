package azurehm

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

func TestAnnotationsAreCachedAndShared(t *testing.T) {
	var calls atomic.Int32
	inner := fakeAnnotationsAPI(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond) // concurrent readers overlap
		inner.ServeHTTP(w, r)
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Date(2026, 5, 5, 0, 0, 30, 0, time.UTC)
	svc.now = func() time.Time { return now }
	from := now.Add(-48 * time.Hour)

	// Five viewers at once: one set of calls (the entity list, web's two pages, db and gone)
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if list, err := svc.Annotations(t.Context(), testModel, "", from, now); err != nil || len(list) != 3 {
				t.Errorf("list = %v, %v", list, err)
			}
		}()
	}
	wg.Wait()
	first := calls.Load()
	if first != 5 {
		t.Errorf("calls = %d, want 5", first)
	}
	// Within the TTL and the same minute: no calls
	now = now.Add(20 * time.Second)
	list, err := svc.Annotations(t.Context(), testModel, "", from.Add(20*time.Second), now)
	if err != nil || len(list) != 3 || calls.Load() != first {
		t.Fatalf("cached read: %d notes, %v, %d calls", len(list), err, calls.Load())
	}
	if list[0].Title != "web" {
		t.Errorf("title = %q", list[0].Title)
	}
	// Later: read again
	now = now.Add(3 * time.Minute)
	if _, err := svc.Annotations(t.Context(), testModel, "", from.Add(4*time.Minute), now); err != nil || calls.Load() == first {
		t.Errorf("after the TTL: %v, %d calls", err, calls.Load())
	}
}

func TestAnnotationsFirstErrorStopsTheRest(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			names := make([]string, 60)
			for i := range names {
				names[i] = `{"name":"entity-` + strconv.Itoa(i+10) + `"}`
			}
			_, _ = w.Write([]byte(`{"value":[` + strings.Join(names, ",") + `]}`))
			return
		}
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthorizationFailed","message":"no"}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Now()
	if _, err := svc.Annotations(t.Context(), testModel, "", now.Add(-time.Hour), now); err == nil {
		t.Fatal("no error")
	}
	if n := calls.Load(); n >= 60 {
		t.Errorf("%d calls: the first error didn't stop the rest", n)
	}
}
