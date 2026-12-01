package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

func callLayout(t *testing.T, d *Datasource, method, body string) (int, []byte) {
	t.Helper()
	var status int
	var out []byte
	err := d.CallResource(context.Background(), &backend.CallResourceRequest{Method: method, Path: "layout", Body: []byte(body)},
		backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error {
			status, out = r.Status, r.Body
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	return status, out
}

func TestLayoutResource(t *testing.T) {
	d := ds(core.Env{})
	status, body := callLayout(t, d, "POST", `{"nodes":[{"id":"a","title":"A","state":"Healthy"},{"id":"b","title":"B","state":"Unhealthy"}],
		"edges":[{"source":"a","target":"b"}]}`)
	var got graphlayout.Reply
	if status != 200 || json.Unmarshal(body, &got) != nil || len(got.Nodes) != 2 || len(got.Edges) != 1 {
		t.Fatalf("layout = %d %s; want two cards and one link", status, body)
	}
	// an only child sits straight under its parent: one vertical link
	if a, b := got.Nodes[0], got.Nodes[1]; a.X != b.X || b.Depth != 1 || len(got.Edges[0].Points) != 2 || got.Edges[0].Path == "" {
		t.Errorf("layout = %+v", got)
	}
	if status, body := callLayout(t, d, "POST", `{"nodes":[],"edges":[]}`); status != 200 || string(body) == "" {
		t.Errorf("an empty graph = %d %s", status, body)
	}
	if status, _ := callLayout(t, d, "POST", `not json`); status != 400 {
		t.Errorf("a bad body = %d; want 400", status)
	}
	if status, _ := callLayout(t, d, "GET", ``); status != 404 {
		t.Errorf("GET layout = %d; want 404", status)
	}
	// a graph over the cap answers 413 with the reason
	var big graphlayout.Request
	for i := 0; i <= graphlayout.MaxNodes; i++ {
		big.Nodes = append(big.Nodes, graphlayout.Node{ID: fmt.Sprint(i)})
	}
	raw, _ := json.Marshal(map[string]any{"nodes": big.Nodes, "edges": []any{}})
	if status, body := callLayout(t, d, "POST", string(raw)); status != 413 || !strings.Contains(string(body), "too large to lay out") {
		t.Errorf("a graph of %d entities = %d %s; want 413", len(big.Nodes), status, body)
	}
}
