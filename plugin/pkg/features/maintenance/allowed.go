package maintenance

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// noRight is the answer to a caller who may not change what the window covers.
const noRight = "Scheduling or changing maintenance needs the Editor or Admin role in Grafana, or a Grafana team that owns every model and entity the window covers."

// allowedRequest is whether u may schedule a window on the request's targets: Editors and Admins, and whom Options.May
// allows for every model and entity in them.
func (s *Windows) allowedRequest(ctx context.Context, u *backend.User, targets []targetRequest) bool {
	if access.CanChange(u) {
		return true
	}
	for _, t := range targets {
		if !s.mayEach(ctx, u, strings.TrimSpace(t.ModelID), t.Entities) {
			return false
		}
	}
	return len(targets) > 0
}

// allowedWindow is allowedRequest for the targets of a stored window.
func (s *Windows) allowedWindow(ctx context.Context, u *backend.User, targets []hmmaint.Target) bool {
	if access.CanChange(u) {
		return true
	}
	for _, t := range targets {
		names := make([]string, len(t.Entities))
		for i, e := range t.Entities {
			names[i] = e.Name
		}
		if !s.mayEach(ctx, u, t.ModelID, names) {
			return false
		}
	}
	return len(targets) > 0
}

// allowedEdit is whether u may make the edit: Editors and Admins may; the others need the right for the targets the edit
// changes (a model taken out of the window, one put in or changed), and, when it changes anything else (the name, the
// reason, the times), for every target the window has or gets. A model's owner may therefore put their model into a
// window of others (that target is the change) and take it out again. now is the request's.
func (s *Windows) allowedEdit(ctx context.Context, u *backend.User, old, next records.Window, now time.Time) bool {
	if access.CanChange(u) {
		return true
	}
	ms := func(t time.Time) int64 { return t.UnixMilli() }
	same := reflect.DeepEqual(next.Repeat, old.Repeat) && next.Name == old.Name && next.Reason == old.Reason && ms(next.End) == ms(old.End) &&
		(ms(next.Start) == ms(old.Start) || !now.Before(old.Start))
	need := slices.Concat(old.Targets, next.Targets)
	if same {
		need = changedTargets(old.Targets, next.Targets)
		if len(need) == 0 {
			need = old.Targets
		}
	}
	return s.allowedWindow(ctx, u, need)
}

// changedTargets are the targets of either list that the other doesn't have as they are.
func changedTargets(a, b []hmmaint.Target) []hmmaint.Target {
	same := func(x, y hmmaint.Target) bool {
		names := func(t hmmaint.Target) []string {
			out := make([]string, len(t.Entities))
			for i, e := range t.Entities {
				out[i] = e.Name
			}
			slices.Sort(out)
			return out
		}
		return strings.EqualFold(x.ModelID, y.ModelID) && slices.Equal(names(x), names(y))
	}
	var out []hmmaint.Target
	for _, x := range a {
		if !slices.ContainsFunc(b, func(y hmmaint.Target) bool { return same(x, y) }) {
			out = append(out, x)
		}
	}
	for _, y := range b {
		if !slices.ContainsFunc(a, func(x hmmaint.Target) bool { return same(x, y) }) {
			out = append(out, y)
		}
	}
	return out
}

// mayEach is whether Options.May allows u the model (no entities) or each of the entities.
func (s *Windows) mayEach(ctx context.Context, u *backend.User, modelID string, entities []string) bool {
	if s.may == nil || u == nil || modelID == "" {
		return false
	}
	if len(entities) == 0 {
		return s.may(ctx, u, modelID, "")
	}
	for _, e := range entities {
		if !s.may(ctx, u, modelID, strings.TrimSpace(e)) {
			return false
		}
	}
	return true
}

// hasModel is whether the window has a target on the model.
func hasModel(w records.Window, modelID string) bool {
	_, ok := w.TargetOf(modelID)
	return ok
}
