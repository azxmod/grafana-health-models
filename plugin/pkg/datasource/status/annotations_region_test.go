package status

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A region (a maintenance window's note) has an end in the frame; a plain note has none.
func TestAnnotationsFrameRegions(t *testing.T) {
	now := time.Now()
	f := annotationsFrame([]healthmodels.Annotation{
		{Time: now.Add(-time.Hour), TimeEnd: now.Add(time.Hour), Entity: "checkout", Text: "Maintenance: DB upgrade"},
		{Time: now, Entity: "web"},
	})
	if dstest.Col(f, "timeEnd").At(0).(*time.Time) == nil || dstest.Col(f, "timeEnd").At(1).(*time.Time) != nil {
		t.Errorf("timeEnd: %v %v", dstest.Col(f, "timeEnd").At(0), dstest.Col(f, "timeEnd").At(1))
	}
}
