// Package grafana is the Grafana HTTP API as the app's managed service account (plugin.json "iam"). It is its own
// package because install and the app both call Grafana: with the client in one of them, the others would
// import it (and its dependencies) for the client alone, and the imports would cycle.
//
// Start here: client.go (New from the request's Grafana config, NewClient for tests; Do, Send, ErrNotFound),
// query.go (QueryFrames: one query on the AzX Health Models datasource through /api/ds/query; a query with a modelId goes to the model's owner), UseRouter (pkg/platform/dsroute decides which datasource a model is read through), intervals.go (the datasource's checkInterval), teams.go (the teams and their members,
// with team admins: teams:read, teams.permissions:read, org.users:read). grafanatest has a fake Grafana for
// the install and app tests.
//
// Must not import: the app's other packages but pkg/engine/ids and pkg/engine/frames.
package grafana
