package diagnostics

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// signalError is a signal (or an entity's Resource Health) whose source returned an error instead of a result.
type signalError struct {
	model, entity, label, signal, name, text string
	at                                       time.Time
}

// signalErrorsOf reads the datasource's signalErrors frame.
func signalErrorsOf(fs []frames.Frame) []signalError {
	var out []signalError
	for _, f := range fs {
		if f.Name != "signalErrors" {
			continue
		}
		for i := range f.Cols["Model"] {
			e := signalError{model: f.Str("Model", i), entity: f.Str("Entity", i), label: f.Str("Label", i), signal: f.Str("Signal", i), name: f.Str("Name", i), text: f.Str("Error", i)}
			if ms := int64(f.Number("ReportedAt", i)); ms > 0 {
				e.at = time.UnixMilli(ms)
			}
			out = append(out, e)
		}
	}
	return out
}

// withSignalErrors adds a line per signal that returned an error, whatever its entity's state: the signal can't be
// evaluated, since when it was last evaluated, and (for Editors and Admins) the error. A signal that is also stuck
// Unknown already has its line (unknownLines): that one gets the error's facts instead of a second line.
func (a *API) withSignalErrors(ctx context.Context, run diagRun, lines []diagLine) []diagLine {
	if a.Frames == nil {
		return lines
	}
	fs, err := a.Frames(ctx, "signalErrors")
	if err != nil {
		return lines
	}
	for _, e := range signalErrorsOf(fs) {
		if run.only != "" && !strings.EqualFold(run.only, e.model) {
			continue
		}
		name := modelNameOf(run.rows, e.model)
		why := run.because(e.text)
		stuck := "signal-" + e.model + "-" + e.entity + "-" + e.name
		merged := false
		for i := range lines {
			if lines[i].ID == stuck {
				lines[i].What = fmt.Sprintf("The signal %s of %s can't be evaluated and has no data (Unknown) since {at:datetime}%s", e.signal, e.label, why)
				merged = true
				break
			}
		}
		if merged {
			continue
		}
		l := diagLine{ID: "signal-error-" + e.model + "-" + e.entity + "-" + e.name, Area: areaEntities, Severity: sevWarning, Model: e.model, ModelName: name, Entity: e.label,
			Since: e.at, At: e.at, Link: &diagLink{Kind: "model", ID: e.model, Label: "Open model"},
			What: fmt.Sprintf("The signal %s of %s can't be evaluated%s", e.signal, e.label, why)}
		if !e.at.IsZero() {
			l.What = fmt.Sprintf("The signal %s of %s can't be evaluated (last evaluated {at:datetime})%s", e.signal, e.label, why)
		}
		lines = append(lines, l)
	}
	return lines
}
