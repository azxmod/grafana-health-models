// Package ids has the IDs of the app's objects in Grafana that more than one of the app's packages names: the app,
// the provisioned datasource, the app's folder and the errors alert rule. A leaf, so that a package needing an ID
// (card for its links) doesn't depend on the one that talks to Grafana (grafana).
//
// Must not import: any package of ours.
package ids
