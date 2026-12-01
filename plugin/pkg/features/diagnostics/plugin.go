package diagnostics

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/rendering"
)

// The Plugin lines of Diagnostics: for Editors and Admins, because they carry connection errors.

func (a *API) pluginLines(ctx context.Context, rows []statusRow) []diagLine {
	var out []diagLine
	add := func(l diagLine) { l.Area = areaPlugin; out = append(out, l) }
	conn := &diagLink{Kind: "settings", ID: "database", Label: "Open Database"}
	if why := a.State.Lost(); why != "" {
		add(diagLine{ID: "state-lost", Severity: sevError, What: "This instance lost the state (" + why + ") and waits for it; it doesn't post or save", Link: conn})
	}
	if why := a.State.ReadError(); why != "" && !a.State.Holding() {
		add(diagLine{ID: "no-database", Severity: sevCritical, What: "No database: " + why + ". Nothing is posted or saved until the plugin has one", Link: conn})
	}
	if a.Database != nil && a.Database.Configured() {
		if c := a.Database.Check(ctx); !c.OK && !c.Opening {
			add(diagLine{ID: "database", Severity: sevError, What: fmt.Sprintf("The database (%s, %s) is not reachable: %s", c.Engine, c.Where, cmp.Or(c.Message, "no answer")), Link: conn})
		}
	}
	if a.Router != nil {
		for _, p := range a.Router.Problems(ctx) {
			add(diagLine{ID: "datasource-" + p.Datasource.UID, Severity: sevWarning,
				What: fmt.Sprintf("Datasource %s %s: while it does, the settings of models that are gone are not cleaned up, and a model only it lists can't be told from an unknown one",
					p.Datasource.Name, notify.Clip(p.Reason, 300))})
		}
	}
	if a.Failing != nil {
		fails := a.Failing()
		for _, id := range slices.Sorted(maps.Keys(fails)) {
			f := fails[id]
			if f.List {
				add(diagLine{ID: "listing", Severity: sevError, Since: f.Since, Count: f.Rounds,
					What: fmt.Sprintf("The models can't be listed from their source (%d time(s) in a row), so none is read and their states turn Unknown: %s",
						f.Rounds, notify.Clip(f.Error, 300))})
				continue
			}
			if f.Read {
				continue // on the model's own lines (modelLines)
			}
			add(diagLine{ID: "recording-" + id, Severity: sevWarning, Model: id, ModelName: modelNameOf(rows, id),
				What:  fmt.Sprintf("Copying the history failed %d time(s) in a row: %s", f.Rounds, notify.Clip(f.Error, 300)),
				Since: f.Since, Count: f.Rounds, Link: &diagLink{Kind: "model", ID: id, Label: "Open model"}})
		}
	}
	if d, err := a.dbHandle(); err == nil && a.Retention > 0 {
		if oldest, ok, err := d.OldestHistory(ctx); err == nil && ok && time.Since(oldest) > a.Retention+48*time.Hour {
			add(diagLine{ID: "history-retention", Severity: sevWarning, Since: oldest,
				What: fmt.Sprintf("The history goes back %d days, past its retention of %d days: it isn't pruned",
					int(time.Since(oldest).Hours()/24), int(a.Retention.Hours()/24))})
		}
	}
	out = append(out, a.readLines(ctx)...)
	if a.SettingsNotes != nil {
		for _, n := range a.SettingsNotes(ctx) {
			l := diagLine{ID: n.ID, Severity: n.Severity, What: n.What, Where: n.Where, Model: n.ModelID, ModelName: n.Model}
			if n.ModelID != "" {
				l.Link = &diagLink{Kind: "model", ID: n.ModelID, Label: "Open model"}
			}
			add(l)
		}
	}
	return out
}

