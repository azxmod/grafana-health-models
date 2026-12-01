package settingsfile

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
)

// createTeams makes the teams a `teams:` entry names that Grafana lacks (Grafana's team API, as the app's service
// account), outside the operations' lock and only while this instance holds the state. It reads Grafana's teams again
// first, so a team made meanwhile (by a person, or by an earlier round the plugin stopped in) is not made twice; when
// every missing team was refused a moment ago it reads nothing. A team that can't be made is a note and is asked again
// after reresolve; the rest of the file applies. A name Grafana says exists (409) is not a failure: the plan is made
// again at once. Teams are never renamed or deleted. It reports whether the teams changed since the plan was made.
func (f *File) createTeams(ctx context.Context, missing []settingsfile.MissingTeam) (bool, []settingsfile.Note) {
	if f.CreateTeam == nil || f.Teams == nil {
		return false, nil
	}
	var notes []settingsfile.Note
	var due []settingsfile.MissingTeam
	for _, m := range missing {
		f.mu.Lock()
		failed, tried := f.createFailed[strings.ToLower(m.Name)]
		f.mu.Unlock()
		if tried && f.now().Sub(failed.at) < reresolve {
			notes = append(notes, failed.note) // refused a moment ago: not asked every rescan
			continue
		}
		due = append(due, m)
	}
	if len(due) == 0 {
		return false, notes
	}
	done, err := f.Ops.Begin()
	if err != nil {
		return false, nil // not the holder: the instance that holds the state makes them
	}
	defer done()
	teams, err := f.Teams(ctx)
	if err != nil {
		// A list that can't be read creates nothing
		return false, append(notes, settingsfile.NewNote("warning", "", "Teams of the settings file are not created: Grafana's teams can't be read: "+err.Error()))
	}
	have := map[string]bool{}
	for _, t := range teams {
		have[strings.ToLower(strings.TrimSpace(t.Name))] = true
	}
	changed := false
	for _, m := range due {
		key := strings.ToLower(m.Name)
		if have[key] {
			changed = true // made meanwhile: plan again
			continue
		}
		if _, err := f.CreateTeam(ctx, m.Name); err != nil {
			if strings.Contains(err.Error(), " 409 ") {
				changed = true // the name exists now: plan again, its settings apply in this round
				continue
			}
			n := settingsfile.NewNote("warning", m.At, fmt.Sprintf("Team %q is not created in Grafana: %v", m.Name, err))
			n.Team = m.Name
			notes = append(notes, n)
			f.mu.Lock()
			if f.createFailed == nil {
				f.createFailed = map[string]createFailure{}
			}
			f.createFailed[key] = createFailure{at: f.now(), note: n}
			f.mu.Unlock()
			log.DefaultLogger.Warn("Creating a team of the settings file failed", "team", m.Name, "error", err)
			continue
		}
		f.mu.Lock()
		delete(f.createFailed, key)
		f.mu.Unlock()
		changed = true
		audit.LogChange(audit.Auditor{By: Actor}, "team", m.Name, "created in Grafana")
	}
	return changed, notes
}

// createFailure is a create Grafana refused: when, and what Diagnostics says until the next try.
type createFailure struct {
	at   time.Time
	note settingsfile.Note
}
