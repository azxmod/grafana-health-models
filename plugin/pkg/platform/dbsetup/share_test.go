package dbsetup

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

func TestDatabaseSharedByInstancesWithTheSameSettings(t *testing.T) {
	var opens atomic.Int32
	counting := func(ctx context.Context, c db.Config) (*db.DB, error) {
		opens.Add(1)
		return db.Open(ctx, c)
	}
	cfg, _ := settings.Database(sqliteSettings(t), nil)
	first := Open(context.Background(), cfg, nil, counting)
	waitCheck(t, first)
	second := Open(context.Background(), cfg, nil, counting) // a settings save: the next instance
	if c := second.Check(context.Background()); !c.OK {
		t.Fatalf("the second instance doesn't see the open database: %+v", c)
	}
	if first.sh != second.sh || opens.Load() != 1 {
		t.Errorf("shared %v, opened %d times", first.sh == second.sh, opens.Load())
	}
	first.Close() // the old instance is disposed
	if c := second.Check(context.Background()); !c.OK {
		t.Errorf("closed while another instance uses it: %+v", c)
	}

	// Other settings: a second database; the old one closes with its last instance
	other, _ := settings.Database(sqliteSettings(t), nil)
	third := Open(context.Background(), other, nil, counting)
	if c := waitCheck(t, third); !c.OK || third.sh == second.sh || opens.Load() != 2 {
		t.Errorf("%+v, opened %d times", c, opens.Load())
	}
	old := second.sh
	second.Close()
	old.mu.Lock()
	closed := old.db == nil
	old.mu.Unlock()
	if !closed {
		t.Error("the old database stays open after its last instance")
	}
	if c := third.Check(context.Background()); !c.OK {
		t.Errorf("the new database was closed: %+v", c)
	}
	third.Close()
}
