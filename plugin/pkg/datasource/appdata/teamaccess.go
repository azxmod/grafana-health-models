package appdata

import (
	"context"
	"net/http"
	"net/url"
)

// MayAcknowledge asks the app (its resource GET access/acknowledge, as the datasource's managed service account)
// whether the user with that login is a member of a Grafana team that owns the model or one of its entities. The app
// keeps the owners and reads their members.
func MayAcknowledge(ctx context.Context, grafana Endpoint, client *http.Client, login, modelID string) (bool, error) {
	if client == nil || login == "" {
		return false, nil
	}
	var out struct {
		Allowed bool `json:"allowed"`
	}
	err := getJSON{HTTP: client, Grafana: grafana, Path: Resource("access/acknowledge"), Query: url.Values{"login": {login}, "model": {modelID}}, Limit: 1 << 20}.get(ctx, &out)
	return out.Allowed, err
}
