package settingsfile

import (
	"context"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

// Run applies the files every rescan until ctx ends. The app runs it while this instance holds the state; the apply is
// from what is stored plus the files, so a stop between two rounds loses nothing.
func (f *File) Run(ctx context.Context) {
	if f.Dir == "" {
		return
	}
	for {
		f.Apply(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(rescan):
		}
	}
}

// Notes are what Diagnostics says about the files: the files that don't read or validate, what is declared and waits
// for a model, what can't be applied. Any instance can answer: the declarations are read from the files at hand.
func (f *File) Notes(ctx context.Context) []settingsfile.Note {
	if _, ok := f.refresh(ctx); !ok {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.readErr != nil {
			return []settingsfile.Note{settingsfile.NewNote("warning", "", "The settings folder can't be read: "+f.readErr.Error())}
		}
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []settingsfile.Note
	for _, e := range f.read.Errors {
		out = append(out, settingsfile.NewNote("warning", settingsfile.Where{File: e.File, Line: e.Line}.String(), e.Msg+suffix(e)))
	}
	out = append(out, f.plan.Notes...)
	return append(out, f.problems...)
}

// suffix says what a file error costs: a file that doesn't validate applies nothing; a declaration made twice only itself.
func suffix(e settingsfile.Error) string {
	if strings.Contains(e.Msg, "declared more than once") {
		return ""
	}
	return ". Nothing of the file is applied"
}
