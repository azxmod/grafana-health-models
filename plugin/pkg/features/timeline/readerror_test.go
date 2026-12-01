package timeline

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The timeline of a "can't read" card says so (Alert.ReadError), so the drawer knows it has no model to open without
// reading a model ID; an alert on an entity doesn't.
func TestTimelineSaysWhenTheAlertIsAReadError(t *testing.T) {
	s := testStore(t)
	fired := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	for _, a := range []struct{ model, entity string }{{card.ReadErrorModel, "DatasourceError"}, {"custom/shop", "checkout"}} {
		e := alertevents.Event{Model: a.model, Entity: a.entity, Fired: fired, At: fired, Kind: alertevents.Fired, Actor: alertevents.Grafana,
			Commitment: "Can't read Azure", Detail: map[string]any{"readError": "Grafana can't sign in to Azure"}}
		if err := s.Record(context.Background(), e); err != nil {
			t.Fatal(err)
		}
		q := url.Values{"model": {a.model}, "entity": {a.entity}, "fired": {strconv.FormatInt(fired.UnixMilli(), 10)}}
		got := answer(t, get(t, (&Timeline{Store: s}).HandleTimeline, "/timeline?"+q.Encode()))
		if want := a.model == card.ReadErrorModel; got.Alert.ReadError != want || len(got.Events) != 1 {
			t.Errorf("%s: readError %v (want %v), %d events", a.model, got.Alert.ReadError, want, len(got.Events))
		}
	}
}
