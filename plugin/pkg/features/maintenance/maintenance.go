package maintenance

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// Maintenance windows (docs/notifications/maintenance.md; the Maintenance page and the resource in resource.go): planned work
// on a model, or an entity and everything below it. Notifications of what a window covers are held back with the
// mute's mechanism (the core's holds): no new card and no thread replies, the open cards still update and say "In
// maintenance until <end>", and what still fires when the window ends is posted (notify.Notifier.ReleaseHeld). A window
// is not a mute: it belongs to a scope, not to one notification group, so whether a notification is covered is decided
// when it comes (Hold, scope.go) and what it holds back is kept per group in the records, next to the mutes.
//
// An alert above a window is held too while it fails only because of what the windows cover (explainedBy).

// Windows are the notifier's maintenance windows: their scope (Hold, the notifier's WindowScope), their watcher step
// (Round), the annotations and the resource.
type Windows struct {
	n *notify.Notifier
	// may is Options.May
	may func(ctx context.Context, u *backend.User, modelID, entity string) bool
	// grafana is the app's service account (annotations, the graphs); nil: none
	grafana *grafana.Client
	// lists reads the model lists of every datasource (the models' names); nil: none
	lists dsroute.Lister
	// graphs reads a model's graph for the scope; nil: the datasource's (graphOf)
	graphs     graph.GraphReader
	graphsSeen graphCache
	// models lists the models' names by ID for new windows; nil: the datasource's modelList
	models func(context.Context) (map[string]string, error)
}

// Options are what the windows read with.
type Options struct {
	// Grafana is the app's service account; nil: no annotations, and the IDs stand in for the names
	Grafana *grafana.Client
	// Graphs reads a model's graph; nil: the datasource's graph query through Grafana
	Graphs graph.GraphReader
	// Models lists the models' names by ID; nil: the datasources' modelList through Lists
	Models func(context.Context) (map[string]string, error)
	// Lists reads the model lists of every datasource (nil: none)
	Lists dsroute.Lister
	// May is whether u may schedule, end or remove a window on the model or the entity ("": all entities), besides
	// Editors and Admins (pkg/app: the Grafana teams that own the model or the entity); nil: nobody else
	May func(ctx context.Context, u *backend.User, modelID, entity string) bool
}

// New is the maintenance windows of the notifier.
func New(n *notify.Notifier, o Options) *Windows {
	return &Windows{n: n, grafana: o.Grafana, graphs: o.Graphs, models: o.Models, lists: o.Lists, may: o.May}
}

// hold is what keeps a notification back: the window that covers its entity, or the one that explains why it fails
// (via: the failing entities below it, covered by windows), and until when.
type hold struct {
	w       records.Window
	modelID string // the notification's model: the window's target on it names it
	via     []string
	until   time.Time
}

// asMute is the hold as the card shows it: a mute-shaped hold ending with the window.
func (h *hold) asMute() *records.Mute {
	if h == nil {
		return nil
	}
	via := strings.Join(h.via, ", ")
	t, _ := h.w.TargetOf(h.modelID)
	return &records.Mute{Muted: card.Muted{Until: h.until, By: h.w.By, Reason: h.w.Reason, Maintenance: true, Via: via, Name: h.w.Name},
		At: h.w.Start, Model: t.Name()}
}

// Hold is the window holding the notification back at now (notify.WindowScope); nil when none does.
func (s *Windows) Hold(ctx context.Context, p card.Payload, now time.Time) *records.Mute {
	return s.holdOf(ctx, p, now).asMute()
}

// changed redraws the open cards of the window's model (they show or lose the maintenance line, also those above the
// window) and posts what the windows no longer hold back. With Notifications off nothing is posted or redrawn.
func (s *Windows) changed(ctx context.Context, w records.Window) {
	ids := make([]string, len(w.Targets))
	for i, t := range w.Targets {
		ids[i] = t.ModelID
	}
	s.changedModels(ctx, ids)
}

