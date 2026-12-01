package maintenance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The four operations on a window, as functions of the request already read (who, what, when): the handlers in
// resource.go decode the request, call one and answer with its view or its refusal.

const noSuchWindow = "No such maintenance window (ended windows are kept as long as the history, historyRetention)."

// Create schedules a window: the request is validated, saved, then its band is written and the cards it covers
// follow. A band that couldn't be written is a warning on the view, the window is set.
func (s *Windows) Create(ctx context.Context, u *backend.User, req windowRequest, now time.Time) (windowView, *reply.Refusal) {
	if !s.allowedRequest(ctx, u, req.Targets) {
		return windowView{}, reply.Refuse(http.StatusForbidden, noRight)
	}
	by := access.NameOf(u)
	if len(s.n.Records().AllWindows()) >= maxWindows {
		return windowView{}, reply.Refuse(http.StatusBadRequest, "Too many maintenance windows: delete old ones.")
	}
	win, status, msg := s.newWindow(ctx, req, by, now)
	if msg != "" {
		return windowView{}, reply.Refuse(status, msg)
	}
	win = records.Schedule(win, by, now)
	v := viewOf(win, now)
	if err := s.n.Records().PutWindow(win); err != nil {
		return windowView{}, reply.Refuse(http.StatusInternalServerError, "Saving the window failed: "+err.Error())
	}
	// The band comes after the window is saved, so a failed save leaves no annotation behind (a repeating window's band
	// is written by the watcher's step, which also writes the band of each next occurrence)
	if win.Repeat == nil {
		id, err := s.annotate(ctx, win)
		if err != nil {
			log.DefaultLogger.Warn("Writing a maintenance window's annotation failed", "error", err)
			v.Warning = "The window is set, but its band on the timeline couldn't be written: " + err.Error()
		} else if ok, serr := s.n.Records().SetAnnotation(win.ID, id); serr != nil || !ok {
			// Deleted meanwhile (or not saved): the annotation has no window
			win.Annotation = id
			_ = s.unannotate(ctx, win)
		}
	}
	// It may have begun already: the cards it covers show it now (otherwise the watcher does when it begins)
	s.Round(ctx)
	return v, nil
}

// Edit changes a window that hasn't ended: the request is validated like a new window, the window is saved before
// its annotation and the cards follow, and a stale revision or a window that has ended is refused (409) with the
// window as it is now. A running window keeps its start; its edit leaves the redraw and the release of what its
// removed targets held to the watcher step (records.Window.Pending), recorded with the save.
func (s *Windows) Edit(ctx context.Context, u *backend.User, old records.Window, req windowRequest, now time.Time) (windowView, *reply.Refusal) {
	by := access.NameOf(u)
	// A repeating window whose occurrence has ended and is not yet rolled on is edited as the series it is: roll first
	if old.Repeat != nil && old.Series == "" && !now.Before(old.End) {
		s.Round(ctx)
		if rolled, ok := s.n.Records().Window(old.ID); ok {
			old = rolled
		}
	}
	if req.Rev == nil {
		return windowView{}, reply.Refuse(http.StatusBadRequest, "rev is required: the revision of the window you read.")
	}
	next, status, msg := s.newWindow(ctx, req, old.By, now)
	if msg != "" {
		return windowView{}, reply.Refuse(status, msg)
	}
	if old.Active(now) && (old.Repeat == nil) != (next.Repeat == nil) {
		return windowView{}, reply.Refuse(http.StatusBadRequest, "A running window can't change between once and repeating: end it first.")
	}
	if !s.allowedEdit(ctx, u, old, next, now) {
		return windowView{}, reply.Refuse(http.StatusForbidden, noRight)
	}
	next.ID = old.ID
	saved, err := s.n.Records().EditWindow(next, req.Rev, by)
	switch {
	case errors.Is(err, records.ErrNoWindow):
		return windowView{}, reply.Refuse(http.StatusNotFound, noSuchWindow)
	case errors.Is(err, records.ErrWindowTooLong):
		return windowView{}, reply.Refuse(http.StatusBadRequest, "A window can last at most 90 days.")
	case errors.Is(err, records.ErrStaleWindow), errors.Is(err, records.ErrWindowEnded):
		return windowView{}, staleEdit(err, viewOf(saved, now))
	case err != nil:
		return windowView{}, reply.Refuse(http.StatusInternalServerError, "Saving the window failed: "+err.Error())
	}
	v := viewOf(saved, now)
	if err := s.reannotateFully(ctx, saved); err != nil {
		v.Warning = "The window is saved, but its band on the timeline couldn't be updated: " + err.Error()
	}
	s.Round(ctx)
	return v, nil
}

// staleEdit is the 409 of an edit made from a page that read another revision, or of a window that has ended.
func staleEdit(err error, cur windowView) *reply.Refusal {
	msg := "Not saved: the window has ended since you opened it."
	if errors.Is(err, records.ErrStaleWindow) {
		msg = "Not saved: the window was changed since you opened it."
		if cur.LastChange != nil {
			msg = fmt.Sprintf("Not saved: the window was changed by %s since you opened it.", cur.LastChange.By)
		}
		msg += " The form shows what they saved; make your change again."
	}
	return &reply.Refusal{Status: http.StatusConflict, Msg: msg,
		Body: map[string]any{"message": msg, "conflict": map[string]any{"rev": cur.Rev, "lastChange": cur.LastChange, "current": cur}}}
}

// End ends an active window now: one that hasn't begun is deleted instead, one that has ended is refused. The band
// is shortened to now.
func (s *Windows) End(ctx context.Context, u *backend.User, win records.Window, now time.Time) (windowView, *reply.Refusal) {
	if bad := endable(win.Status(now)); bad != nil {
		return windowView{}, bad
	}
	win, ok, err := s.n.Records().EndWindow(win.ID, access.NameOf(u), now)
	if err != nil {
		return windowView{}, reply.Refuse(http.StatusInternalServerError, "Saving failed: "+err.Error())
	}
	if !ok {
		return windowView{}, reply.Refuse(http.StatusConflict, "This window has ended already.")
	}
	var warning string
	if err := s.reannotate(ctx, win); err != nil {
		warning = "The window has ended, but its band on the timeline couldn't be shortened: " + err.Error()
	}
	s.Round(ctx)
	v := viewOf(win, now.Add(time.Second))
	v.Warning = warning
	return v, nil
}

// endable is the refusal of ending a window by its status, or nil for a window that is running.
func endable(status string) *reply.Refusal {
	switch status {
	case "upcoming":
		return reply.Refuse(http.StatusConflict, "This window hasn't begun; delete it instead.")
	case "past":
		return reply.Refuse(http.StatusConflict, "This window has ended already.")
	}
	return nil
}

// Delete removes a window (a running one ends), its band with it.
func (s *Windows) Delete(ctx context.Context, u *backend.User, win records.Window, now time.Time) (windowView, *reply.Refusal) {
	if _, _, err := s.n.Records().DeleteWindow(win.ID, access.NameOf(u), now); err != nil {
		return windowView{}, reply.Refuse(http.StatusInternalServerError, "Saving failed: "+err.Error())
	}
	var warning string
	if err := s.unannotate(ctx, win); err != nil {
		warning = "The window is removed, but its band on the timeline couldn't be: " + err.Error()
	}
	s.Round(ctx)
	return windowView{Window: win.Window, Status: "deleted", Warning: warning}, nil
}
