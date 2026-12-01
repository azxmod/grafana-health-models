package main

import (
	"bytes"
	"encoding/json"
	"slices"
)

const customModelsBase = "/api/plugins/azxmod-healthmodels-app/resources/custom-models"

type obj = map[string]any

func response(desc string, schema any) obj {
	r := obj{"description": desc}
	if schema != nil {
		r["content"] = obj{"application/json": obj{"schema": schema}}
	}
	return r
}

func ref(name string) obj { return obj{"$ref": "#/components/schemas/" + name} }

func errorResponses(codes ...string) obj {
	text := map[string]string{
		"400": "The model doesn't validate: the answer lists every error with its path (the parser's errors, as for a file), or the name is not the model's.",
		"403": "The caller is not a Grafana Admin.",
		"404": "No model of that name was made through the API (a model of the folder is not one).",
		"409": "A stale save: rev is not the revision the model is at, and the body is not what is stored. The answer has the model as it is now and who changed it.",
		"412": "A create-only save (If-None-Match: *) of a name that is stored with another definition: read the model and send its revision as rev to replace it.",
		"423": "The model is provisioned by a file in the models folder: change the file.",
		"503": "Another instance holds the state: try again.",
	}
	out := obj{}
	for _, c := range codes {
		schema := "Error"
		if c == "400" {
			schema = "Invalid"
		}
		if c == "409" {
			schema = "Conflict"
		}
		out[c] = response(text[c], ref(schema))
	}
	return out
}

func merge(a, b obj) obj {
	for k, v := range b {
		a[k] = v
	}
	return a
}

// generateOpenAPI is the OpenAPI 3.1 description of the custom models API. The model is the schema of the model files
// (build), so what an editor checks in a YAML file and what the API accepts are one.
func generateOpenAPI() ([]byte, error) {
	model, err := build()
	if err != nil {
		return nil, err
	}
	model.ID, model.Version = "", ""
	model.Required = slices.DeleteFunc(model.Required, func(s string) bool { return s == "name" })
	model.Description = "A custom health model, in the structure of the model files. In a PUT the name may be left out: it is the one in the path."
	name := obj{"name": "name", "in": "path", "required": true, "description": "The model's name: letters, digits, - and _. The ID of the model is custom/<name>.", "schema": obj{"type": "string"}}
	ifNoneMatch := obj{"name": "If-None-Match", "in": "header", "description": "`*` makes the save create-only: a name that is stored with another definition is 412 and nothing is written (the same definition again is 200). The Models page sends it, so two people adding the same name don't overwrite each other.", "schema": obj{"type": "string", "enum": []string{"*"}}}
	rev := obj{"name": "rev", "in": "query", "description": "The revision the caller read (the ETag of a GET or PUT). A different one is 409 unless the body is what is stored. Without it the last write wins.", "schema": obj{"type": "integer"}}
	etag := obj{"ETag": obj{"description": "The model's revision.", "schema": obj{"type": "string"}}}
	ok := func(desc string) obj {
		r := response(desc, ref("HealthModel"))
		r["headers"] = etag
		return obj{"200": r}
	}
	doc := obj{
		"openapi": "3.1.0",
		"info": obj{
			"title":   "AzX Health Models custom models API",
			"version": "1",
			"description": "Custom health models kept in the plugin's database, by name. Call it through Grafana's plugin resources with a service account " +
				"token whose role is Admin: Authorization: Bearer <token>. The body is the model file's structure as JSON; create and update are the same PUT; " +
				"GET answers the same JSON. A model in the models folder is provisioned: the API refuses to change it (423) and its name for a new model.",
		},
		"servers":  []any{obj{"url": "{grafana}", "variables": obj{"grafana": obj{"default": "http://localhost:3000", "description": "Grafana's address"}}}},
		"security": []any{obj{"bearer": []any{}}},
		"paths": obj{
			customModelsBase: obj{"get": obj{"operationId": "listCustomModels", "summary": "The models of the folder and the API",
				"responses": merge(obj{"200": response("The models.", obj{"type": "object", "properties": obj{"models": obj{"type": "array", "items": ref("Listed")}}})}, errorResponses("403"))}},
			customModelsBase + "/{name}.yaml": obj{
				"get": obj{"operationId": "downloadCustomModel", "summary": "The model as a YAML file",
					"description": "A model made through the API is written from its definition; a model of the folder is its file as it is.", "parameters": []any{name},
					"responses": merge(obj{"200": response("The file.", nil)}, errorResponses("403", "404"))},
			},
			customModelsBase + "/{name}": obj{
				"get": obj{"operationId": "getCustomModel", "summary": "Read a model made through the API", "parameters": []any{name},
					"responses": merge(ok("The model, as the PUT stored it (keys sorted)."), errorResponses("403", "404"))},
				"put": obj{"operationId": "putCustomModel", "summary": "Create or replace a model (the same call)",
					"description": "Validated by the parser of the model files. Idempotent: the same model again writes nothing.", "parameters": []any{name, rev, ifNoneMatch},
					"requestBody": obj{"required": true, "content": obj{"application/json": obj{"schema": ref("HealthModel")},
						"application/yaml": obj{"schema": obj{"type": "string", "description": "The model file's text. The parser reads it as it reads a file, so an error has its line."}}}},
					"responses":   merge(ok("The model as GET answers it."), errorResponses("400", "403", "409", "412", "423", "503"))},
				"delete": obj{"operationId": "deleteCustomModel", "summary": "Delete a model made through the API", "parameters": []any{name, rev},
					"responses": merge(obj{"204": response("Deleted.", nil)}, errorResponses("403", "404", "409", "423", "503"))},
			},
		},
		"components": obj{
			"securitySchemes": obj{"bearer": obj{"type": "http", "scheme": "bearer", "description": "A Grafana service account token (role Admin)."}},
			"schemas": obj{
				"HealthModel": model,
				"Listed": obj{"type": "object", "properties": obj{"name": obj{"type": "string"}, "source": obj{"enum": []string{"folder", "api"}},
					"file": obj{"type": "string"}, "rev": obj{"type": "integer"}, "lastChange": obj{"type": "object"}}},
				"Error":   obj{"type": "object", "properties": obj{"message": obj{"type": "string"}}, "required": []string{"message"}},
				"Invalid": obj{"type": "object", "properties": obj{"message": obj{"type": "string"}, "errors": obj{"type": "array", "items": obj{"type": "string"}}}},
				"Conflict": obj{"type": "object", "properties": obj{"message": obj{"type": "string"}, "conflict": obj{"type": "object", "properties": obj{
					"rev": obj{"type": "integer"}, "lastChange": obj{"type": "object"}, "current": obj{"type": "object"}}}}},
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
