package healthmodels

import (
	"context"
	"sync"
	"time"
)

// StaleRead says that a read of alerts was answered with less than asked for: with an older read because the source
// couldn't be asked (Age), or with the newest alerts of a list too long to read whole (Cut). The page that asked shows the
// list with a notice instead of an error or a silent gap.
type StaleRead struct {
	// Age is how old the list shown is.
	Age time.Duration
	// Throttled is whether the source answered that it is asked too often (else it didn't answer, or failed).
	Throttled bool
	// Cut, when above 0, says the list is the newest Cut alerts: the source's read ran past what one read follows
	// (Age is 0 then).
	Cut int
}

type staleKey struct{}

type staleNote struct {
	mu   sync.Mutex
	list []StaleRead
}

// WithStaleNotes is ctx with a place where the reads made with it say they answered with an older read, and the func
// that gives what they said: call it after the reads.
func WithStaleNotes(ctx context.Context) (context.Context, func() []StaleRead) {
	n := &staleNote{}
	return context.WithValue(ctx, staleKey{}, n), func() []StaleRead {
		n.mu.Lock()
		defer n.mu.Unlock()
		return append([]StaleRead(nil), n.list...)
	}
}

// NoteStale tells the reader of ctx (WithStaleNotes) that the read was answered with an older one; without one it does
// nothing.
func NoteStale(ctx context.Context, s StaleRead) {
	if n, ok := ctx.Value(staleKey{}).(*staleNote); ok {
		n.mu.Lock()
		n.list = append(n.list, s)
		n.mu.Unlock()
	}
}

type freshKey struct{}

// AsFresh marks ctx as a read that wants the source's own current states, not what a poll stored a minute ago (an alert
// card's image: the entity that fired and everything under it, in the models it nests too). A source without a poll
// reads as it always does.
func AsFresh(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, true) }

// IsFresh says whether ctx wants fresh states (AsFresh).
func IsFresh(ctx context.Context) bool { v, _ := ctx.Value(freshKey{}).(bool); return v }

// AsStored marks ctx as a read of the poll's stored states even inside a fresh one (AsFresh): what is read for the
// context of an entity, not for the entity itself.
func AsStored(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, false) }

type firingOnlyKey struct{}

// AsFiringOnly marks ctx as the read of what is firing now: a source's alerts then need only be the ones fired, however
// long ago, not the resolved ones (the Firing view's list; a smaller read).
func AsFiringOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, firingOnlyKey{}, true)
}

// IsFiringOnly says whether ctx is a firing-only read (AsFiringOnly).
func IsFiringOnly(ctx context.Context) bool { v, _ := ctx.Value(firingOnlyKey{}).(bool); return v }

type multiModelKey struct{}

// AsMultiModelRead marks ctx as the read of a page of many models at once: a source that can't give it the one read it
// shares may answer with the last read or an error, but must not make a read per model.
func AsMultiModelRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, multiModelKey{}, true)
}

// IsMultiModelRead says whether ctx is a many-models read (AsMultiModelRead).
func IsMultiModelRead(ctx context.Context) bool { v, _ := ctx.Value(multiModelKey{}).(bool); return v }
