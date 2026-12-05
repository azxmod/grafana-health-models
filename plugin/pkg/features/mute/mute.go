package mute

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
)

// Muting a commitment from its card (the Mute button, the app's Mute page on the mute resource in resource.go): while
// it lasts, no new card and no thread replies (the alert's and the watcher's) for that commitment, in any channel. Its
// open card still updates in place (state, acknowledged, recovered) and says it's muted. Channel-neutral: the mute
// belongs to the team's notification group, stored next to the cards (records.Records). Grafana's own silences are separate
// (Alerting, for admins).

// Mutes mutes and unmutes the notifier's team groups (card.TeamGroup: each team mutes its own card), and ends the
// mutes that ran out (Round).
type Mutes struct {
	n *notify.Notifier
	// may is whether the user may mute the team's cards (pkg/app access.go: its members and org Admins)
	may Permission
}

// New is the mutes of the notifier, muted by those may allows.
func New(n *notify.Notifier, may Permission) *Mutes { return &Mutes{n: n, may: may} }

// Permission is whether u may mute the cards of the team.
type Permission func(ctx context.Context, u *backend.User, team string) (bool, error)

// EditorsAndAdmins is the Permission of Grafana Editors and Admins (tests).
func EditorsAndAdmins(_ context.Context, u *backend.User, _ string) (bool, error) {
	return access.CanChange(u), nil
}

// Set mutes or (m nil) unmutes a group and redraws its cards, so they show it. A notification held back while it was
// muted that still fires is posted now. With Notifications off the mute is only recorded: the cards show it when
// they're next updated.
func (s *Mutes) Set(ctx context.Context, group string, m *records.Mute) error {
	return s.SetIf(ctx, group, m, nil)
}

// saveError is a mute that couldn't be saved or ended in the records (a stale page is a *records.StaleMute inside it):
// unlike a card that couldn't be redrawn, the group is as it was.
type saveError struct{ err error }

func (e *saveError) Error() string { return "saving: " + e.err.Error() }
func (e *saveError) Unwrap() error { return e.err }

// SetIf is Set unless seen (the start of the mute a page showed, "none" for no mute; nil: not checked) is not the
// mute standing: then nothing changes and the error is a *records.StaleMute. The check and the change are one step.
func (s *Mutes) SetIf(ctx context.Context, group string, m *records.Mute, seen *string) error {
	if m != nil {
		if err := s.n.Records().SetMuteIf(group, *m, seen); err != nil {
			return &saveError{err}
		}
		// The same mute set for each team of an alert is one event
		s.n.EmitGroup(group, alertevents.Muted, fmt.Sprintf("muted|%d", m.At.UnixMilli()), cmp.Or(m.By, "someone"),
			map[string]any{"until": m.Until, "reason": m.Reason})
		if s.n.Off() {
			return nil
		}
		return s.n.Redraw(ctx, group)
	}
	ended, was, err := s.n.Records().EndMuteIf(group, seen)
	if err != nil {
		return &saveError{err}
	}
	if was {
		actor := alertevents.Plugin
		if u := backend.UserFromContext(ctx); u != nil {
			actor = cmp.Or(access.NameOf(u), "someone")
		}
		s.n.EmitGroup(group, alertevents.Unmuted, fmt.Sprintf("unmuted|%d", ended.At.UnixMilli()), actor, map[string]any{"mutedBy": ended.By})
	}
	return s.after(ctx, group)
}

// after finishes an ended mute: its cards are redrawn without it, then it's forgotten, and what it held back that
// still fires is posted (the incident started while muted, and Grafana only repeats it after a day). A stop in between
// leaves the Ended mute, which the watcher finishes on the next start.
func (s *Mutes) after(ctx context.Context, group string) error {
	var err error
	if !s.n.Off() {
		err = s.n.Redraw(ctx, group)
	}
	if ferr := s.n.Records().FinishMute(group); ferr != nil {
		log.DefaultLogger.Warn("Saving the end of a mute failed", "error", ferr)
	}
	s.n.ReleaseHeld(ctx)
	return err
}

// Round ends the timed mutes that ran out and finishes the ended ones (the watcher's step, every check): their cards
// are redrawn and what they held back is posted. It works from the stored mutes alone, so a mute that ran out while
// the plugin was stopped, or one a stop interrupted, is finished on the next round. A mute changed meanwhile (muted
// again from the page) is left alone.
func (s *Mutes) Round(ctx context.Context) {
	now := time.Now()
	// An "until it recovers" mute whose card is closed ends with it, whatever closed it
	orphans := s.n.Records().OrphanMutes(now, s.n.Cooldown())
	for group, m := range s.n.Records().AllMutes() {
		if !m.Ended {
			_, orphaned := orphans[group]
			if m.Active(now) && !orphaned {
				continue
			}
			if _, ok, err := s.n.Records().EndMute(group, &m); err != nil || !ok {
				if err != nil {
					log.DefaultLogger.Warn("Saving the end of a mute failed", "error", err)
				}
				continue
			}
			why := map[string]any{"mutedBy": m.By, "expired": !orphaned}
			if orphaned {
				why["recovered"] = true
			}
			s.n.EmitGroup(group, alertevents.Unmuted, fmt.Sprintf("unmuted|%d", m.At.UnixMilli()), alertevents.Plugin, why)
		}
		if err := s.after(ctx, group); err != nil {
			log.DefaultLogger.Warn("Redrawing a card after its mute ended failed", "error", err)
		}
	}
}
