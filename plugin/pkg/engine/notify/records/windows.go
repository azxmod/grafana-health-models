package records

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// The maintenance windows and the held notifications as the records keep them (the windows and held sections).
// Scheduling, the scope and the watcher step are the maintenance package's (features/maintenance).

// Window is a maintenance window in the records.
type Window struct {
	maintenance.Window
	// Phase is how far its start and end have been applied (the maintenance package's watcher step), written once the
	// work is done: PhaseNone not yet, PhaseActive (begun: the cards it covers redrawn), PhaseDone (ended: the cards
	// redrawn again and what it held back released). A stop before it's written means the work is done again on the
	// next start.
	Phase string `json:"phase,omitempty"`
	// Deleted: removed from the page; kept until its cards are redrawn without it (then forgotten)
	Deleted bool `json:"deleted,omitempty"`
	// Began is whether the occurrence began while the plugin ran (set when its start is applied, PhaseActive): a repeating
	// window's occurrence that never began leaves no past record
	Began bool `json:"began,omitempty"`
	// Unband is the annotation of an occurrence that left no record when the window rolled on: the watcher removes it,
	// then clears this (a stop between the roll and the removal loses nothing)
	Unband int64 `json:"unband,omitempty"`
	// Annotation is the ID of the Grafana annotation region that shows the window (0: none could be written)
	Annotation int64     `json:"annotation,omitempty"`
	Created    time.Time `json:"created"`
	// Rev is raised by each change a person makes (schedule, edit, end, delete); an edit names the one it read, and a
	// different one is refused (ErrStaleWindow)
	Rev int64 `json:"rev,omitempty"`
	// LastBy, LastAt and LastWhat are the last of those changes
	LastBy   string    `json:"lastBy,omitempty"`
	LastAt   time.Time `json:"lastAt,omitzero"`
	LastWhat string    `json:"lastWhat,omitempty"`
	// Pending are the models whose open cards an edit of the running window left to redraw, and whose alerts to
	// release or hold anew (the maintenance watcher step does it, then ClearPending)
	Pending []string `json:"pending,omitempty"`
}

// touch raises the revision and records who changed the window, and how.
func (w *Window) touch(by, what string, at time.Time) {
	w.Rev++
	w.LastBy, w.LastAt, w.LastWhat = by, at.UTC(), what
}

// Schedule is a new window stamped as scheduled by by (revision 1).
func Schedule(w Window, by string, at time.Time) Window {
	w.Rev = 0
	w.touch(by, "scheduled it", at)
	return w
}

// MaxWindow is the longest a window may last, from its start to its end.
const MaxWindow = 90 * 24 * time.Hour

// The refusals of EditWindow.
var (
	ErrNoWindow    = errors.New("no such maintenance window")
	ErrWindowEnded = errors.New("a window that has ended can't be edited")
	// ErrWindowTooLong: the edited end is more than MaxWindow after the start the window keeps
	ErrWindowTooLong = errors.New("a window can last at most 90 days")
	// ErrStaleWindow: the window was changed since the editor read it (the current one comes with it)
	ErrStaleWindow = errors.New("the maintenance window was changed since it was read")
)

// EditWindow replaces a window's name, end, reason and targets with next's (its ID, creation, annotation and phase
// stay), and, while it hasn't begun, its start; a running window keeps the start it had. It does so if the stored
// window is still at revision rev (nil: not checked). It returns the stored window: the edited one, or, with a refusal,
// the current one. A window that has ended is refused: ErrWindowEnded. An edit of a running window records the models
// of the old and the new targets in Pending, for the watcher to redraw their cards and release or hold their alerts and
// then clear (ClearPending), so a stop after the save loses nothing. An end more than MaxWindow after the start the window
// keeps is refused: ErrWindowTooLong.
func (s *Records) EditWindow(next Window, rev *int64, by string) (Window, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.windows[next.ID]
	if !ok || cur.Deleted {
		return Window{}, ErrNoWindow
	}
	if rev != nil && *rev != cur.Rev {
		return cur, ErrStaleWindow
	}
	now := time.Now()
	if !now.Before(cur.End) || cur.Phase == PhaseDone {
		return cur, ErrWindowEnded
	}
	next.Created, next.Annotation, next.Phase, next.Rev = cur.Created, cur.Annotation, cur.Phase, cur.Rev
	next.Began, next.Unband = cur.Began, cur.Unband
	next.Pending = cur.Pending
	if !now.Before(cur.Start) {
		next.Start = cur.Start
		if cur.Repeat != nil && next.Repeat != nil {
			// the rule changes from the next occurrence on; this one runs as it began
			next.End = cur.End
		}
		for _, t := range slices.Concat(cur.Targets, next.Targets) {
			if !slices.Contains(next.Pending, t.ModelID) {
				next.Pending = append(next.Pending, t.ModelID)
			}
		}
	}
	if next.End.Sub(next.Start) > MaxWindow {
		return cur, ErrWindowTooLong
	}
	next.touch(by, "edited it", now)
	s.windows[next.ID] = next
	s.touch(state.KindWindow, next.ID)
	return next, s.save()
}

// The phases of a window as applied.
const (
	PhaseNone   = ""
	PhaseActive = "active"
	PhaseDone   = "done"
)

