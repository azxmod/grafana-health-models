package settingsfile

// The objects of the settings API (pkg/features/settingsapi, docs/reference/settings-api.md): the file's TeamSettings and
// ModelSettings as JSON, by name in the path. PUT takes them and GET gives them back, with only the settings the API
// declared for the object, so a provider's drift check compares like with like. plugin/schemas/settings-api-v1.json is
// generated from these types (cmd/openapi).

// TeamObject is a team's settings in the API. In a PUT the Workflow link is the link itself (the file names an
// environment variable); GET never returns it: its `workflow` is only the link's host and first path segment, and absent when
// the team has none. The entity names are as the model shows them.
type TeamObject struct {
	TeamSettings
}

// TeamListItem is one team in GET settings/teams.
type TeamListItem struct {
	// Name is the Grafana team's name
	Name string `json:"name"`
	TeamObject
}

// ModelListItem is one model in GET settings/models.
type ModelListItem struct {
	// Name is the model's name
	Name string `json:"name"`
	Narrow
	ModelSettings
}
