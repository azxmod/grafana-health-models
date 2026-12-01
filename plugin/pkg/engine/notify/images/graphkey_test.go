package images

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// A change of the Image theme setting is a different graph key: the images are drawn again.
func TestGraphKeyFollowsTheImageTheme(t *testing.T) {
	nodes := []graph.GraphNode{{ID: "a", Title: "A", State: "Healthy"}}
	if graphKey("dark", "/m", "a", "", nodes, nil, rows{}) == graphKey("light", "/m", "a", "", nodes, nil, rows{}) {
		t.Error("the same key for two themes")
	}
	if graphKey("both", "/m", "a", "", nodes, nil, rows{}) != graphKey("both", "/m", "a", "", nodes, nil, rows{}) {
		t.Error("the key isn't stable")
	}
}

// A renamed tenant or model is a different graph key: the image is drawn again.
func TestGraphKeyFollowsTheCaption(t *testing.T) {
	nodes := []graph.GraphNode{{ID: "a", Title: "A", State: "Healthy"}}
	if graphKey("dark", "/m", "a", "Shop · Prod", nodes, nil, rows{}) == graphKey("dark", "/m", "a", "Shop · Production", nodes, nil, rows{}) {
		t.Error("the same key for two captions")
	}
}