func (a *API) integrationLines(ctx context.Context) []diagLine {
	var out []diagLine
	add := func(l diagLine) { l.Area = areaPlugin; out = append(out, l) }
	teamsTab := &diagLink{Kind: "settings", ID: "teams", Label: "Open Teams"}
	imagesTab := &diagLink{Kind: "settings", ID: "images", Label: "Open Images"}
	// The sign-in is the Configuration page's last check when it is recent: reading the page doesn't ask Entra each time
	if bot := a.botSignIn(ctx, botCheckAge); bot != nil && !bot.OK {
		add(diagLine{ID: "bot-signin", Severity: sevError, What: "The Teams bot can't sign in: " + bot.Message, Link: teamsTab})
	}
	if a.Conn.ImagesErr != nil {
		add(diagLine{ID: "images-setting", Severity: sevWarning, What: "An images setting is not valid: " + a.Conn.ImagesErr.Error(), Link: imagesTab})
	}
	if a.Conn.StateKeyErr != nil {
		add(diagLine{ID: "state-key", Severity: sevError, What: "The state encryption key is not usable: " + a.Conn.StateKeyErr.Error(), Link: teamsTab})
	}
	if a.Conn.GrafanaURLErr != nil {
		add(diagLine{ID: "grafana-url", Severity: sevError, What: "The Grafana address setting is refused: " + a.Conn.GrafanaURLErr.Error(), Link: &diagLink{Kind: "settings", ID: "advanced", Label: "Open Advanced"}})
	}
	if a.Rendering {
		failed, total := 0, 0
		var last rendering.Record
		for _, r := range rendering.Stats().Recent { // newest first
			if time.Since(r.At) > time.Hour {
				break
			}
			total++
			if r.Outcome != rendering.OutcomeOK && r.Outcome != rendering.OutcomeCanceled {
				failed++
				if last.At.IsZero() {
					last = r
				}
			}
		}
		if failed > 0 {
			add(diagLine{ID: "images", Severity: sevWarning, Count: failed, Since: last.At,
				What: fmt.Sprintf("%d of %d graph images in the last hour failed; the last: %s %s", failed, total, last.Outcome, notify.Clip(last.Error, 200)),
				Link: imagesTab})
		}
	}
	// A team that mentions tags but posts through a Workflow link (which can't mention) or has no channel for the bot
	ops := a.Ops.Get()
	for _, id := range slices.Sorted(maps.Keys(ops.Teams)) {
		if t := ops.Teams[id]; len(t.Mentions) > 0 && (t.Workflow != "" || t.Channel == "") {
			add(diagLine{ID: "mentions-channel-" + id, Severity: sevWarning,
				What: fmt.Sprintf("%s mentions Teams tags, but they need the bot in a standard channel: its cards go through a Workflow link or it has no channel", a.TeamName(ctx, id)),
				Link: &diagLink{Kind: "team", ID: id, Label: "Open team"}})
		}
	}
	if a.Deliveries != nil {
		all := a.Deliveries()
		for _, id := range slices.Sorted(maps.Keys(all)) {
			for _, kind := range slices.Sorted(maps.Keys(all[id])) {
				if d := all[id][kind]; d.OK && d.ImageWarning != "" {
					add(diagLine{ID: "image-" + id + "-" + kind, Severity: sevWarning, Since: d.At,
						What: fmt.Sprintf("The last card to %s's %s went without its graph image: %s", a.TeamName(ctx, id), kind, notify.Clip(d.ImageWarning, 300)),
						Link: &diagLink{Kind: "team", ID: id, Label: "Open team"}})
				}
				if d := all[id][kind]; d.OK && d.Warning != "" {
					add(diagLine{ID: "mentions-" + id + "-" + kind, Severity: sevWarning, Since: d.At,
						What: fmt.Sprintf("The last card to %s's %s went without its mentions: %s", a.TeamName(ctx, id), kind, notify.Clip(d.Warning, 300)),
						Link: &diagLink{Kind: "team", ID: id, Label: "Open team"}})
				} else if !d.OK {
					add(diagLine{ID: "delivery-" + id + "-" + kind, Severity: sevWarning, Since: d.At,
						What: fmt.Sprintf("The last card to %s's %s was not delivered: %s", a.TeamName(ctx, id), kind, notify.Clip(cmp.Or(d.Error, "no reason given"), 300)),
						Link: &diagLink{Kind: "team", ID: id, Label: "Open team"}})
				}
			}
		}
	}
	return out
}
