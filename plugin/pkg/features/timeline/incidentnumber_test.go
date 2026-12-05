package timeline

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"
)

// The incidents list carries the numbers, GET timeline/incident finds an incident by its number, and an incident
// the plugin never numbered has none.
func TestIncidentNumbersInTheResources(t *testing.T) {
	store := testStore(t)
	ctx := t.Context()
	d, _ := store.H()
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	for _, f := range []time.Time{t0, t0.Add(time.Hour)} {
		if err := d.AddAlertEvent(ctx, dbEvent("m", f, f, "fired", "fired", `{"state":"Degraded","severity":"Sev2","commitment":"Checkout Page"}`)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := d.IncidentNumber(ctx, "m", "Checkout", t0) // the first incident is numbered, the second was never posted
	if err != nil {
		t.Fatal(err)
	}
	tl := &Timeline{Store: store}
	q := url.Values{"model": {"m"}, "from": {t0.Add(-time.Hour).Format(time.RFC3339)}, "to": {t0.Add(3 * time.Hour).Format(time.RFC3339)}}
	var got []Incident
	w := get(t, tl.HandleIncidents, "/timeline/incidents?"+q.Encode())
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if got[1].Number != n || got[0].Number != 0 {
		t.Errorf("numbers: %+v", got)
	}
	var found Found
	w = get(t, tl.HandleIncident, "/timeline/incident?number="+strconv.FormatInt(n, 10))
	if err := json.Unmarshal(w.Body.Bytes(), &found); err != nil || w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if found.ModelID != "m" || found.Entity != "Checkout" || found.Fired != t0.UnixMilli() || found.Name != "Checkout Page" || found.Severity != "Sev2" {
		t.Errorf("found %+v", found)
	}
	if w := get(t, tl.HandleIncident, "/timeline/incident?number=999"); w.Code != http.StatusNotFound {
		t.Errorf("unknown number: %d", w.Code)
	}
	if w := get(t, tl.HandleIncident, "/timeline/incident?number=x"); w.Code != http.StatusBadRequest {
		t.Errorf("bad number: %d", w.Code)
	}
}
