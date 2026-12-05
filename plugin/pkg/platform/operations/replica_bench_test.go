package operations

import (
	"fmt"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// BenchmarkReplicaGet is what Get costs a replica that doesn't hold the lock, with 50 models and 20 teams stored and
// nothing changing between the reads.
func BenchmarkReplicaGet(b *testing.B) {
	d := statetest.DB(b)
	writer := New(state.OpenUnlocked(state.Use(d)), nil)
	_, err := writer.Change(func(cur Ops) (Ops, error) {
		for i := range 50 {
			cur.Models[fmt.Sprintf("model-%d", i)] = subscribed("1")
		}
		for i := range 20 {
			cur.Teams[fmt.Sprint(i)] = Team{Channel: "19:a@x"}
		}
		return cur, nil
	})
	if err != nil {
		b.Fatal(err)
	}
	replica := New(state.Open(state.Use(d)), nil) // never runs: doesn't hold
	b.ResetTimer()
	for range b.N {
		replica.Get()
	}
}
