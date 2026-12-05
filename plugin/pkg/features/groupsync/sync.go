package groupsync

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Run syncs until ctx ends: at start, every 5 minutes, and within a few seconds of a team getting, losing or changing
// its group or of the directory setting. The app runs it while this instance holds the state; the sync is from what is
// stored plus the directory, so a stop between two rounds loses nothing.
func (s *Sync) Run(ctx context.Context) {
	for {
		s.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(rescan):
		}
	}
}

// Tick makes a round when one is due: the interval has passed or the teams' groups changed since the last.
func (s *Sync) Tick(ctx context.Context) {
	fp := s.fingerprint()
	s.mu.Lock()
	since := s.now().Sub(s.last)
	due := fp != s.seen || since >= interval || (s.failed && since >= retry)
	s.mu.Unlock()
	if due {
		s.Round(ctx)
	}
}

// fingerprint is the teams and their groups the sync follows, and whether the directory can be used.
func (s *Sync) fingerprint() string {
	var parts []string
	for id, t := range s.Ops.Get().Teams {
		if t.SyncsGroup() {
			parts = append(parts, id+"="+t.Group)
		}
	}
	slices.Sort(parts)
	return fmt.Sprint(s.Configured, s.Problem, parts)
}

// groupTeams are the teams that are synced, by ID.
func (s *Sync) groupTeams() map[string]string {
	out := map[string]string{}
	for id, t := range s.Ops.Get().Teams {
		if t.SyncsGroup() {
			out[id] = t.Group
		}
	}
	return out
}

// Round syncs every team that names a group once. A team's failure is its result; the others go on.
func (s *Sync) Round(ctx context.Context) {
	fp := s.fingerprint()
	teams := s.groupTeams()
	s.mu.Lock()
	s.seen, s.last, s.failed = fp, s.now(), false
	// A team that no longer names a group is no longer synced: its result goes
	for id := range s.results {
		if _, ok := teams[id]; !ok {
			delete(s.results, id)
		}
	}
	s.mu.Unlock()
	if s.Keep != nil {
		if err := s.Keep(ctx, slices.Sorted(maps.Keys(teams))); err != nil {
			log.DefaultLogger.Warn("Dropping the results of teams that no longer sync failed", "error", err.Error())
		}
	}
	if len(teams) == 0 || s.Members == nil || s.Users == nil {
		return
	}
	var users []grafana.OrgUser
	var usersErr error
	users, usersErr = s.Users(ctx)
	groups := map[string][]directory.Member{}
	groupErrs := map[string]error{}
	for _, id := range slices.SortedFunc(maps.Keys(teams), strings.Compare) {
		group := teams[id]
		res := Result{At: s.now(), Group: group}
		switch {
		case usersErr != nil:
			res.Err = usersErr.Error()
		default:
			if _, ok := groups[group]; !ok && groupErrs[group] == nil {
				groups[group], groupErrs[group] = s.Members(ctx, group)
			}
			if err := groupErrs[group]; err != nil {
				res.Err = err.Error()
			} else if err := s.team(ctx, id, groups[group], users, &res); err != nil {
				res.Err = err.Error()
			}
		}
		if res.Err != "" {
			log.DefaultLogger.Warn("Syncing a team's members from its Entra ID group failed", "team", id, "error", res.Err)
		}
		s.save(ctx, id, res)
		s.mu.Lock()
		s.results[id] = res
		s.failed = s.failed || res.Err != ""
		s.mu.Unlock()
	}
}

// save stores the team's result for the pages; a failure is logged and changes nothing else.
func (s *Sync) save(ctx context.Context, id string, res Result) {
	if s.Save == nil {
		return
	}
	row := db.GroupSync{At: res.At, Group: res.Group, Added: res.Added, Removed: res.Removed, NotSignedIn: res.NotSignedIn,
		Kept: res.KeptLogins, Err: res.Err, Warn: res.Warn}
	if err := s.Save(ctx, id, row); err != nil {
		log.DefaultLogger.Warn("Storing a team's group sync result failed", "team", id, "error", err.Error())
	}
}

