package teamsettings

import (
	"context"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// membersTTL is how long a team's member addresses are kept: a member added today gets the next email within a
// minute, and a burst of notifications reads Grafana once.
const membersTTL = time.Minute

// emailOn is whether the plugin can send email (HasEmail; none set: no).
func (a *API) emailOn() bool { return a.HasEmail != nil && a.HasEmail() }

// MembersReachable is whether a member of the team has an email address to send to, for whether the team has an email
// destination at all (operations.Store.MembersReach). A members read that failed says yes, and logs it: a Grafana
// that can't answer for a minute doesn't take the team's destination away.
func (a *API) MembersReachable(team string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	emails, err := a.MemberEmails(ctx, team)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(emails, usable)
}

// usable is whether an address can be sent to.
func usable(address string) bool {
	_, err := mail.ParseAddress(strings.TrimSpace(address))
	return err == nil
}

// reachable is whether any of the members has an address to send to.
func reachable(members []grafana.TeamMember) bool {
	return slices.ContainsFunc(members, func(m grafana.TeamMember) bool { return usable(m.Email) })
}

// memberAddresses is what one read of a team's members gave.
type memberAddresses struct {
	emails []string
	err    error
	at     time.Time
}

// memberCache keeps the addresses by team for membersTTL; a failed read is kept as the error for as long, so a
// Grafana that can't answer isn't asked again for every email.
type memberCache struct {
	mu sync.Mutex
	by map[string]memberAddresses
}

// MemberEmails are the Grafana email addresses of a team's members, for the email channel (Channel.Members): none
// when the team has turned Email the members off or has no settings. A failed read is logged and returned: the
// channel still sends to the listed addresses, and fails only when there are none. A Following copy's team part is the team it was made for.
func (a *API) MemberEmails(ctx context.Context, team string) ([]string, error) {
	if id, copied := card.FollowOf(team); copied {
		team = id
	}
	// A team that was never saved is the default one: it emails its members
	if t := a.Ops.Get().Teams[team]; !t.MembersEmailed() || a.Grafana == nil {
		return nil, nil
	}
	return a.members.read(team, time.Now(), func() ([]string, error) {
		id, err := strconv.ParseInt(team, 10, 64)
		if err != nil {
			return nil, nil
		}
		rows, err := a.Grafana.TeamMembers(ctx, id)
		if err != nil {
			log.DefaultLogger.Warn("Can't read the team's members: its emails go to the listed addresses only", "team", team, "error", err)
		}
		var emails []string
		for _, m := range rows {
			if m.Email != "" {
				emails = append(emails, m.Email)
			}
		}
		return emails, err
	})
}

// read is the team's addresses: the cached ones while they are less than membersTTL old, else what fetch reads now
// (an error is cached too).
func (c *memberCache) read(team string, now time.Time, fetch func() ([]string, error)) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.by[team]; ok && now.Sub(v.at) < membersTTL {
		return v.emails, v.err
	}
	emails, err := fetch()
	if c.by == nil {
		c.by = map[string]memberAddresses{}
	}
	c.by[team] = memberAddresses{emails, err, now}
	return emails, err
}