// Due is the phase the window should have been applied to at now: done once it ended or was deleted.
func (w Window) Due(now time.Time) string {
	switch {
	case w.Deleted || !now.Before(w.End):
		return PhaseDone
	case w.Active(now):
		return PhaseActive
	}
	return PhaseNone
}

// AllWindows is a copy of the stored windows, ended and deleted ones included (ended ones are dropped after the
// history retention, deleted ones once applied).
func (s *Records) AllWindows() map[string]Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.windows)
}

// Window is the window by ID, unless it was deleted.
func (s *Records) Window(id string) (Window, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	return w, ok && !w.Deleted
}

// PutWindow keeps the window.
func (s *Records) PutWindow(w Window) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.windows[w.ID] = w
	s.touch(state.KindWindow, w.ID)
	return s.save()
}

// AppliedWindow records that the window's phase to has been applied, only if it's still in the phase seen; a deleted
// window applied to its end is forgotten.
func (s *Records) AppliedWindow(id, from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Phase != from {
		return nil
	}
	if w.Deleted && to == PhaseDone {
		delete(s.windows, id)
		s.touch(state.KindWindow, id)
	} else {
		w.Phase = to
		w.Began = w.Began || to == PhaseActive
		s.windows[id] = w
		s.touch(state.KindWindow, id)
	}
	return s.save()
}

// EndWindow ends an active window at the time, only if it is still active; the watcher applies the end.
func (s *Records) EndWindow(id, by string, at time.Time) (Window, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Deleted || !w.Active(at) {
		return Window{}, false, nil
	}
	w.End = at.UTC()
	w.touch(by, "ended it", at)
	s.windows[id] = w
	s.touch(state.KindWindow, id)
	return w, true, s.save()
}

// RollWindow moves the repeating window whose occurrence has ended (and been applied: PhaseDone) on to its next one. The
// occurrence that ran becomes a past window of its own (returned; it keeps the times, targets and annotation, and Series
// names the repeating window), unless it never began while the plugin ran (Began false): then it leaves no record, and its
// annotation is kept in Unband for the watcher to remove. The repeating window keeps its ID, revision and creation, starts
// the next occurrence from the beginning (no phase, no annotation: the watcher writes the band) and skips the ones
// already over. A rule with no more occurrences leaves the window as it is, a past one.
func (s *Records) RollWindow(id string, now time.Time) (series, past Window, rolled bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Deleted || w.Repeat == nil || w.Series != "" || w.Phase != PhaseDone || now.Before(w.End) {
		return Window{}, Window{}, false, nil
	}
	start, end, more := w.Repeat.Next(w.Start, now)
	if !more {
		return Window{}, Window{}, false, nil
	}
	unband := int64(0)
	if w.Began {
		past = w
		past.Series, past.Rev, past.Pending, past.Unband = w.ID, 0, nil, 0
		past.ID = fmt.Sprintf("%s-%d", w.ID, w.Start.Unix())
		s.windows[past.ID] = past
		s.touch(state.KindWindow, past.ID)
	} else {
		unband = w.Annotation
	}
	w.Start, w.End, w.Phase, w.Annotation, w.Pending, w.Began, w.Unband = start, end, PhaseNone, 0, nil, false, unband
	s.windows[id] = w
	s.touch(state.KindWindow, id)
	return w, past, true, s.save()
}

// ClearUnband records that the annotation of an occurrence that left no record is removed.
func (s *Records) ClearUnband(id string, annotation int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Unband != annotation {
		return nil
	}
	w.Unband = 0
	s.windows[id] = w
	s.touch(state.KindWindow, id)
	return s.save()
}

// SetAnnotation records the annotation of a window that still exists.
func (s *Records) SetAnnotation(id string, annotation int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Deleted {
		return false, nil
	}
	w.Annotation = annotation
	s.windows[id] = w
	s.touch(state.KindWindow, id)
	return true, s.save()
}

// DeleteWindow marks the window deleted (it holds nothing from now on), for the watcher to apply and forget.
func (s *Records) DeleteWindow(id, by string, at time.Time) (Window, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Deleted {
		return Window{}, false, nil
	}
	w.Deleted = true
	w.touch(by, "deleted it", at)
	if at.Before(w.End) {
		w.End = at.UTC()
	}
	if at.Before(w.Start) {
		w.Start = w.End
	}
	s.windows[id] = w
	s.touch(state.KindWindow, id)
	return w, true, s.save()
}

// ClearPending records that the work an edit left (Window.Pending) is done, unless the window was edited again since
// rev (its new Pending stays).
func (s *Records) ClearPending(id string, rev int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.windows[id]
	if !ok || w.Rev != rev || len(w.Pending) == 0 {
		return nil
	}
	w.Pending = nil
	s.windows[id] = w
	s.touch(state.KindWindow, id)
	return s.save()
}

// OpenGroupsOf are the groups of the open cards on the model (sorted): a window of the model redraws them.
func (s *Records) OpenGroupsOf(modelID string) []string {
	groups := map[string]bool{}
	for key, c := range s.Open() {
		if c.Payload == nil {
			continue
		}
		if a, _ := c.Payload.Lead(); strings.EqualFold(a.Labels["model_id"], modelID) {
			groups[GroupOfKey(key)] = true
		}
	}
	return slices.Sorted(maps.Keys(groups))
}
