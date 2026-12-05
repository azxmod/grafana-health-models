package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Any is the revision of a write that checks none: the plugin's own records, which only the lease holder writes.
const Any int64 = -1

// ErrConflict is a write whose revision isn't the stored one: someone changed the document since it was read.
var ErrConflict = errors.New("the document was changed since it was read")

// ConflictError says which document a write found changed.
type ConflictError struct {
	Kind, Key string
	// Have is the revision the write named, Stored the one stored (0: the document isn't there)
	Have, Stored int64
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("%s %q is at revision %d, not %d: %v", e.Kind, e.Key, e.Stored, e.Have, ErrConflict)
}

func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

// Doc is a stored document: its key, its revision (raised by each write, 1 for the first) and its JSON.
type Doc struct {
	Key  string          `json:"key"`
	Rev  int64           `json:"rev"`
	Data json.RawMessage `json:"doc"`
}

// Decode reads the document's JSON into v.
func (d Doc) Decode(v any) error { return json.Unmarshal(d.Data, v) }

// Op is one write of a Batch: Value stored under Kind and Key (Delete: removed instead). Rev is the revision the
// document must have (0: it must not be there; Any: no check).
type Op struct {
	Kind, Key string
	Rev       int64
	Value     any
	Delete    bool
}

// rawOp is an Op with its value marshalled.
type rawOp struct {
	Kind, Key string
	Rev       int64
	Data      json.RawMessage // nil: delete
}

// Backend is where the documents live: the plugin's database (dbBackend). A
// backend keeps every document in memory once loaded, so reads cost nothing.
type Backend interface {
	// Load reads everything again from where the documents live and says what it found; an error is a state that
	// can't be used (the database isn't open, a failed read): the backend keeps what it held, and the store writes
	// nothing until a Load works.
	Load() (Report, error)
	// Refresh reads again only the kinds whose generation (hm_state_gen) moved since memory was read; an error leaves
	// memory as it was.
	Refresh() error
	// Version is how many times the documents of the kind changed in memory (a load, a refresh, a write): what the
	// owner of a decoded copy compares to know it is behind.
	Version(kind string) uint64
	// Get is the document, as loaded or last written.
	Get(kind, key string) (Doc, bool)
	// List are the documents of the kind, in key order.
	List(kind string) []Doc
	// Apply writes the operations in order, all or nothing as far as revisions go: every revision is checked first
	// and none is written when one differs (*ConflictError). It returns the new revision of each operation (0 for a
	// delete). A holder (the lease's owner) is checked in the write's own transaction: ErrNotHolder when the lease
	// names another; "" checks none.
	Apply(ops []rawOp, holder string) ([]int64, error)
}

// Report is what a Load read: documents per kind and how long it took.
type Report struct {
	Counts map[string]int
	Took   time.Duration
}
