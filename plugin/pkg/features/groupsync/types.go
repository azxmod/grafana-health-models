package groupsync

import (
	"context"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// The actors of the sync's changes in the audit log: the team's group is declared by the settings file or the settings
// API, and the sync carries that declaration out as the one that declared it.
const (
	ActorFile = "settings file"
	ActorAPI  = "settings API"
)

const (
	// interval is how often the members are read again
	interval = 5 * time.Minute
	// rescan is how often the declarations are looked at, so a change starts a sync within seconds
	rescan = 10 * time.Second
	// retry is how soon a round with a failed team is made again
	retry = time.Minute
)

// Deps is what the sync reads and writes through; pkg/app fills it.
type Deps struct {
	Ops *operations.Store
	// Configured says the app's Directory setting names a way to sign in; Problem is why it can't be used ("": it can)
	Configured bool
	Problem    string
	// Members reads a group's users from Microsoft Graph (nil: no directory)
	Members func(ctx context.Context, group string) ([]directory.Member, error)
	// Users are Grafana's users, TeamMembers a team's, Add and Remove change them (nil: no service account)
	Users       func(ctx context.Context) ([]grafana.OrgUser, error)
	TeamMembers func(ctx context.Context, team int64) ([]grafana.TeamMember, error)
	Add, Remove func(ctx context.Context, team, user int64) error
	// Exists says whether the directory tenant has a user with that mail or sign-in name (User.Read.All): a team admin
	// who isn't in the group is kept while it does; an error keeps them too
	Exists func(ctx context.Context, mail, login string) (bool, error)
	// TeamName is the team's name in Grafana ("": gone)
	TeamName func(ctx context.Context, id string) string
	// Save stores a team's result and Keep drops the results of the teams not listed, so the pages (and any replica)
	// read the last sync from the database (nil: none stored)
	Save func(ctx context.Context, team string, r db.GroupSync) error
	Keep func(ctx context.Context, teams []string) error
	// Now is the time of a result (nil: now)
	Now func() time.Time
}

// Result is what a team's last sync did.
type Result struct {
	At                                time.Time
	Group                             string
	Added, Removed, NotSignedIn, Kept int
	// Err is why it did nothing: Graph's or Grafana's answer
	Err string
	// KeptLogins are the logins of the team admins kept although they are not in the group
	KeptLogins []string
	// Warn is why team admins were kept that the sync would otherwise have removed: the lookup of the tenant's users
	// failed (a missing User.Read.All)
	Warn string
}

// Sync keeps the members of the teams that name an Entra ID group the group's users.
type Sync struct {
	Deps

	mu      sync.Mutex
	results map[string]Result
	// seen is what the last round synced (the teams and their groups), to start a round when it changes
	seen   string
	last   time.Time
	failed bool
}

// New is the sync for the dependencies.
func New(d Deps) *Sync { return &Sync{Deps: d, results: map[string]Result{}} }

func (s *Sync) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
