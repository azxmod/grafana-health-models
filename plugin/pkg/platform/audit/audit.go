package audit

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// Who changed what: every change of a model's or a team's operations records lastChange on its entry (by login, when,
// what; overwritten each time) and logs one Info line. The pages show it under each box. The owner's actions (take,
// release, set) write ownerChange instead, which the Owner box shows; lastChange is for the other boxes.

// Teams reads Grafana's teams and their members; *access.Access is one.
type Teams interface {
	Read(ctx context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error)
}

var _ Teams = (*access.Access)(nil)

// Names are the teams' names as last read. The zero value is ready to use.
type Names struct {
	mu    sync.Mutex
	names map[string]string
}

// Team is the team's name in Grafana. When Grafana's teams can't be read it is the last name read ("team <id>"
// when there never was one), so a failed read doesn't retitle the team's rule.
func (n *Names) Team(ctx context.Context, teams Teams, id string) string {
	read, _, err := teams.Read(ctx)
	n.mu.Lock()
	defer n.mu.Unlock()
	if err == nil {
		if n.names == nil {
			n.names = map[string]string{}
		}
		for _, t := range read {
			n.names[strconv.FormatInt(t.ID, 10)] = t.Name
		}
	}
	if name, ok := n.names[id]; ok {
		return name
	}
	return "team " + id
}

// Auditor is who and when for one request's changes.
type Auditor struct {
	By  string
	Now time.Time
}

// Of is the auditor of a change made by the user now.
func Of(u *backend.User) Auditor {
	by := access.LoginOf(u)
	if by == "" {
		by = "unknown"
	}
	return Auditor{By: by, Now: time.Now()}
}

// LogChange writes the one Info line of a change; kind is "model" or "team".
func LogChange(au Auditor, kind, id, what string) {
	if what != "" {
		log.DefaultLogger.Info("Changed "+kind, "user", au.By, kind, id, "what", what)
	}
}

// JoinWhat is the parts that are there, comma separated.
func JoinWhat(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

// AdminsOf are the logins of the team's admins, sorted.
func AdminsOf(ctx context.Context, teams Teams, id string) []string {
	_, members, err := teams.Read(ctx)
	out := []string{}
	if err != nil {
		return out
	}
	for tid, ms := range members {
		if strconv.FormatInt(tid, 10) != id {
			continue
		}
		for _, m := range ms {
			if m.Admin {
				out = append(out, m.Login)
			}
		}
	}
	slices.Sort(out)
	return out
}
