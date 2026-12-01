package operations

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// Edits at the same time (docs/contributing/design/state-layout.md): a page reads a document with its revision (rev) and saves what
// it changed, naming the old value of the part it replaces (expect). A save is refused with 409 only when the document
// changed since the page read it (the revision differs) and the part the save replaces is not what the page read; a
// save of another part lands on top. The refusal carries the current reply of the page's resource (reply.SendConflict),
// the revision it is at and who changed it last, and the page shows it: the answer to a save that lost.

// StaleError is a save refused because what it replaces was changed since the page read it.
type StaleError struct {
	// Last is who changed the document last (nil: not known)
	Last *ownership.Change
}

func (StaleError) Error() string { return "the document was changed since it was read" }

// Stale is whether a save made from revision read (nil: the client doesn't say, so no check) must be refused: the
// document is at cur, and same says whether the part the save replaces is still what the client read. same is not
// asked while the revisions agree.
func Stale(cur int64, read *int64, same func() bool) bool {
	return read != nil && *read != cur && !same()
}
