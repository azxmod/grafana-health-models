package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// httpGraphs is the tests' graph.Querier: it posts the query as Grafana's query API takes it to a fake server (graphHandler)
// and reads the frames of its answer, as the plugin's Grafana client does.
type httpGraphs struct {
	url    string
	client *http.Client
}

func newHTTPGraphs(url string, client *http.Client) httpGraphs {
	return httpGraphs{url: url, client: client}
}

func (h httpGraphs) QueryFramesBetween(ctx context.Context, query map[string]any, from, to string) ([]frames.Frame, error) {
	q := map[string]any{"refId": "A"}
	maps.Copy(q, query)
	body, _ := json.Marshal(map[string]any{"queries": []any{q}, "from": from, "to": to})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url+"/api/ds/query", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer sa")
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var out struct {
		Results map[string]struct {
			Error  string `json:"error"`
			Frames []struct {
				Schema struct {
					Name   string `json:"name"`
					Fields []struct {
						Name string `json:"name"`
					} `json:"fields"`
				} `json:"schema"`
				Data struct {
					Values [][]any `json:"values"`
				} `json:"data"`
			} `json:"frames"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	r := out.Results["A"]
	if r.Error != "" {
		return nil, fmt.Errorf("%s", r.Error)
	}
	fs := make([]frames.Frame, len(r.Frames))
	for i, f := range r.Frames {
		fs[i] = frames.Frame{Name: f.Schema.Name, Cols: map[string][]any{}}
		for j, fl := range f.Schema.Fields {
			if j < len(f.Data.Values) {
				fs[i].Cols[fl.Name] = f.Data.Values[j]
			}
		}
	}
	return fs, nil
}
