package timeline

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

// GET timeline/incidents lists the model's incidents that began in the range, from the stored events.
func TestHandleIncidents(t *testing.T) {
	store := testStore(t)
	ctx := t.Context()
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	rec := func(model string, fired time.Time, min int, kind, key, detail string) {
		t.Helper()
		d, _ := store.H()
		if err := d.AddAlertEvent(ctx, dbEvent(model, fired, fired.Add(time.Duration(min)*time.Minute), kind, key, detail)); err != nil {
			t.Fatal(err)
		}
	}
	rec("m", t0, 0, "fired", "fired", `{"state":"Degraded","severity":"Sev2"}`)
	rec("m", t0, 5, "state", "s", `{"from":"Degraded","to":"Unhealthy","toSeverity":"Sev3"}`)
	rec("m", t0, 9, "recovered", "r", `{}`)
	rec("m", t0.Add(48*time.Hour), 0, "fired", "fired", `{"state":"Degraded","severity":"Sev2"}`) // outside the range
	rec("other", t0, 0, "fired", "fired", `{"state":"Unhealthy","severity":"Sev3"}`)              // another model

	h := (&Timeline{Store: store}).HandleIncidents
	q := url.Values{"model": {"m"}, "from": {t0.Add(-time.Hour).Format(time.RFC3339)}, "to": {t0.Add(time.Hour).Format(time.RFC3339)}}
	w := get(t, h, "/timeline/incidents?"+q.Encode())
	var got []Incident
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if len(got) != 1 || got[0].State != "Unhealthy" || got[0].Severity != "Sev3" || got[0].Fired != t0.UnixMilli() || got[0].Ended != t0.Add(9*time.Minute).UnixMilli() {
		t.Errorf("got %+v", got)
	}
	if w := get(t, h, "/timeline/incidents?model=m"); w.Code != http.StatusBadRequest {
		t.Errorf("without a range: %d", w.Code)
	}
}
