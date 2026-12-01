// Package diagnostics serves what AzX Health Models says about itself: GET diagnostics (the lines of the Diagnostics
// page and of a model page's Diagnostics box), GET cards (the Open cards tab: every card still open in a channel, one row per card, read from the records' open cards) and GET connections (the Configuration page's secrets, bot sign-in, email
// and database checks) and GET rendering/stats (the recent images).
//
// Start here: api.go (Deps, API, the diagnostics resource, its 30-second cache and the models' status), plugin.go (the
// Plugin lines), models.go (the Models and Entities lines), signalerrors.go (a line per signal with an error, from the datasource's signalErrors query), cards.go (the open cards), connections.go (the Connections and rendering stats
// resources and the Teams bot's sign-in check).
//
// Must not import: pkg/app, pkg/datasource, pkg/engine/sources. The app fills Deps (the state, the operations, the database,
// the recorder's failures, the notifier's last deliveries, a function that runs the datasource's model queries, the
// team names, the connections as this instance runs them).
//
// Invariants: nothing is stored; the lines are computed from what the app already has. Editors and Admins get all three
// areas (Plugin, Models, Entities) with the errors' text; the others the Models and Entities lines only, without the text,
// because it can name hosts and files. A read of the lines (and the models' status under it) is kept for 30 seconds,
// one at a time, so a page and its drawers asking together make one read. Diagnostics reuses the bot's last sign-in
// check up to five minutes old; the Configuration page always asks Entra anew. A source or database that can't be read
// gives Problems or fewer lines, never an error status.
package diagnostics
