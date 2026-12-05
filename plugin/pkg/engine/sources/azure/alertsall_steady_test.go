package azurehm

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A steady 24 h view asked every 20 s (each ask after the reuse ended) is one Resource Graph read per ask and is never
// answered with an older list, however long the screen polls and whenever the widest ask of the last minutes expires.
func TestSteadyDayViewIsOneReadPerAskAndNeverStale(t *testing.T) {
	s, g := graphService(t)
	g.unlimited.Store(true)
	clock := time.Now()
	s.now = func() time.Time { return clock }
	const asks = 1000
	for i := range asks {
		clock = clock.Add(20 * time.Second)
		ctx, notes := healthmodels.WithStaleNotes(context.Background())
		if _, err := s.Alerts(ctx, shopModel(i%shopModels), "", clock.Add(-24*time.Hour), clock); err != nil {
			t.Fatal(err)
		}
		if n := notes(); len(n) != 0 {
			t.Fatalf("ask %d was answered with an older list: %+v", i, n)
		}
	}
	t.Logf("%d Resource Graph requests for %d asks", g.requests.Load(), asks)
	if n := g.requests.Load(); n > asks+5 {
		t.Errorf("%d Resource Graph requests for %d asks, want about one per ask (alertTTL)", n, asks)
	}
}
