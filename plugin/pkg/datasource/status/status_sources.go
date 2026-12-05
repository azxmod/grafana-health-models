package status

import (
	"context"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// modelSources lists the datasource's sources, in order: key (what modelStatus takes as its source; healthmodels.Keyer,
// else the source's place) and name (what the page shows while it reads; healthmodels.SourceName). It reads nothing
// from any source.
func (d *Views) modelSources(context.Context, core.Query, backend.DataQuery) (data.Frames, error) {
	keys := make([]string, len(d.Sources))
	names := make([]string, len(d.Sources))
	for i, src := range d.Sources {
		keys[i] = d.Sources.Key(i)
		names[i] = healthmodels.SourceName(src)
	}
	return data.Frames{data.NewFrame("modelSources", data.NewField("key", nil, keys), data.NewField("name", nil, names))}, nil
}

// sourceReads is the reads of the sources that count them (healthmodels.ReadReporter) in the last hour: a row per source
// and kind with Requests, Slow (a second or more), Failed, Over (answered after ten seconds) and Slowest (ms). It reads
// nothing from any source and holds kinds and counts only (an API and its action, never a resource or an identifier),
// so everyone who can query the datasource may read it.
func (d *Views) sourceReads(context.Context, core.Query, backend.DataQuery) (data.Frames, error) {
	var source, kind []string
	var requests, slow, failed, over, slowest []int64
	for _, src := range d.Sources {
		r, ok := src.(healthmodels.ReadReporter)
		if !ok {
			continue
		}
		for _, s := range r.ReadStats() {
			source, kind = append(source, healthmodels.SourceName(src)), append(kind, s.Kind)
			requests, slow, failed = append(requests, int64(s.Requests)), append(slow, int64(s.Slow)), append(failed, int64(s.Failed))
			over = append(over, int64(s.Over))
			slowest = append(slowest, s.Slowest.Milliseconds())
		}
	}
	var signSource, signProblem []string
	for _, src := range d.Sources {
		if r, ok := src.(healthmodels.SignInReporter); ok {
			if p := r.SignInProblem(); p != "" {
				signSource, signProblem = append(signSource, healthmodels.SourceName(src)), append(signProblem, p)
			}
		}
	}
	signIn := data.NewFrame("sourceSignIn", data.NewField("Source", nil, signSource), data.NewField("Problem", nil, signProblem))
	return data.Frames{signIn, data.NewFrame("sourceReads", data.NewField("Source", nil, source), data.NewField("Kind", nil, kind),
		data.NewField("Requests", nil, requests), data.NewField("Slow", nil, slow), data.NewField("Failed", nil, failed),
		data.NewField("Over", nil, over), data.NewField("Slowest", nil, slowest))}, nil
}
