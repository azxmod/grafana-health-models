package settingsfile

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/namesread"
)

// refresh reads the folder again when rescan has passed, and makes the plan again when the files changed or reresolve
// has passed (the models, the teams and the entities are read for it). It returns the plan and whether the folder is
// readable. One refresh runs at a time (f.rm); everything is read without f.mu, which is taken only to look at the
// state and to swap the result in.
func (f *File) refresh(ctx context.Context) (settingsfile.Plan, bool) {
	f.rm.Lock()
	defer f.rm.Unlock()
	if f.Dir == "" {
		return settingsfile.Plan{}, false
	}
	now := f.now()
	f.mu.Lock()
	reread := f.readAt.IsZero() || now.Sub(f.readAt) >= rescan
	prev := f.read
	f.mu.Unlock()
	if reread {
		loaded, err := settingsfile.ReadDir(f.Dir)
		f.mu.Lock()
		f.readAt, f.readErr, f.read = now, err, loaded
		if err != nil || loaded.Stamp != prev.Stamp || len(loaded.Errors) != len(prev.Errors) {
			f.resolvedAt = time.Time{} // the files changed: make the plan again
		}
		f.mu.Unlock()
	}
	f.mu.Lock()
	readErr, entries, errs := f.readErr, f.read.Entries, len(f.read.Errors)
	resolve := f.resolvedAt.IsZero() || now.Sub(f.resolvedAt) >= reresolve
	f.mu.Unlock()
	if readErr != nil {
		return settingsfile.Plan{}, false
	}
	if resolve {
		in, err := f.inputs(ctx)
		plan := settingsfile.Plan{}
		if err == nil {
			plan = settingsfile.Resolve(entries, in)
		}
		f.mu.Lock()
		if err != nil {
			// A model list or a team list that can't be read keeps the last plan, and nothing is lifted from it
			f.complete, f.teamsComplete = false, false
		} else {
			f.plan, f.resolvedAt = plan, f.now()
			// What the plan lacks is lifted only when the folder has no file with an error (a file with an error says
			// nothing of what it would declare) and nothing declared went unread (a model's entities); a model is also
			// lifted only when its source listed completely (judged)
			f.teamsComplete = errs == 0 && !plan.Transient
			f.complete = errs == 0 && !plan.Transient
		}
		f.mu.Unlock()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.plan, true
}

// inputs are the models and teams the declarations are resolved against.
func (f *File) inputs(ctx context.Context) (settingsfile.Inputs, error) {
	return namesread.Reader{Lists: f.Lists, Teams: f.Teams, Entities: f.Deps.Entities, Tags: f.Deps.Tags}.Inputs(ctx, f.env)
}

// judged are the keys of the managed models the plan doesn't name whose source listed completely, so that the model is
// no longer declared is a fact: only those are lifted (the model list's check, as pkg/features/models prunes). A source
// that answered with nothing, or didn't answer, leaves its models locked. Read before the operations' lock.
func (f *File) judged(ctx context.Context, plan settingsfile.Plan) map[string]bool {
	if f.Lists == nil {
		return nil
	}
	planned := map[string]bool{}
	for id := range plan.Models {
		planned[ids.ModelKey(id)] = true
	}
	var check []string
	for key, m := range f.Ops.Get().Models {
		if (len(m.Managed) > 0 || len(m.ManagedRows) > 0) && !planned[key] {
			check = append(check, key)
		}
	}
	if len(check) == 0 {
		return nil
	}
	fs, err := f.Lists.ModelLists(ctx, map[string]any{"queryType": "modelList", "check": check})
	if err != nil {
		return nil
	}
	list := dsroute.ReadModelList(fs)
	if list.Failed {
		// policy: only the union's marker gives up (a whole datasource failed or listed nothing, so what it would have
		// judged is unknown); a source that failed inside an answering datasource is in the answer's Unjudged
		return nil
	}
	out := map[string]bool{}
	for _, key := range check {
		out[key] = !list.Unjudged(key)
	}
	return out
}

// env reads an environment reference: the plugin's process sees only the keys declared in the app's ini section, as
// GF_PLUGIN_<KEY>.
func (f *File) env(name string) (string, bool) {
	if f.Env != nil {
		return f.Env(name)
	}
	return os.LookupEnv("GF_PLUGIN_" + strings.ToUpper(name))
}
