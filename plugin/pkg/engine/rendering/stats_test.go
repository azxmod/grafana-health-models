package rendering

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestRecordJSONHasTheEntity(t *testing.T) {
	b, err := json.Marshal(Record{Model: "m", Entity: "checkout", Theme: "dark", Outcome: OutcomeOK, Duration: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	if got["entity"] != "checkout" || got["durationSeconds"] != 1.0 {
		t.Fatalf("%s", b)
	}
}

func TestPercentile(t *testing.T) {
	v := []float64{10, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	for q, want := range map[float64]float64{0.5: 5, 0.95: 10, 0: 1, 1: 10} {
		if got := Percentile(v, q); got != want {
			t.Errorf("q=%v: %v, want %v", q, got, want)
		}
	}
	if Percentile(nil, 0.5) != 0 {
		t.Error("none should be 0")
	}
}

func TestRingKeepsTheLastHundredAndSummarises(t *testing.T) {
	g := &ring{}
	now := time.Now()
	g.add(Record{At: now.Add(-2 * time.Hour), Outcome: OutcomeOK, Duration: time.Hour}) // too old for the hour
	for i := range RingSize + 20 {
		g.add(Record{At: now, Outcome: OutcomeOK, Duration: time.Duration(i+1) * time.Second})
	}
	g.add(Record{At: now, Outcome: OutcomeError, Error: "late"})
	s := g.summary(now)
	if s.Renders != RingSize {
		t.Fatalf("%d kept, want %d", s.Renders, RingSize)
	}
	if len(s.Failures) != 1 || s.Failures[0].Error != "late" || len(s.Recent) != MaxRecent {
		t.Fatalf("failures %v, recent %d", s.Failures, len(s.Recent))
	}
	// the ring holds the last 99 ok renders (22..120 s) and the failure
	if s.LastHour != RingSize-1 || s.Median != 71 || s.P95 != 116 {
		t.Fatalf("hour %d median %v p95 %v", s.LastHour, s.Median, s.P95)
	}
}

func TestRecordImageCountsPerOutcome(t *testing.T) {
	count := func(o string) float64 { return testutil.ToFloat64(rendersTotal.WithLabelValues(o)) }
	ok, bad, gone := count(OutcomeOK), count(OutcomeError), count(OutcomeCanceled)
	RecordImage(context.Background(), "m", "web", "dark", time.Second, 1234, nil)
	RecordImage(context.Background(), "m", "web", "dark", time.Second, 0, errors.New("drawing"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	RecordImage(ctx, "m", "web", "light", time.Second, 0, errors.New("uploading"))
	if count(OutcomeOK)-ok != 1 || count(OutcomeError)-bad != 1 || count(OutcomeCanceled)-gone != 1 {
		t.Errorf("counted ok %v error %v canceled %v", count(OutcomeOK)-ok, count(OutcomeError)-bad, count(OutcomeCanceled)-gone)
	}
	if last := recent.summary(time.Now()).Recent[0]; last.Outcome != OutcomeCanceled || last.Theme != "light" {
		t.Errorf("last %+v", last)
	}
	reused := testutil.ToFloat64(reusedTotal)
	CountReused()
	if testutil.ToFloat64(reusedTotal)-reused != 1 {
		t.Error("reuse not counted")
	}
}
