package grafana

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// QueryFrames runs one query on the AzX Health Models datasource through Grafana's query API, over the last hour,
// and returns its frames.
func (c *Client) QueryFrames(ctx context.Context, query map[string]any) ([]frames.Frame, error) {
	return c.QueryFramesBetween(ctx, query, "now-1h", "now")
}

// QueryFramesBetween is QueryFrames over the time range from, to (Grafana's forms: "now-1h", or epoch milliseconds).
// A query about a model (its "modelId") goes to the model's owning datasource (Route); any other to the provisioned one.
func (c *Client) QueryFramesBetween(ctx context.Context, query map[string]any, from, to string) ([]frames.Frame, error) {
	uid := ids.DatasourceUID
	if id, _ := query["modelId"].(string); id != "" && c.router != nil {
		uid = c.router.Route(ctx, id)
	}
	return c.QueryFramesOn(ctx, uid, query, from, to)
}

// QueryFramesOn is QueryFramesBetween on the datasource with this UID, whatever the query asks about.
func (c *Client) QueryFramesOn(ctx context.Context, uid string, query map[string]any, from, to string) ([]frames.Frame, error) {
	q := map[string]any{"refId": "A", "datasource": map[string]string{"uid": uid}}
	maps.Copy(q, query)
	var out struct {
		Results map[string]struct {
			Error  string `json:"error"`
			Frames []struct {
				Schema struct {
					Name string `json:"name"`
					Meta struct {
						Custom json.RawMessage `json:"custom"`
					} `json:"meta"`
					Fields []struct {
						Name   string            `json:"name"`
						Labels map[string]string `json:"labels"`
					} `json:"fields"`
				} `json:"schema"`
				Data struct {
					Values [][]any `json:"values"`
				} `json:"data"`
			} `json:"frames"`
		} `json:"results"`
	}
	body := map[string]any{"queries": []any{q}, "from": from, "to": to}
	if err := c.Do(ctx, http.MethodPost, "/api/ds/query", body, &out); err != nil {
		return nil, err
	}
	r := out.Results["A"]
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	fs := make([]frames.Frame, len(r.Frames))
	for i, f := range r.Frames {
		fs[i] = frames.Frame{Name: f.Schema.Name, Cols: map[string][]any{}}
		var custom struct {
			Partial  bool     `json:"partial"`
			Unjudged []string `json:"unjudged"`
		}
		_ = json.Unmarshal(f.Schema.Meta.Custom, &custom) // meta.custom is any shape: a frame without the flag is not partial
		fs[i].Partial, fs[i].Unjudged = custom.Partial, custom.Unjudged
		for j, fl := range f.Schema.Fields {
			if len(fl.Labels) > 0 && fs[i].Labels == nil {
				fs[i].Labels = fl.Labels
			}
			if j < len(f.Data.Values) {
				fs[i].Cols[fl.Name] = f.Data.Values[j]
			}
		}
	}
	return fs, nil
}
