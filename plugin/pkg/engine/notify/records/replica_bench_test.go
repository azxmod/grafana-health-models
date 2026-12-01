package records

import (
	"fmt"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// BenchmarkReplicaReload is what each read route that wraps its handler in Reload costs a replica that doesn't hold
// the lock, with 2,000 cards, 200 mutes and 50 windows stored and nothing changing between the reads.
func BenchmarkReplicaReload(b *testing.B) {
	d := statetest.DB(b)
	writer := state.OpenUnlocked(state.Use(d))
	var ops []state.Op
	for i := range 2000 {
		ops = append(ops, state.Op{Kind: state.KindCard, Key: fmt.Sprintf("teams|group-%d", i), Rev: state.Any, Value: Card{At: time.Now(), Phase: "Degraded"}})
	}
	for i := range 200 {
		ops = append(ops, state.Op{Kind: state.KindMute, Key: fmt.Sprintf("group-%d", i), Rev: state.Any, Value: map[string]any{"at": time.Now(), "model": "m"}})
	}
	for i := range 50 {
		ops = append(ops, state.Op{Kind: state.KindWindow, Key: fmt.Sprintf("w%d", i), Rev: state.Any, Value: map[string]any{"targets": []map[string]any{{"model": "m"}}}})
	}
	if err := writer.Batch(ops...); err != nil {
		b.Fatal(err)
	}
	replica := New(state.Open(state.Use(d))) // never runs: doesn't hold
	b.ResetTimer()
	for range b.N {
		replica.Reload()
	}
}

func benchRecords(b *testing.B) *Records {
	verifyFlush = nil // the tests' check marshals every record at each flush
	r := newRecords(b.TempDir())
	now := time.Now().UTC()
	for i := range 2000 {
		_ = r.Put(fmt.Sprintf("teams|group-%d", i), Card{At: now, Phase: "Degraded"})
	}
	return r
}

// BenchmarkSaveOneCard is what the holder pays to record one card among 2,000: it marshals that card only.
func BenchmarkSaveOneCard(b *testing.B) {
	r := benchRecords(b)
	b.ResetTimer()
	for i := range b.N {
		_ = r.Put("teams|group-7", Card{At: time.Now(), Phase: fmt.Sprint(i)})
	}
}

// BenchmarkMarshalEveryRecord is the marshalling a save made before it knew which records changed: all of them.
func BenchmarkMarshalEveryRecord(b *testing.B) {
	r := benchRecords(b)
	b.ResetTimer()
	for range b.N {
		r.mu.Lock()
		_, _ = r.desired()
		r.mu.Unlock()
	}
}
