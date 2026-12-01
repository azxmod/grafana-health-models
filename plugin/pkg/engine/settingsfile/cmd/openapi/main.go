// Command openapi writes the OpenAPI 3.1 description of the settings API (plugin/schemas/settings-api-v1.json), from the
// types of the settingsfile package (TeamObject, ModelSettings and their parts) and their vocabulary. Run from plugin/:
// go run ./pkg/engine/settingsfile/cmd/openapi (mage does it before building, check.sh checks it is current).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/invopop/jsonschema"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

func main() {
	out := flag.String("o", "schemas/settings-api-v1.json", "the OpenAPI file")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "openapi:", err)
		os.Exit(1)
	}
}

func run(out string) error {
	data, err := generate()
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(out); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, data, 0o644)
}

type obj = map[string]any

const base = "/api/plugins/azxmod-healthmodels-app/resources/settings"

// schemaOf reflects a type into an inline JSON Schema (the JSON names), with the vocabulary the types can't say.
func schemaOf(v any) (*jsonschema.Schema, error) {
	r := &jsonschema.Reflector{FieldNameTag: "json", DoNotReference: true, ExpandedStruct: true, AllowAdditionalProperties: false}
	s := r.Reflect(v)
	s.Version, s.ID = "", ""
	prop := func(path ...string) *jsonschema.Schema {
		cur := s
		for _, p := range path {
			if p == "[]" {
				cur = cur.Items
				continue
			}
			next, ok := cur.Properties.Get(p)
			if !ok {
				return nil
			}
			cur = next
		}
		return cur
	}
	enum := func(p *jsonschema.Schema, values []string) {
		if p == nil {
			return
		}
		for _, v := range values {
			p.Enum = append(p.Enum, v)
		}
	}
	entities := func(p *jsonschema.Schema) {
		if p == nil {
			return
		}
		desc := p.Description
		*p = jsonschema.Schema{Description: desc, OneOf: []*jsonschema.Schema{
			{Const: "all"},
			{Type: "array", Items: &jsonschema.Schema{Type: "string", MinLength: ptr(uint64(1))}},
		}}
	}
	enum(prop("follows", "[]", "filter"), settingsfile.Filters)
	enum(prop("follows", "[]", "source"), settingsfile.Sources)
	entities(prop("follows", "[]", "entities"))
	enum(prop("mentions", "[]", "chat"), settingsfile.Chats)
	enum(prop("mentions", "[]", "unhealthy"), settingsfile.MentionRules)
	enum(prop("mentions", "[]", "degraded"), settingsfile.MentionRules)
	if p := prop("mentions", "[]", "models", "[]"); p != nil {
		obj := *p
		*p = jsonschema.Schema{OneOf: []*jsonschema.Schema{{Type: "string", MinLength: ptr(uint64(1))}, &obj}}
	}
	enum(prop("source"), settingsfile.Sources)
	enum(prop("alertsSource"), settingsfile.AlertSources)
	enum(prop("teams", "[]", "filter"), settingsfile.Filters)
	entities(prop("teams", "[]", "actsOn"))
	entities(prop("teams", "[]", "follows"))
	if p := prop("workflow"); p != nil {
		p.Description = "The Workflow link itself (a secret, stored sealed). GET never returns it: its workflow is only the link's host and first path segment (absent: none is set). Mark it ignore_changes_to in Terraform."
	}
	return s, nil
}

func ptr[T any](v T) *T { return &v }

func param(in, name, desc string, required bool) obj {
	p := obj{"name": name, "in": in, "description": desc, "schema": obj{"type": "string"}}
	if required || in == "path" {
		p["required"] = true
	}
	return p
}

func response(desc string, schema any) obj {
	r := obj{"description": desc}
	if schema != nil {
		r["content"] = obj{"application/json": obj{"schema": schema}}
	}
	return r
}

func ref(name string) obj { return obj{"$ref": "#/components/schemas/" + name} }

func errors(codes ...string) obj {
	text := map[string]string{
		"400": "The request can't be applied: a name that fits several models (the answer lists them), a team or entity that doesn't exist, a value out of the vocabulary, an unknown key. Nothing is changed.",
		"403": "The caller is not a Grafana Admin.",
		"404": "The team, or the model, doesn't exist (a model no source lists yet is the same), or the API doesn't manage it (GET, DELETE).",
		"423": "The settings file sets a setting the request names: the file wins, change it there.",
		"502": "Grafana's models and teams can't be read.",
		"503": "Another instance holds the state (try again), or a source didn't list its models (add source).",
	}
	out := obj{}
	for _, c := range codes {
		out[c] = response(text[c], ref("Error"))
	}
	return out
}

func merge(a, b obj) obj {
	for k, v := range b {
		a[k] = v
	}
	return a
}

