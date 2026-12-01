package teamsettings

import (
	"context"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

// Prune forgets the teams Grafana no longer has (deleted there), once Grafana's teams could be read: their
// settings go, their subscriptions go, and a model they owned is released (unowned, back
// as No owner; its notifications switch stays). A team that's there keeps its settings, whatever its name. Grafana listing no team at all
// is read as a failed read, not as every team gone.
func (a *API) Prune(ctx context.Context) {
	if ops := a.Ops.Get(); len(ops.Teams) == 0 && len(ops.Models) == 0 {
		return
	}
	there, ok := access.TeamIDs(ctx, a.Access)
	if !ok {
		return
	}
	var gone []string
	held := map[string][]string{} // what each gone team had: its settings, the models it owned or followed
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		seen := map[string]bool{}
		forget := func(id, what string) {
			if there[id] {
				return
			}
			if !seen[id] {
				seen[id] = true
				gone = append(gone, id)
			}
			held[id] = append(held[id], what)
		}
		for id := range cur.Teams {
			if !there[id] {
				delete(cur.Teams, id)
				forget(id, "team settings")
			}
		}
		for key, m := range cur.Models {
			ids := m.SubscribedTeams()
			if m.Owner != "" {
				ids = append(ids, m.Owner)
			}
			owner := m.Owner
			for _, id := range ids {
				if there[id] {
					continue
				}
				if id == owner {
					forget(id, "owner of "+key)
				} else {
					forget(id, "subscribed to "+key)
				}
				m.Model, _ = m.Model.WithoutTeam(id)
			}
			cur.Models[key] = m
		}
		if len(gone) == 0 {
			return cur, operations.ErrNothingChanged
		}
		return cur, nil
	})
	if err == nil {
		var named []string
		for _, id := range gone {
			named = append(named, "team "+id+" ("+strings.Join(held[id], ", ")+")")
		}
		log.DefaultLogger.Info("Forgot the teams Grafana no longer has", "teams", strings.Join(named, "; "))
		// Their mutes and held notifications go too: nobody is left to unmute them
		if a.Notifier != nil {
			if err := a.Notifier.Records().ForgetTeams(gone...); err != nil {
				log.DefaultLogger.Warn("Forgetting the gone teams' mutes failed", "error", err)
			}
		}
		a.Kick()
	}
}
