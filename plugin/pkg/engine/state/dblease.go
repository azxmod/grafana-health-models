package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// The lock is a lease: the row named leaseName in hm_lease, holding its holder's ID and until when. The holder
// renews it every renewEvery; another instance takes it over only once it has expired and has stayed as it was for a
// whole leaseTTL on its own clock (the holder crashed or hangs). Every change of the row is a compare-and-swap on what
// the instance read, so two contenders never both win. Before every write the backend checks the row in the write's
// own transaction (the fence), so a holder that lost the lease writes nothing. Hosts are expected to keep their clocks
// within a few seconds of each other.

const leaseName = "state"

var (
	// leaseTTL is how long a lease holds without a renewal: what a crash costs before another instance takes over
	leaseTTL = 30 * time.Second
	// renewEvery is how often the holder renews it
	renewEvery = 10 * time.Second
)

// leaser is the lock a Store on a database takes.
type leaser interface {
	id() string
	renewInterval() time.Duration
	// foreignRenewing is the ID of the other instance that holds the lease and was seen renewing it, "" when there is
	// none: a live holder, not one handing it over
	foreignRenewing() string
	// tryAcquire takes the lease when there is none, it is the instance's own, or it has expired
	tryAcquire() (bool, error)
	// held is whether the lease still names this instance
	held() (bool, error)
	// renew moves the expiry on; false when the lease was lost
	renew() (bool, error)
	// release gives the lease up if it is still this instance's
	release() error
}

// dbLease is one instance's claim on the lease row.
type dbLease struct {
	get        func() (*db.DB, error)
	owner      string
	ttl, every time.Duration
	// seen is the other instance's lease as last read (its holder and expiry) and seenAt when this instance first saw
	// it so; only the waiting loop touches them
	seen   string
	seenAt time.Time
	// foreignHolder and foreignExpiry are the other holder and its expiry as first seen; renewing is set once the same
	// holder's expiry moved on, and cleared when the lease is gone or another's
	foreignHolder string
	foreignExpiry int64
	renewing      atomic.Pointer[string]
}

func newDBLease(get func() (*db.DB, error)) *dbLease {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return &dbLease{get: get, owner: hex.EncodeToString(b), ttl: leaseTTL, every: renewEvery}
}

func (l *dbLease) id() string                   { return l.owner }
func (l *dbLease) renewInterval() time.Duration { return l.every }
func (l *dbLease) foreignRenewing() string {
	if h := l.renewing.Load(); h != nil {
		return *h
	}
	return ""
}

// watch notes whether the other instance renews its lease: the same holder with a later expiry than first seen.
func (l *dbLease) watch(holder string, expires int64) {
	if holder != l.foreignHolder {
		l.foreignHolder, l.foreignExpiry = holder, expires
		l.renewing.Store(nil)
		return
	}
	if expires > l.foreignExpiry {
		l.renewing.Store(&holder)
	}
}

// unchanged is whether the other instance's lease has been the same, as seen by this one, for a whole ttl by its own
// monotonic clock: a live holder renews it (a new expiry) well within that.
func (l *dbLease) unchanged(holder string, expires int64) bool {
	key := fmt.Sprintf("%s|%d", holder, expires)
	if key != l.seen {
		l.seen, l.seenAt = key, time.Now()
	}
	return time.Since(l.seenAt) >= l.ttl
}

func (l *dbLease) tryAcquire() (bool, error) {
	d, err := l.get()
	if err != nil {
		return false, err
	}
	e := d.Engine()
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	now := time.Now()
	expires := now.Add(l.ttl).UnixMicro()
	var holder string
	var cur int64
	err = d.SQL().QueryRowContext(ctx, e.Bind("SELECT holder, expires_at FROM hm_lease WHERE name = ?"), leaseName).Scan(&holder, &cur)
	if errors.Is(err, sql.ErrNoRows) {
		l.seen = ""
		l.foreignHolder = ""
		l.renewing.Store(nil)
		res, err := d.SQL().ExecContext(ctx, e.InsertIgnore("hm_lease", "name", "holder", "expires_at"), leaseName, l.owner, expires)
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		return n == 1, nil // 0: another instance was quicker
	}
	if err != nil {
		return false, err
	}
	if holder != l.owner {
		l.watch(holder, cur)
		// Expired by its own word and unchanged for a whole ttl on this clock: a holder on a host whose clock is behind
		// ours writes an expiry that is already past here, but it renews it. One expired for longer than a whole ttl
		// is no such holder's (it would have renewed it by now): taken at once, so a crash costs the ttl, not two.
		stable := l.unchanged(holder, cur)
		longGone := now.UnixMicro()-cur > l.ttl.Microseconds()
		if now.UnixMicro() < cur || (!stable && !longGone) {
			return false, nil
		}
	}
	res, err := d.SQL().ExecContext(ctx, e.Bind("UPDATE hm_lease SET holder = ?, expires_at = ? WHERE name = ? AND holder = ? AND expires_at = ?"),
		l.owner, expires, leaseName, holder, cur)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (l *dbLease) held() (bool, error) {
	d, err := l.get()
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	var h string
	err = d.SQL().QueryRowContext(ctx, d.Engine().Bind("SELECT holder FROM hm_lease WHERE name = ? AND holder = ?"), leaseName, l.owner).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (l *dbLease) renew() (bool, error) {
	d, err := l.get()
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	res, err := d.SQL().ExecContext(ctx, d.Engine().Bind("UPDATE hm_lease SET expires_at = ? WHERE name = ? AND holder = ?"),
		time.Now().Add(l.ttl).UnixMicro(), leaseName, l.owner)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (l *dbLease) release() error {
	d, err := l.get()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	if _, err := d.SQL().ExecContext(ctx, d.Engine().Bind("DELETE FROM hm_lease WHERE name = ? AND holder = ?"), leaseName, l.owner); err != nil {
		return fmt.Errorf("releasing the state's lock: %w", err)
	}
	return nil
}
