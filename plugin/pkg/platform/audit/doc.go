// Package audit is who changed what: the auditor of a request (login and time), the line a change logs, the words
// that say what changed, and the team names and admins the pages and the rules show.
//
// Start here: audit.go (Of, LogChange, JoinWhat; Names.Team and AdminsOf over a Teams reader, which
// *access.Access is).
//
// Must not import: pkg/app, pkg/engine/notify, pkg/datasource, pkg/engine/sources. The documents that carry lastChange are
// ownership's and the operations'; this package only makes the values.
//
// Invariants:
//   - A failed read of Grafana's teams never retitles a team: Names.Team answers the last name read, or "team <id>".
//   - Every change logs one Info line with the user, the document and what changed, and nothing when nothing did.
package audit
