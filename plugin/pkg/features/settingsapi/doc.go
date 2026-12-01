// Package settingsapi is the documented settings API (docs/reference/settings-api.md, docs/contributing/design/settings-file.md
// stage 3): the teams' and the models' operations settings by name, as app resources a Terraform provider or a script calls
// with a Grafana service account token.
//
//	GET    settings/teams                   GET    settings/models
//	GET    settings/teams/{name}            GET    settings/models/{name}[?tenant=&subscription=&resourceGroup=&source=]
//	PUT    settings/teams/{name}[?lock=true] PUT   settings/models/{name}[?…&lock=true]
//	DELETE settings/teams/{name}            DELETE settings/models/{name}[?…]
//
// The bodies are the settings file's fields (pkg/engine/settingsfile: TeamSettings, ModelSettings), as JSON; the OpenAPI
// description (plugin/schemas/settings-api-v1.json) is generated from the same types (cmd/openapi in that package).
//
// Start here: api.go (API, Routes, the Admin check, body reading), team.go and model.go (PUT, GET, DELETE of each: the
// resolver turns names into IDs, the apply functions of pkg/platform/changes do the change), view.go (the objects GET answers).
//
// Must not import: another feature, pkg/app, pkg/datasource. What it reads and writes comes through the fields of API.
//
// Invariants:
//   - Grafana Admins only (the organization role: a service account with the Admin role included), else 403.
//   - No second write path: a PUT calls ApplyTeam, ApplyModel, ApplyFollow and ApplyOwner under operations.Store.Change with
//     FromAPI set, as the caller's login (lastChange, ownerChange, the audit log). Only the instance that holds the state
//     runs it (the app's writes wrapper). The names resolve as the file's do (settingsfile.Resolve, pkg/platform/namesread):
//     a name must fit exactly one model, else 400 with the models it fits; a team or model that doesn't exist is 404.
//   - PUT is idempotent and declares: the settings the body names are the ones the API manages for the object
//     (Team.API, Model.API; Model.APIRows for the subscriptions); a key left out is no longer managed, its value stays. A key
//     named with an empty value clears the setting. The same body again changes nothing and stamps nothing.
//   - A team's PUT (settings, declaration, follows) is one Change: a refusal leaves everything as it was.
//   - GET answers the declared settings as they are stored now, in the shape of the PUT, so a drift check compares like with
//     like; each key in the form the PUT gave while the value is what that form made (form.go), else its current value; a Workflow link only as its host and first path segment, in workflow (absent: none). 404 for an object the API doesn't manage.
//   - DELETE stops managing: the declaration and its lock go, the values stay and the pages can change them.
//   - The settings file wins: a setting the file manages is refused with 423 (reply.Managed). ?lock=true locks what the PUT
//     declares like the file does: the pages' saves of it are refused with 423 and say it is the API's; the API's own are not.
package settingsapi
