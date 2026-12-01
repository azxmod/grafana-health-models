package notifyinbox

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

const (
	// every is how often the holder looks at the inbox.
	every = 2 * time.Second
	// maxAge is how long a row that can't be handled is tried before it is dropped.
	maxAge = 10 * time.Minute
	// batch is how many rows one round takes.
	batch = 50
	// maxBody is the largest notification stored (the notifier's own limit).
	maxBody = 1 << 20
)

// Inbox stores the notifications of an instance without the state and handles them on the one that has it.
type Inbox struct {
	// H is the plugin's database, or why there is none yet.
	H func() (*db.DB, error)
	// Handle is the notifier's webhook handler (POST /notify).
	Handle http.HandlerFunc
	// ExternalURL reads the address the cards link to off a request's context, WithURL puts it on a stored one's.
	ExternalURL func(ctx context.Context) string
	WithURL     func(ctx context.Context, url string) context.Context
	// Begin starts work the state's release waits for (state.Store.Begin); it fails when this instance doesn't hold
	// the state.
	Begin func() (done func(), err error)
	// Now is the time; nil: time.Now.
	Now func() time.Time
}

func (i *Inbox) now() time.Time {
	if i.Now != nil {
		return i.Now()
	}
	return time.Now()
}

// Add stores the request's notification for the holder. It answers for the caller: 204 once stored, 400 for a body
// that isn't JSON-sized, 503 when the database can't be written (Grafana sends it again).
func (i *Inbox) Add(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		http.Error(w, "invalid notification", http.StatusBadRequest)
		return
	}
	d, err := i.H()
	if err == nil {
		err = d.AddInbox(r.Context(), db.InboxRow{ReceivedAt: i.now(), ExternalURL: i.ExternalURL(r.Context()), Body: string(body)})
	}
	if err != nil {
		slog.Warn("Storing a notification for the instance that holds the state failed", "error", err)
		http.Error(w, "the notification could not be stored: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// recorder is the status a handler answered with.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
func (r *recorder) WriteHeader(s int) {
	if r.status == 0 {
		r.status = s
	}
}

// Drain handles the stored notifications, oldest first, and returns how many it finished (handled or dropped). It stops
// at the first one the handler can't finish yet.
func (i *Inbox) Drain(ctx context.Context) int {
	d, err := i.H()
	if err != nil {
		return 0
	}
	rows, err := d.Inbox(ctx, batch)
	if err != nil {
		slog.Warn("Reading the stored notifications failed; trying again", "error", err)
		return 0
	}
	done := 0
	for _, row := range rows {
		finish, err := i.Begin()
		if err != nil {
			return done // this instance doesn't hold the state (any more): the next holder drains
		}
		req, _ := http.NewRequestWithContext(i.WithURL(ctx, row.ExternalURL), http.MethodPost, "/notify", bytes.NewReader([]byte(row.Body)))
		rec := &recorder{header: http.Header{}}
		i.Handle(rec, req)
		finish()
		if rec.status >= 500 {
			if i.now().Sub(row.ReceivedAt) < maxAge {
				return done
			}
			slog.Warn("A stored notification could not be handled for too long and is dropped", "status", rec.status, "answer", rec.body.String())
		}
		if err := d.DeleteInbox(ctx, row.ID); err != nil {
			slog.Warn("Deleting a handled notification failed; it is handled again", "error", err)
			return done
		}
		done++
	}
	return done
}

// Run drains the inbox until ctx ends. The holder runs it.
func (i *Inbox) Run(ctx context.Context) {
	for {
		i.Drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
