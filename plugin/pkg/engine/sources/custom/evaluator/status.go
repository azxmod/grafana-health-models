package evaluator

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// Status is what the evaluator is doing, for the app's Configuration page (read only).
type Status struct {
	// Dir is the models folder (DirEnv).
	Dir string `json:"dir"`
	// Error is why the folder can't be read, "" when it can.
	Error string `json:"error,omitempty"`
	// Interval is how often the signals without a refreshInterval run (Go duration form, "1m0s").
	Interval string `json:"interval"`
	// LastEvaluation is when the evaluator last went through its signals; absent before the first time.
	LastEvaluation *time.Time `json:"lastEvaluation,omitempty"`
	// Models are the loaded models, by name.
	Models []ModelState `json:"models"`
	// Invalid are the files that didn't load, with their errors.
	Invalid []healthmodels.InvalidDefinition `json:"invalid"`
}

// ModelState is one loaded model: its file, its size and whether every signal has a result yet.
type ModelState struct {
	Name string `json:"name"`
	File string `json:"file"`
	// Source is where the model comes from: "folder" or "api" (made through the API)
	Source   string `json:"source"`
	Entities int    `json:"entities"`
	Signals  int    `json:"signals"`
	Ready    bool   `json:"ready"`
}

// Status is the evaluator's state: the folder, the models and files it loaded, and the last evaluation.
func (e *Evaluator) Status(ctx context.Context) Status {
	st := Status{Dir: custom.Dir(), Models: []ModelState{}}
	e.mu.Lock()
	st.Interval = e.every.String()
	e.mu.Unlock()
	if _, err := e.src.Models(ctx); err != nil {
		st.Error = err.Error()
	}
	st.Invalid = e.src.InvalidDefinitions(ctx)
	if st.Invalid == nil {
		st.Invalid = []healthmodels.InvalidDefinition{}
	}
	loaded := e.src.Loaded(ctx)
	e.mu.Lock()
	if !e.lastStep.IsZero() {
		t := e.lastStep
		st.LastEvaluation = &t
	}
	for _, m := range loaded {
		ms := ModelState{Name: m.Model.Name, File: m.File, Source: "folder", Entities: len(m.Entities)}
		if m.API {
			ms.Source = "api"
		}
		for _, ent := range m.Entities {
			ms.Signals += len(ent.Properties.SignalGroups.AllSignals())
		}
		if em := e.models[m.Model.Name]; em != nil {
			ms.Ready = em.ready
		}
		st.Models = append(st.Models, ms)
	}
	e.mu.Unlock()
	// An instance that doesn't evaluate has the saved states of the one that does, and when they were evaluated
	for i := range st.Models {
		if st.Models[i].Ready {
			continue
		}
		_, at, err := e.savedStates(ctx, st.Models[i].Name)
		st.Models[i].Ready = err == nil
		if err == nil && (st.LastEvaluation == nil || at.After(*st.LastEvaluation)) {
			st.LastEvaluation = &at
		}
	}
	return st
}