// changedModels is changed for the models: their open cards are redrawn and what no window holds back any more is posted.
func (s *Windows) changedModels(ctx context.Context, modelIDs []string) {
	if s.n.Off() {
		return
	}
	done := map[string]bool{}
	for _, id := range modelIDs {
		for _, g := range s.n.Records().OpenGroupsOf(id) {
			if done[g] {
				continue
			}
			done[g] = true
			if err := s.n.Redraw(ctx, g); err != nil {
				log.DefaultLogger.Warn("Redrawing a card for a maintenance window failed", "error", err)
			}
		}
	}
	s.n.ReleaseHeld(ctx)
}

// Round applies the windows' starts and ends as they come due (the watcher's step, every check, and the resource after
// a change), from the stored windows alone: a window that began redraws the cards it covers, one that ended or was
// deleted redraws them again and releases what it held back. The phase is written after the work, so a window whose
// start or end passed while the plugin was stopped, or whose work a stop interrupted, is applied on the next round;
// the work is the same done twice.
func (s *Windows) Round(ctx context.Context) {
	now := time.Now()
	recs := s.n.Records()
	for _, id := range slices.Sorted(maps.Keys(recs.AllWindows())) {
		w, ok := recs.AllWindows()[id]
		if !ok {
			continue
		}
		// An edit of the running window: the cards of the models it touched are redrawn, what its removed targets held
		// back is released (what its new ones cover is held from the edit on, decided per notification)
		if len(w.Pending) > 0 && !w.Deleted {
			s.changedModels(ctx, w.Pending)
			if err := recs.ClearPending(w.ID, w.Rev); err != nil {
				log.DefaultLogger.Warn("Saving a maintenance window failed", "error", err)
			}
		}
		due := w.Due(now)
		if due != w.Phase || w.Deleted {
			if due != w.Phase {
				s.changed(ctx, w)
			}
			if err := recs.AppliedWindow(w.ID, w.Phase, due); err != nil {
				log.DefaultLogger.Warn("Saving a maintenance window failed", "error", err)
				continue
			}
		}
		if w.Repeat != nil && w.Series == "" && !w.Deleted && due == records.PhaseDone {
			s.roll(ctx, w, now)
		}
	}
	s.bands(ctx)
	s.n.ReleaseHeld(ctx)
}

// roll moves a repeating window whose occurrence has ended and been applied on to its next occurrence: the one that ran
// stays as a past window with its band; one that never began (the plugin was stopped through it) leaves no record, and
// its band is removed. The next occurrence's band is written by bands, which every round runs too, so a stop in between
// loses nothing.
func (s *Windows) roll(ctx context.Context, w records.Window, now time.Time) {
	if _, _, _, err := s.n.Records().RollWindow(w.ID, now); err != nil {
		log.DefaultLogger.Warn("Saving a maintenance window failed", "error", err)
	}
	s.bands(ctx)
}

// bands does the annotation work a roll leaves, from the stored windows alone: the band of an occurrence that left no
// record is removed (Unband), and a repeating window that has no band for its current occurrence gets one.
func (s *Windows) bands(ctx context.Context) {
	recs := s.n.Records()
	now := time.Now()
	for _, id := range slices.Sorted(maps.Keys(recs.AllWindows())) {
		w, ok := recs.AllWindows()[id]
		if !ok || w.Deleted || w.Repeat == nil || w.Series != "" {
			continue
		}
		if w.Unband != 0 {
			old := records.Window{Window: w.Window, Annotation: w.Unband}
			if err := s.unannotate(ctx, old); err != nil {
				log.DefaultLogger.Warn("Removing a maintenance band failed", "error", err)
			} else if err := recs.ClearUnband(w.ID, w.Unband); err != nil {
				log.DefaultLogger.Warn("Saving a maintenance window failed", "error", err)
			}
		}
		if w.Annotation != 0 || s.grafana == nil || !now.Before(w.End) {
			continue
		}
		bandID, err := s.annotate(ctx, w)
		if err != nil {
			log.DefaultLogger.Warn("Writing a maintenance window's annotation failed", "error", err)
			continue
		}
		if ok, serr := recs.SetAnnotation(w.ID, bandID); serr != nil || !ok {
			w.Annotation = bandID
			_ = s.unannotate(ctx, w)
		}
	}
}
