package teammembers

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Access is what the handler asks of Grafana's teams (pkg/platform/access; *access.Access is one).
type Access interface {
	Read(ctx context.Context) ([]grafana.Team, map[int64][]grafana.TeamMember, error)
	RolesOf(ctx context.Context, login string) (map[string]access.Role, error)
}

// API serves the members resource. pkg/app fills it and mounts the handler.
type API struct {
	Ops    *operations.Store
	Access Access
	// H is the plugin's database, where the group sync keeps its last result (nil: none)
	H func() (*db.DB, error)
}

// Member is one member of the team.
type Member struct {
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	// Admin: the team admin permission
	Admin bool `json:"admin"`
	// Kept: a team admin who is not in the Entra ID group, left in the team by the sync
	Kept bool `json:"kept,omitempty"`
}

// Sync is the team's sync from an Entra ID group: its group and what the last round did.
type Sync struct {
	Group string `json:"group"`
	// At is when the last round ran (nil: none yet)
	At          *time.Time `json:"at,omitempty"`
	Added       int        `json:"added"`
	Removed     int        `json:"removed"`
	NotSignedIn int        `json:"notSignedIn"`
	// Error is why the last round did nothing, or why its result can't be read
	Error string `json:"error,omitempty"`
	Warn  string `json:"warn,omitempty"`
}

// Reply is GET teams/{id}/members.
type Reply struct {
	// Count is the number of members, always given
	Count int `json:"count"`
	// Hidden: the viewer sees the count only
	Hidden  bool     `json:"hidden,omitempty"`
	Members []Member `json:"members"`
	// Error is why the members couldn't be read
	Error string `json:"error,omitempty"`
	// Sync is set for a team that syncs from a group
	Sync *Sync `json:"sync,omitempty"`
}
