package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// layoutTimeout is how long a layout may take.
const layoutTimeout = 10 * time.Second

// layout serves POST layout: the graph's entities and links in, the graph panel's layout out (graphlayout.Answer: the
// cards' places, the links' routes and paths, the graph's size). It reads nothing from a source, so the panel asks again
// only when the graph changes, never for a resize, a focus or a zoom. A graph over graphlayout.MaxNodes entities or
// MaxEdges links answers 413 with the reason; a layout that takes over layoutTimeout, or whose request is canceled, stops.
func (d *Datasource) layout(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	var in graphlayout.Request
	if err := json.Unmarshal(req.Body, &in); err != nil {
		return sendText(sender, http.StatusBadRequest, "invalid layout request")
	}
	ctx, cancel := context.WithTimeout(ctx, layoutTimeout)
	defer cancel()
	reply, err := graphlayout.Answer(ctx, in)
	switch {
	case errors.Is(err, graphlayout.ErrTooLarge):
		return sendText(sender, http.StatusRequestEntityTooLarge, err.Error())
	case err != nil:
		return sendText(sender, http.StatusServiceUnavailable, "the layout was stopped: "+err.Error())
	}
	body, _ := json.Marshal(reply)
	return sender.Send(&backend.CallResourceResponse{Status: http.StatusOK,
		Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: body})
}
