// Package reply is how the app's resources answer: JSON, the refusals of a save (400, 403, 409, 503) and the 409 of a
// stale save with the document as it is now.
//
// Start here: reply.go (SendJSON, Fail, Refusal, Decode, WriteJSON, FromFrontend, Invalid, Forbidden, SaveFailed), conflict.go (SendConflict and the
// body of the 409).
//
// Must not import: pkg/app, pkg/engine/notify, pkg/datasource, pkg/engine/sources. It knows the state's errors and the
// ownership.Change that says who changed a document last, nothing of what a document holds.
//
// Invariants:
//   - A save that fails always answers JSON with a message the page shows as it is (SaveFailed), never a bare status.
//   - A stale save answers 409 with the revision now, who changed it last and the page's resource as GET reads it
//     (docs/contributing/design/state-layout.md); the caller decides what is stale.
package reply
