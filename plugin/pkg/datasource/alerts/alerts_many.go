package alerts

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// modelsAtOnce is how many models' alerts are worked out at once: the Azure read behind them is one shared one
// (pkg/engine/sources/azure alertsall.go), what is left is the model's entities and the incident numbers.
const modelsAtOnce = 4

// alertsOfModels is the alerts view of every model in q.ModelIDs in one table (a row's modelId says its model), so a
// page asks once instead of once per model. A model that can't be read is left out and named in a notice; when none
// could be, the query fails with the first reason.
func (d *Views) alertsOfModels(ctx context.Context, q core.Query, dq backend.DataQuery, stale func() []healthmodels.StaleRead) (data.Frames, error) {
	ctx = healthmodels.AsMultiModelRead(ctx)
	ids := slices.Compact(slices.Sorted(slices.Values(slices.DeleteFunc(slices.Clone(q.ModelIDs), func(id string) bool { return strings.TrimSpace(id) == "" }))))
	if len(ids) == 0 {
		return data.Frames{alertsFrameOf(nil, nil)}, nil
	}
	rows := make([][]healthmodels.Alert, len(ids))
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	slot := make(chan struct{}, modelsAtOnce)
	for i, id := range ids {
		wg.Add(1)
		slot <- struct{}{}
		go func() {
			defer func() { <-slot; wg.Done() }()
			one := q
			one.ModelID, one.ModelIDs = id, nil
			rows[i], errs[i] = d.alertRows(ctx, one, dq)
		}()
	}
	wg.Wait()
	var models []string
	var all []healthmodels.Alert
	failed, first := 0, error(nil)
	for i, id := range ids {
		if errs[i] != nil {
			failed++
			first = cmpErr(first, errs[i])
			continue
		}
		for range rows[i] {
			models = append(models, id)
		}
		all = append(all, rows[i]...)
	}
	if failed == len(ids) {
		return nil, first
	}
	f := alertsFrameOf(models, all)
	if failed > 0 {
		core.AddNotice(f, fmt.Sprintf("The alerts of %d of %d models could not be read: %s", failed, len(ids), first))
	}
	core.NoteReads(f, stale())
	return data.Frames{f}, nil
}

func cmpErr(first, err error) error {
	if first == nil {
		return err
	}
	return first
}
