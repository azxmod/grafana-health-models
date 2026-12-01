// Package app is the AzX Health Models app's backend: it wires the app's parts for one app instance (Grafana makes
// a new one when the settings change) and serves its resources.
//
// The layers and the import rules: docs/contributing/design/packages.md (pkg/layering tests them). This package is the top: wiring only.
//
// Start here: app.go (NewApp: the state, the settings, the Grafana client, the notifier, the resources; writes
// and reads, which wait for the state or read it again), operationsapi.go (GET /operations, the notifier's view with team names; the types, the store and the revision checks of the operations are pkg/platform/operations), the install loop (dashboards, library panels and alert
// rules, retried every minute; the dashboards resource's status) is pkg/features/install (Loop), channels.go (the Teams channels: the bot, and the
// teams' Workflow links); the resources of Diagnostics, Connections and the rendering stats are pkg/features/diagnostics.
//
// The handlers of the models (GET and PUT model?id=, POST model/owner?id=, the pruning of gone models, who may schedule
// maintenance) are pkg/features/models those of the resource type catalogs pkg/features/catalogs and those of the teams
// (GET teams, GET and PUT teams/{id}, PUT teams/{id}/follow, POST teams/{id}/test, GET access/acknowledge, GET contact-points, the
// forgetting of deleted Grafana teams) pkg/features/teamsettings, and GET diagnostics, GET connections and GET rendering/stats pkg/features/diagnostics (the lines computed from the models' status, the operations, the connections, the recorder's failures and the database's facts, kept 30 seconds; Editors and Admins get the Plugin and Integrations lines and the errors' text, everyone the Models lines): each has an API with its dependencies, filled in app.go
// (saveFailed is what it hands them, and the teams' ValidChannel goes to models). Each feature mounts its own resources: its Routes(mux, routes.Wrap) says which handlers read and which write, and NewApp passes the reads and writes middleware of this package.
//
// The leaf packages the wiring uses: settings (jsonData and secureJsonData read into the connections, the database
// config, the retentions and the flapping threshold), dbsetup (the plugin's own database: opened in the background and
// shared by the process's instances), reply (SendJSON, the refusals of a save, the 409 of a stale save), audit (who
// changed what, the team names), customeval (the custom models' evaluator, its store in the database and the
// resources custom/states, custom/history, custom/annotations and custom/status the datasource reads), recorder (the
// Azure history copy, its wiring, and GET history/entity: an entity's recorded history).
//
// The parts: operations (the stored operations: models, teams and catalogs with their revisions), models, catalogs, teamsettings and diagnostics (their handlers), ownership (the owner, subscriptions, the rules and the routing), access (who may do what: Grafana's
// roles, teams and team admins), state (the state: operations and records, one active writer), grafana (the
// Grafana API as the app's managed service account), install (dashboards, library panels, alert rules), notify (alert
// notifications to cards, threads, the watcher, Mute, maintenance windows), card (what a card says, and the Adaptive
// Card renderer), teams (the Teams channels), dashboards (the embedded JSON), ids (the IDs of the app's objects in
// Grafana that several of these name), pkg/engine/rendering (the Image rendering setting).
//
// Resources (/api/plugins/azxmod-healthmodels-app/resources/…): GET dashboards, GET operations, GET resource-types, GET resource-types/{name}.yaml (?changes=1), PUT, DELETE and POST
// upload (?preview=1) resource-types/{name} (Admins), POST notify (an org Admin or the app's own service account only, which the contact point the app makes signs in as),
// GET notifications, GET and POST mute, GET teams, GET and PUT teams/{id}, GET and PUT model?id= (a model's settings
// and subscriptions), POST model/owner?id=, GET access/acknowledge (the datasource's service account only), GET
// and POST maintenance, POST maintenance/{id}/end, PUT and DELETE maintenance/{id}, GET custom/states, custom/history and
// custom/status (the Configuration page's read-only view).
//
// Invariants: Grafana creates the instance on the app's first request (the frontend, preload: true, calls the
// dashboards resource on every page load, and the datasource reads GET operations every minute). The instance waits
// for the state's lock in the background; only once it holds it does it install, watch, evaluate, and serve the
// resources that may write (others wait up to 20 s, then 503). Dispose lets the lock go once the work begun has
// ended. The app calls Grafana at its root URL, or at the grafanaUrl setting. Settings come
// from jsonData and their secrets from secureJsonData (the Teams bot's secret and app ID and tenant, the state encryption key,
// the images storage account, container and key; rendering, the custom models' interval); with
// jsonData.managed provisioning owns them and the Configuration page shows them read-only. Operations come from
// the state, a document per model, team and catalog, each with a revision that the pages send back: a save names
// what it changes (a setting, a subscription row, a catalog row) and is refused with 409, carrying the current
// reply and who changed it (pkg/platform/reply), only when that part changed since the page read it (the catalogs through resource-types/{name}, Admins only; the team settings only through PUT teams/{id}, by the
// team's admins and org Admins, never read back with their Workflow links, which are sealed in the file with the state encryption key (pkg/platform/seal; workflowState says plain or unreadable); a model's owner and subscriptions only
// through PUT model and POST model/owner). A model posts unless its notifications are switched off, owner or not. A POST needs a JSON (or YAML) body, else
// 415 (csrf.go); the form resources (mute, resolve, handle, acknowledge) need the header X-Grafana-Org-Id. The backend decides
// who may change what (pkg/platform/access); the frontend only hides it. What depends on the host stays in the ini section
// (GF_PLUGIN_<KEY>): the state, the custom models folder, and the dev and test switches. Single organization
// only.
package app
