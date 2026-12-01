package timeline

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func postNumbers(t *testing.T, h http.HandlerFunc, user *backend.User, body string) (int, []int64) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/timeline/numbers", strings.NewReader(body))
	r = r.WithContext(backend.WithUser(context.Background(), user))
	w := httptest.NewRecorder()
	h(w, r)
	var out []int64
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// POST timeline/numbers numbers the incidents it is asked for: once each, the same number when asked again (another
// case, a time within the same second, another case of the model's ID), and the same one the notifier's key gives.
func TestHandleNumbers(t *testing.T) {
	store := testStore(t)
	h := (&Timeline{Store: store}).HandleNumbers
	admin := &backend.User{Login: "admin", Role: "Admin"}
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC).UnixMilli()
	ms := strconv.FormatInt(t0, 10)
	code, first := postNumbers(t, h, admin, `{"model":"/subs/X/healthmodels/m","incidents":[{"entity":"Checkout","fired":`+ms+`},{"entity":"search","fired":`+ms+`},{"entity":"","fired":1}]}`)
	if code != http.StatusOK || len(first) != 3 || first[0] == 0 || first[1] == 0 || first[0] == first[1] || first[2] != 0 {
		t.Fatalf("first: %d %v", code, first)
	}
	_, again := postNumbers(t, h, admin, `{"model":"/subs/x/healthmodels/M","incidents":[{"entity":"checkout","fired":`+strconv.FormatInt(t0+437, 10)+`}]}`)
	if len(again) != 1 || again[0] != first[0] {
		t.Errorf("asked again (another case, a sub-second time): %v, want %d", again, first[0])
	}
	d, _ := store.H()
	if n, _ := d.IncidentNumberOf(t.Context(), "/subs/X/healthmodels/m", "checkout", time.UnixMilli(t0)); n != first[0] {
		t.Errorf("the notifier's key gives %d, want %d", n, first[0])
	}
	if code, _ := postNumbers(t, h, admin, `{"incidents":[]}`); code != http.StatusBadRequest {
		t.Errorf("no model: %d", code)
	}
	// A viewer burns no numbers; the datasource's service account numbers
	if code, _ := postNumbers(t, h, &backend.User{Login: "viewer", Email: "v@example.com", Role: "Viewer"}, `{"model":"m","incidents":[{"entity":"x","fired":`+ms+`}]}`); code != http.StatusForbidden {
		t.Errorf("a viewer: %d", code)
	}
	sa := &backend.User{Login: "sa-1-extsvc-azxmod-healthmodels-datasource", Email: "sa-1-extsvc-azxmod-healthmodels-datasource", Role: "Viewer"}
	if code, got := postNumbers(t, h, sa, `{"model":"m","incidents":[{"entity":"x","fired":`+ms+`}]}`); code != http.StatusOK || len(got) != 1 || got[0] == 0 {
		t.Errorf("the datasource: %d %v", code, got)
	}
}

// GET timeline/incidents also lists the numbered incidents no event tells of, as number-only entries (matched on whole
// seconds), so the datasource doesn't ask for their numbers again.
func TestHandleIncidentsListsNumberedIncidentsWithoutEvents(t *testing.T) {
	store := testStore(t)
	d, _ := store.H()
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	n, err := d.IncidentNumber(t.Context(), "m", "Checkout", t0.Add(300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{"model": {"m"}, "from": {t0.Add(-time.Hour).Format(time.RFC3339)}, "to": {t0.Add(time.Hour).Format(time.RFC3339)}}
	w := get(t, (&Timeline{Store: store}).HandleIncidents, "/timeline/incidents?"+q.Encode())
	var got []Incident
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got) != 1 || got[0].Number != n || !got[0].NumberOnly || got[0].Fired != t0.UnixMilli() {
		t.Fatalf("got %+v (%v)", got, err)
	}
}
