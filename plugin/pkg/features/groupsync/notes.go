package groupsync

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

// Notes are what Diagnostics says about the sync: a critical line for a team that names a group while the directory
// isn't set up, and each synced team's last result. The results are the instance's that holds the state; another
// replica says only what it can know from the settings.
func (s *Sync) Notes(ctx context.Context) []settingsfile.Note {
	teams := s.groupTeams()
	var out []settingsfile.Note
	for _, id := range slices.SortedFunc(maps.Keys(teams), strings.Compare) {
		name := s.name(ctx, id)
		if name == "" {
			continue // a team Grafana no longer has: its group isn't read
		}
		if !s.Configured || s.Problem != "" {
			what := "The directory isn't set up"
			if s.Problem != "" {
				what = "The directory setting is refused: " + s.Problem
			}
			out = append(out, note("critical", id, name, what+", so the members of the team are not synced from its Entra ID group. Set it on the Configuration page (Directory tab)."))
			continue
		}
		s.mu.Lock()
		res, ok := s.results[id]
		s.mu.Unlock()
		if !ok {
			continue
		}
		if res.Err != "" {
			out = append(out, note("error", id, name, "The members can't be synced from the Entra ID group: "+res.Err))
			continue
		}
		out = append(out, note("info", id, name, "Members synced from the Entra ID group: "+summary(res)))
		if res.Warn != "" {
			out = append(out, note("warning", id, name, res.Warn))
		}
	}
	return out
}

func (s *Sync) name(ctx context.Context, id string) string {
	if s.TeamName == nil {
		return id
	}
	return s.TeamName(ctx, id)
}

// summary is a result in words: what changed and who has no Grafana user yet.
func summary(r Result) string {
	parts := []string{fmt.Sprintf("%d added", r.Added), fmt.Sprintf("%d removed", r.Removed)}
	if r.Kept > 0 {
		parts = append(parts, fmt.Sprintf("%d kept as team admin", r.Kept))
	}
	if r.NotSignedIn > 0 {
		parts = append(parts, fmt.Sprintf("%d not signed in yet", r.NotSignedIn))
	}
	return strings.Join(parts, ", ") + " in the last sync"
}

func note(sev, id, name, what string) settingsfile.Note {
	n := settingsfile.NewNote(sev, "", fmt.Sprintf("Team %q: %s", name, what))
	n.ID = "groupsync-" + id + "-" + sev
	n.Team = name
	return n
}