// team makes the team's members the group's users that have a Grafana user: it adds the missing, removes the others
// (members only: the team stays). A change that fails ends the team's sync with its error; what was done stays done.
func (s *Sync) team(ctx context.Context, id string, group []directory.Member, users []grafana.OrgUser, res *Result) error {
	teamID, err := strconv.ParseInt(id, 10, 64)
	if err != nil || s.TeamMembers == nil || s.Add == nil || s.Remove == nil {
		return fmt.Errorf("team %s can't be changed", id)
	}
	byEmail, byLogin := map[string]int64{}, map[string]int64{}
	for _, u := range users {
		if e := strings.ToLower(strings.TrimSpace(u.Email)); e != "" {
			byEmail[e] = u.ID
		}
		byLogin[strings.ToLower(strings.TrimSpace(u.Login))] = u.ID
	}
	want := map[int64]bool{}
	for _, m := range group {
		if uid, ok := match(m, byEmail, byLogin); ok {
			want[uid] = true
		} else {
			res.NotSignedIn++
		}
	}
	have, err := s.TeamMembers(ctx, teamID)
	if err != nil {
		return err
	}
	current := map[int64]grafana.TeamMember{}
	for _, m := range have {
		current[m.UserID] = m
	}
	who := audit.Auditor{By: ActorAPI, Now: s.now()}
	if operations.IsManaged(s.Ops.Get().Teams[id].Managed, operations.FieldGroup) {
		who.By = ActorFile
	}
	for _, uid := range slices.Sorted(maps.Keys(want)) {
		if _, ok := current[uid]; ok {
			continue
		}
		if err := s.Add(ctx, teamID, uid); err != nil {
			return err
		}
		res.Added++
		audit.LogChange(who, "team", id, fmt.Sprintf("member %s added from the Entra ID group", label(users, uid)))
	}
	for _, uid := range slices.Sorted(maps.Keys(current)) {
		if want[uid] {
			continue
		}
		if m := current[uid]; m.Admin && s.keepAdmin(ctx, m, res) {
			continue
		}
		if err := s.Remove(ctx, teamID, uid); err != nil {
			return err
		}
		res.Removed++
		audit.LogChange(who, "team", id, fmt.Sprintf("member %s removed: not in the Entra ID group", current[uid].Login))
	}
	return nil
}

// keepAdmin says a team admin who isn't in the group stays: the tenant still has the user. A lookup that fails keeps them
// too and says why in the result: nobody is removed on an error.
func (s *Sync) keepAdmin(ctx context.Context, m grafana.TeamMember, res *Result) bool {
	if s.Exists == nil {
		res.KeptLogins = append(res.KeptLogins, m.Login)
		return true
	}
	found, err := s.Exists(ctx, m.Email, m.Login)
	if err != nil || found {
		res.KeptLogins = append(res.KeptLogins, m.Login)
	}
	switch {
	case err != nil:
		res.Warn = "Team admins that are not in the group are kept: the directory can't be asked whether they still exist: " + err.Error()
		res.Kept++
		return true
	case found:
		res.Kept++
	}
	return found
}

// match finds the Grafana user of a group's user: by email (case ignored), else by login, which is the sign-in name.
func match(m directory.Member, byEmail, byLogin map[string]int64) (int64, bool) {
	if mail := strings.ToLower(strings.TrimSpace(m.Mail)); mail != "" {
		if uid, ok := byEmail[mail]; ok {
			return uid, true
		}
	}
	if upn := strings.ToLower(strings.TrimSpace(m.Login)); upn != "" {
		if uid, ok := byLogin[upn]; ok {
			return uid, true
		}
	}
	return 0, false
}

func label(users []grafana.OrgUser, id int64) string {
	for _, u := range users {
		if u.ID == id {
			return u.Login
		}
	}
	return strconv.FormatInt(id, 10)
}
