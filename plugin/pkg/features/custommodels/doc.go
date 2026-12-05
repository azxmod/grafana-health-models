// Package custommodels is the custom models API (docs/reference/custom-models-api.md): custom health models kept in the
// plugin's database and managed by name, as app resources a Terraform provider or a script calls with a Grafana service
// account token.
//
//	GET    custom-models                 every model and where it is from (folder, api)
//	GET    custom-models/{name}          the model as JSON, in the structure of the YAML files
//	GET    custom-models/{name}.yaml     the model as a YAML file (a folder model: its file as it is; yaml.go)
//	PUT    custom-models/{name}[?rev=]   makes or replaces it; the body is JSON, or YAML with Content-Type application/yaml
//	DELETE custom-models/{name}[?rev=]
//	GET    custom/definitions            what the datasource reads: the stored models (not for people)
//
// Start here: resource.go (the handlers), store.go (the one change and its rules), canon.go (the body made canonical;
// StoredModels and definitions are what the source and the datasource read).
//
// Must not import: another feature, pkg/app, pkg/datasource.
//
// Invariants:
//   - The format's parser is the only validator (custom.ParseStored, which is format.Parse over the indented JSON): a body
//     that doesn't validate is 400 with every error, file, line and path as the parser says them. The cross-model rules
//     A ring of nested models this model would make is refused at the PUT (400, the ring named; Loaded). The same rules are
//     the source's at load (a file added later, a name the folder takes): such a model shows on Diagnostics and the Health
//     models page like a folder file's errors.
//   - A YAML body is read by the parser first, as a file named <name>.yaml (errors have the lines of the text sent), then
//     converted to the same canonical JSON, scalars as the parser sees them (a date stays its text): a model has one stored form
//     whichever way it came. The Models page and the model
//     page's Definition box (src/customModels.ts) use these calls.
//   - A PUT with If-None-Match: * only creates: a name stored with another definition is 412 and nothing is written (the same
//     definition again is 200); the check is inside the one change, so two adds of a name can't both win. The Models page's
//     Add model sends it.
//   - GET {name}.yaml answers the folder's file when a file defines the name (it is the model that is served), else the stored
//     model written as YAML.
//   - Grafana Admins only (the organization role, a service account's included), else 403; the definitions read is for
//     anyone who can use the app, as the evaluated states are.
//   - A model defined by a file in custom_models_dir is provisioned: a PUT of its name answers 423 (a DELETE too, unless a model of that name is stored), and a new
//     model can't take its name. A stored model whose name a file takes later is left out and is an invalid definition;
//     the file wins. The ID is custom/<name> whatever the store, so deleting the file and putting the model, or the
//     other way, keeps links, settings, owners and cards. A file that takes a stored name later doesn't strand it: GET
//     answers the stored copy and DELETE removes it (423 only when nothing is stored).
//   - The models are answered only while the state can be read (Unavailable: the database opening, a read error): GET
//     custom/definitions is then 503, never an empty list, which the source would take for no models and drop them. An app with
//     no database at all answers the known empty list: nothing can be stored, and the folder's models keep serving.
//   - The body is stored canonical (keys sorted, compact, numbers as written): the same model again is the same bytes, so
//     a PUT that changes nothing writes nothing and stamps nothing. The name in the body is the name in the path (absent:
//     it is added).
//   - ?rev= is the revision the caller read (the ETag of a GET or PUT, a conflict's rev); a different one is 409 with the
//     model as it is now and who changed it, unless the body is what is stored. Without it the last write wins.
//   - The documents are the state's kind custommodel (table hm_custom_models), written by the instance that holds the state;
//     a replica reads them from the database like the other kinds, so a model saved on one shows on the other within
//     the state's refresh and the source's rescan.
//   - Every write is audited: lastChange on the document (login, time, what) and one log line.
package custommodels
