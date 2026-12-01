package notifyinbox

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
)

type urlKey struct{}

// fixture is an inbox on a database whose handler records what it is given and answers with status.
type fixture struct {
	in     *Inbox
	d      *db.DB
	got    []string
	urls   []string
	status int
	now    time.Time
	holds  bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{d: dbtest.DB(t), status: http.StatusNoContent, now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC), holds: true}
	f.in = &Inbox{
		H: func() (*db.DB, error) { return f.d, nil },
		Handle: func(w http.ResponseWriter, r *http.Request) {
			b := new(bytes.Buffer)
			_, _ = b.ReadFrom(r.Body)
			f.got = append(f.got, b.String())
			f.urls = append(f.urls, r.Context().Value(urlKey{}).(string))
			w.WriteHeader(f.status)
		},
		ExternalURL: func(context.Context) string { return "https://grafana.example" },
		WithURL:     func(ctx context.Context, u string) context.Context { return context.WithValue(ctx, urlKey{}, u) },
		Begin: func() (func(), error) {
			if !f.holds {
				return nil, errors.New("not the holder")
			}
			return func() {}, nil
		},
		Now: func() time.Time { return f.now },
	}
	return f
}

func (f *fixture) add(t *testing.T, body string) {
	t.Helper()
	w := httptest.NewRecorder()
	f.in.Add(w, httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader(body)))
	if w.Code != http.StatusNoContent {
		t.Fatalf("Add = %d %s", w.Code, w.Body.String())
	}
}

func (f *fixture) left(t *testing.T) int {
	t.Helper()
	rows, err := f.d.Inbox(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func TestDrainHandlesInOrderAndDeletes(t *testing.T) {
	f := newFixture(t)
	f.add(t, `{"n":1}`)
	f.add(t, `{"n":2}`)
	if n := f.in.Drain(context.Background()); n != 2 || len(f.got) != 2 || f.got[0] != `{"n":1}` || f.got[1] != `{"n":2}` || f.urls[0] != "https://grafana.example" {
		t.Fatalf("drained %d: %v %v", n, f.got, f.urls)
	}
	if f.left(t) != 0 {
		t.Error("handled rows stay")
	}
}

// A handler that can't finish yet (5xx: the card's images are rendering) leaves its row and the ones after it for the
// next round, in order.
func TestDrainKeepsWhatCantBeHandledYet(t *testing.T) {
	f := newFixture(t)
	f.add(t, "a")
	f.add(t, "b")
	f.status = http.StatusServiceUnavailable
	if n := f.in.Drain(context.Background()); n != 0 || len(f.got) != 1 || f.left(t) != 2 {
		t.Fatalf("drained %d, handled %v, left %d", n, f.got, f.left(t))
	}
	f.status = http.StatusNoContent
	f.got = nil
	if n := f.in.Drain(context.Background()); n != 2 || f.got[0] != "a" || f.got[1] != "b" || f.left(t) != 0 {
		t.Errorf("next round drained %d: %v", n, f.got)
	}
}

// A refused request (4xx) is final: the notification is dropped, not tried again for ever.
func TestDrainDeletesWhatTheHandlerRefuses(t *testing.T) {
	f := newFixture(t)
	f.add(t, "bad")
	f.status = http.StatusBadRequest
	if n := f.in.Drain(context.Background()); n != 1 || f.left(t) != 0 {
		t.Errorf("drained %d, left %d", n, f.left(t))
	}
}

func TestDrainDropsARowThatNeverWorks(t *testing.T) {
	f := newFixture(t)
	f.add(t, "old")
	f.status = http.StatusServiceUnavailable
	f.now = f.now.Add(maxAge + time.Second)
	if n := f.in.Drain(context.Background()); n != 1 || f.left(t) != 0 {
		t.Errorf("drained %d, left %d", n, f.left(t))
	}
}

// An instance that doesn't hold the state (a handover) handles nothing and keeps every row for the next holder.
func TestRowsStayWhenTheInstanceIsNotTheHolder(t *testing.T) {
	f := newFixture(t)
	f.add(t, "kept")
	f.holds = false
	if n := f.in.Drain(context.Background()); n != 0 || len(f.got) != 0 || f.left(t) != 1 {
		t.Errorf("drained %d, handled %v, left %d", n, f.got, f.left(t))
	}
	f.holds = true
	if n := f.in.Drain(context.Background()); n != 1 || len(f.got) != 1 {
		t.Errorf("the next holder drained %d", n)
	}
}

func TestAddRefusesWhatCantBeStored(t *testing.T) {
	f := newFixture(t)
	f.in.H = func() (*db.DB, error) { return nil, errors.New("no database") }
	w := httptest.NewRecorder()
	f.in.Add(w, httptest.NewRequest(http.MethodPost, "/notify", strings.NewReader("x")))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("Add without a database = %d", w.Code)
	}
}
