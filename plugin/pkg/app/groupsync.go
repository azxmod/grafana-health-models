package app

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
	"github.com/azxmod/grafana-health-models/pkg/features/groupsync"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

// directoryClient is the Microsoft Graph client of the app's Directory setting (nil: none, with the reason in the second
// result when the setting is refused). While the fake chat channel is on it reads the fake Graph served beside it (under
// /graph/, pkg/engine/directory/graphfake), with no sign-in, whatever the setting says.
func directoryClient(c settings.Connections) (*directory.Client, string) {
	httpc := &http.Client{Timeout: 30 * time.Second}
	if base := fakeGraphBase(); base != "" {
		return &directory.Client{Base: base, HTTP: httpc, Token: func(context.Context) (string, error) { return "fake", nil }}, ""
	}
	if !c.Directory.Configured() {
		return nil, ""
	}
	if c.DirectoryErr != nil {
		return nil, c.DirectoryErr.Error()
	}
	token, err := c.Directory.Token()
	if err != nil {
		return nil, err.Error()
	}
	cl := &directory.Client{HTTP: httpc, Token: token}
	if c.Directory.Auth == directory.AuthManagedIdentity {
		cl.Tenant = c.Directory.TenantID
	}
	return cl, ""
}

// fakeGraphBase is the fake Graph's address when the fake chat channel is on (it is served beside the fake Bot Connector,
// under /graph/v1.0); "" otherwise.
func fakeGraphBase() string {
	fake := os.Getenv(fakeServiceEnv)
	if fake == "" {
		return ""
	}
	u, err := url.Parse(fake)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/graph/v1.0"
}

// groupSync is the sync of the teams' members from their Entra ID groups (pkg/features/groupsync).
func (a *App) groupSync(client *grafana.Client, dir *directory.Client, problem string) *groupsync.Sync {
	d := groupsync.Deps{Ops: a.ops, Configured: dir != nil || problem != "", Problem: problem, TeamName: a.teamName}
	if dir != nil {
		d.Members, d.Exists = dir.Members, dir.Exists
	}
	if client != nil {
		d.Users, d.TeamMembers, d.Add, d.Remove = client.OrgUsers, client.TeamMembers, client.AddTeamMember, client.RemoveTeamMember
	}
	d.Save = func(ctx context.Context, team string, r db.GroupSync) error {
		database, err := a.database.Handle()
		if err != nil {
			return err
		}
		return database.PutGroupSync(ctx, team, r)
	}
	d.Keep = func(ctx context.Context, teams []string) error {
		database, err := a.database.Handle()
		if err != nil {
			return err
		}
		return database.KeepGroupSyncs(ctx, teams)
	}
	return groupsync.New(d)
}