func operations(kind, noun string, schema string, params []any) obj {
	ok := func(desc string) obj { return obj{"200": response(desc, ref(schema))} }
	return obj{
		"get": obj{"operationId": "get" + noun, "summary": "Read the " + kind + "'s settings the API manages",
			"description": "Only the settings the last PUT named, as they are now: a change made on a page shows as a difference. 404 for a " + kind + " the API doesn't manage.",
			"parameters":  params, "responses": merge(ok("The settings."), errors("403", "404", "502"))},
		"put": obj{"operationId": "put" + noun, "summary": "Declare the " + kind + "'s settings (create and update)",
			"description": "Idempotent. The settings named in the body are the ones the API manages for the " + kind + "; a key left out is no longer managed and its value stays; a key with an empty value clears it. The same body again changes nothing.",
			"parameters":  append(slicesOf(params), param("query", "lock", "true: the pages can't change what this call declares (423), like the settings file's. Without it they can; the next PUT sets it again.", false)),
			"requestBody": obj{"required": true, "content": obj{"application/json": obj{"schema": ref(schema)}}},
			"responses":   merge(ok("The settings as GET answers them."), errors("400", "403", "404", "423", "502", "503"))},
		"delete": obj{"operationId": "delete" + noun, "summary": "Stop managing the " + kind,
			"description": "The declaration and its lock go; the values stay and the pages can change them.",
			"parameters":  params, "responses": merge(obj{"204": response("No longer managed.", nil)}, errors("403", "404", "502", "503"))},
	}
}

func slicesOf(p []any) []any { return append([]any{}, p...) }

func generate() ([]byte, error) {
	team, err := schemaOf(&settingsfile.TeamObject{})
	if err != nil {
		return nil, err
	}
	model, err := schemaOf(&settingsfile.ModelSettings{})
	if err != nil {
		return nil, err
	}
	teamItem, err := schemaOf(&settingsfile.TeamListItem{})
	if err != nil {
		return nil, err
	}
	modelItem, err := schemaOf(&settingsfile.ModelListItem{})
	if err != nil {
		return nil, err
	}
	team.Description = "A team's settings. In a PUT, the keys named are managed; workflow is the link itself."
	model.Description = "A model's settings. In a PUT, the keys named are managed; teams are the subscriptions."
	narrow := []any{
		param("query", "tenant", "Narrows a name that fits several models: the tenant's key or the name given to it.", false),
		param("query", "subscription", "Narrows by the Azure subscription ID.", false),
		param("query", "resourceGroup", "Narrows by the Azure resource group.", false),
		param("query", "source", "Narrows by the kind of model: azure or custom.", false),
	}
	teamName := []any{param("path", "name", "The Grafana team's name (case ignored).", true)}
	modelName := append([]any{param("path", "name", "The model's name (case ignored); it must fit exactly one model.", true)}, narrow...)
	doc := obj{
		"openapi": "3.1.0",
		"info": obj{
			"title":   "AzX Health Models settings API",
			"version": "1",
			"description": "Teams' and models' operations settings by name, with the same fields as the settings file. Call it through Grafana's plugin resources " +
				"with a service account token whose role is Admin: Authorization: Bearer <token>. Create and update are the same idempotent PUT; GET answers " +
				"the same JSON; DELETE stops managing and leaves the values.",
		},
		"servers":  []any{obj{"url": "{grafana}", "variables": obj{"grafana": obj{"default": "http://localhost:3000", "description": "Grafana's address"}}}},
		"security": []any{obj{"bearer": []any{}}},
		"paths": obj{
			base + "/teams":         obj{"get": obj{"operationId": "listTeams", "summary": "The teams the API manages", "responses": merge(obj{"200": response("The teams.", obj{"type": "array", "items": ref("TeamListItem")})}, errors("403", "502"))}},
			base + "/teams/{name}":  operations("team", "Team", "TeamObject", teamName),
			base + "/models":        obj{"get": obj{"operationId": "listModels", "summary": "The models the API manages", "responses": merge(obj{"200": response("The models.", obj{"type": "array", "items": ref("ModelListItem")})}, errors("403", "502"))}},
			base + "/models/{name}": operations("model", "Model", "ModelSettings", modelName),
		},
		"components": obj{
			"securitySchemes": obj{"bearer": obj{"type": "http", "scheme": "bearer", "description": "A Grafana service account token (role Admin)."}},
			"schemas": obj{
				"TeamObject": team, "ModelSettings": model, "TeamListItem": teamItem, "ModelListItem": modelItem,
				"Error": obj{"type": "object", "properties": obj{"message": obj{"type": "string"}}, "required": []string{"message"}},
			},
		},
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
