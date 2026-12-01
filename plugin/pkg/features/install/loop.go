package install

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Status is what the last dashboard and library panel install did, for the app's settings page. State and Error are the
// dashboards'; the library panels are retried on their own and don't hold up the alert rules.
type Status struct {
	State         string         `json:"state"` // pending, ok, error
	Error         string         `json:"error,omitempty"`
	Folder        string         `json:"folder"`
	Dashboards    []Dashboard    `json:"dashboards,omitempty"`
	LibraryPanels []LibraryPanel `json:"libraryPanels,omitempty"`
	// LibraryPanelsURL is the folder's Library panels tab
	LibraryPanelsURL   string     `json:"libraryPanelsUrl,omitempty"`
	LibraryPanelsError string     `json:"libraryPanelsError,omitempty"`
	At                 *time.Time `json:"at,omitempty"`
}

// FollowEvery is how often the loop reads the datasources' intervals and the teams' contact points.
const FollowEvery = time.Minute

// retryEvery is how often a failed dashboard install is retried (Grafana may still be starting).
const retryEvery = time.Minute

// Notifier is what the loop tells the notifier.
type Notifier interface {
	// EndReadErrorsOfGoneDatasources closes the "can't read" cards of the datasources not in the list
	EndReadErrorsOfGoneDatasources(ctx context.Context, uids []string) error
	// SetCheck is how often the watcher looks at the open cards: the slowest rule's interval
	SetCheck(d time.Duration)
}

// Loop installs the dashboards (retrying until it worked), then keeps the alert rules on the datasources' intervals: it
// reads them every FollowEvery and rewrites the rules when they, the datasources or the teams with a contact point
// changed. The library panels don't hold up the rules: they're retried on the same ticks until they're in. The loop
// runs while the instance holds the state (one active writer); everything that must survive a stop is read again each
// round from Grafana and the stored operations, and nothing is kept in memory but what was applied last.
type Loop struct {
	Client *grafana.Client
	// Datasources lists the datasources of the type, in the route's order (the provisioned one first); nil: the
	// provisioned one only
	Datasources func(ctx context.Context) ([]dsroute.Datasource, error)
	// Teams are the teams with a contact point, which each get an enriched rule
	Teams    func(ctx context.Context) []EnrichedTeam
	Notifier Notifier
	// Round runs first in each round (the webhook's contact point is made before it): the work that follows the same
	// ticks, such as forgetting what Grafana no longer has
	Round func(ctx context.Context)
	// Kick wakes the loop before the next tick (the operations changed)
	Kick <-chan struct{}

	mu           sync.Mutex
	status       Status
	webhookLogin string
}

// NewLoop is a loop whose status says the install is pending.
func NewLoop() *Loop { return &Loop{status: Status{State: "pending", Folder: ids.FolderTitle}} }

// Status is what the install did so far.
func (l *Loop) Status() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

// SetStatus replaces the status (the instance could not start its install).
func (l *Loop) SetStatus(s Status) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.status = s
}

// Run is the loop; it returns when ctx ends.
func (l *Loop) Run(ctx context.Context) {
	for {
		dashboards, err := Dashboards(ctx, l.Client)
		now := time.Now()
		if err == nil {
			l.SetStatus(Status{State: "ok", Folder: ids.FolderTitle, Dashboards: dashboards, At: &now})
			log.DefaultLogger.Info("App dashboards installed", "dashboards", dashboards)
			break
		}
		l.SetStatus(Status{State: "error", Folder: ids.FolderTitle, Dashboards: dashboards, Error: err.Error(), At: &now})
		log.DefaultLogger.Error("Installing the app's dashboards failed; retrying", "error", err, "retryIn", retryEvery)
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryEvery):
		}
	}
	panelsDone, folderDone := false, false
	applied := false
	var appliedDS []Datasource
	var appliedTeams []EnrichedTeam
	for {
		l.syncWebhook(ctx)
		if l.Round != nil {
			l.Round(ctx)
		}
		if !panelsDone {
			panelsDone = l.syncLibraryPanels(ctx)
		}
		// The rule sets follow the datasources of the type, as Grafana lists them each round: a stop in between is
		// finished by the next round (a list that can't be read leaves the rules as they are)
		datasources, err := l.RuleDatasources(ctx, appliedDS)
		teams := l.Teams(ctx)
		if err == nil {
			// The intent before the action: the "can't read" cards of datasources that went are closed first, then their
			// rules are removed (every round, so a stop in between is finished)
			uids := make([]string, len(datasources))
			for i, d := range datasources {
				uids[i] = d.UID
			}
			if endErr := l.Notifier.EndReadErrorsOfGoneDatasources(ctx, uids); endErr != nil {
				log.DefaultLogger.Warn("Closing the cards of removed datasources failed; trying again", "error", endErr, "retryIn", FollowEvery)
			}
		}
		if err == nil && (!applied || !sameDatasources(appliedDS, datasources) || !slices.Equal(appliedTeams, teams)) {
			var rules []string
			// Never paused: a model's notifications switch keeps its alerts from firing in the datasource
			rules, err = Rules(ctx, l.Client, datasources, false, teams)
			var failed RuleErrors
			if errors.As(err, &failed) {
				// Some rules were written: the intervals apply, and the failed ones are tried again next round
				l.Notifier.SetCheck(Slowest(datasources))
				log.DefaultLogger.Warn("Some of the app's alert rules could not be written; trying again", "error", err, "retryIn", FollowEvery)
				err = nil
			} else if err == nil {
				applied, appliedDS, appliedTeams = true, datasources, teams
				l.Notifier.SetCheck(Slowest(datasources))
				log.DefaultLogger.Info("App alert rules installed", "rules", rules, "datasources", len(datasources), "enrichedTeams", len(teams), "checkEvery", Slowest(datasources).String())
			}
		}
		// The folder of the old prefix goes when its dashboards, library panels and rules are gone
		if !folderDone && panelsDone && applied {
			folderDone = RemoveRetiredFolder(ctx, l.Client)
		}
		if err != nil {
			log.DefaultLogger.Error("Installing the app's alert rules failed; retrying", "error", err, "retryIn", FollowEvery)
		}
		select {
		case <-ctx.Done():
			return
		case <-l.Kick:
		case <-time.After(FollowEvery):
		}
	}
}

// RuleDatasources are the datasources of the type, in the route's order (the provisioned one first), each with its check
// interval: every one gets its own rule set. An error when Grafana's list can't be read or has none, so no rule is
// removed on a failed read. A datasource whose settings can't be read keeps the interval its rules last had (the
// default when it has none yet), so one failing read neither holds up the others nor takes its rules away.
func (l *Loop) RuleDatasources(ctx context.Context, applied []Datasource) ([]Datasource, error) {
	list := []dsroute.Datasource{{UID: ids.DatasourceUID}}
	if l.Datasources != nil {
		var err error
		if list, err = l.Datasources(ctx); err != nil {
			return nil, err
		}
	}
	if len(list) == 0 {
		return nil, errors.New("no AzX Health Models datasource: the alert rules are left as they are")
	}
	out := make([]Datasource, 0, len(list))
	for _, d := range list {
		every := grafana.DefaultIntervals().Check
		i := slices.IndexFunc(applied, func(x Datasource) bool { return x.UID == d.UID })
		if i >= 0 {
			every = applied[i].Every
		}
		if iv, err := l.Client.IntervalsOf(ctx, d.UID); err != nil {
			log.DefaultLogger.Warn("A datasource's check interval can't be read; its rules keep the last one", "datasource", d.UID, "error", err, "every", every.String())
		} else {
			every = iv.Check
		}
		ds := Datasource{UID: d.UID, Name: d.Name, Every: every}
		switch sources, err := l.sourcesOf(ctx, d.UID); {
		case err == nil:
			ds.Sources = sources
		case i >= 0 && len(applied[i].Sources) > 0:
			log.DefaultLogger.Warn("A datasource's sources can't be read; its rules keep the last ones", "datasource", d.UID, "error", err)
			ds.Sources = applied[i].Sources
		default:
			// Without the sources there is no alerts rule to write, and the rules there are must not go
			return nil, fmt.Errorf("the sources of datasource %s can't be read: %w", d.UID, err)
		}
		out = append(out, ds)
	}
	return out, nil
}

// sourcesOf are the sources a datasource serves (its modelSources query, which reads none of them), in its order.
func (l *Loop) sourcesOf(ctx context.Context, uid string) ([]Source, error) {
	fs, err := l.Client.QueryFramesOn(ctx, uid, map[string]any{"queryType": "modelSources"}, "now-1h", "now")
	if err != nil {
		return nil, err
	}
	var out []Source
	for _, f := range fs {
		for i := range f.Cols["key"] {
			out = append(out, Source{Key: f.Str("key", i), Name: f.Str("name", i)})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("it lists no source")
	}
	return out, nil
}

// Slowest is the longest check interval of the datasources: the watcher looks at the open cards that often, since a
// card's alert may be raised by any of the rules.
func Slowest(datasources []Datasource) time.Duration {
	var out time.Duration
	for _, d := range datasources {
		out = max(out, d.Every)
	}
	return out
}

// syncWebhook makes sure of the contact point the alert webhook uses (Webhook) before the rules that route to it. A
// failure is logged and tried again next round. Who may post to the notify resource doesn't wait for it.
func (l *Loop) syncWebhook(ctx context.Context) {
	login, err := Webhook(ctx, l.Client)
	if err != nil {
		log.DefaultLogger.Error("Making sure of the alert webhook's contact point failed; retrying", "error", err, "retryIn", FollowEvery)
		return
	}
	if l.webhookLogin != login {
		log.DefaultLogger.Info("The alert webhook signs in as the app's service account", "login", login, "contactPoint", ids.CardContactPoint)
		l.webhookLogin = login
	}
}

// syncLibraryPanels installs the library panels and records the result next to the dashboards'; it reports whether
// they're in.
func (l *Loop) syncLibraryPanels(ctx context.Context) bool {
	panels, err := LibraryPanels(ctx, l.Client)
	l.mu.Lock()
	l.status.LibraryPanels, l.status.LibraryPanelsURL, l.status.LibraryPanelsError = panels, LibraryPanelsURL, ""
	if err != nil {
		l.status.LibraryPanelsError = err.Error()
	}
	l.mu.Unlock()
	if err != nil {
		log.DefaultLogger.Error("Installing the app's library panels failed; retrying", "error", err, "retryIn", FollowEvery)
		return false
	}
	log.DefaultLogger.Info("App library panels installed", "libraryPanels", panels)
	return true
}

// EnrichedTeams are the teams with a contact point, by ID, with their names: each gets an enriched alert rule. A team
// whose contact point Grafana no longer has (deleted, or dropped from provisioning) gets none: its rule would route
// to nothing, so it is removed, and the team's settings say the contact point is gone. The team keeps the setting:
// the contact point may come back, and the rule with it. missing is read once, and only if a team has a contact point.
func EnrichedTeams(ctx context.Context, teams map[string]operations.Team, missing func(context.Context) func(string) bool, name func(context.Context, string) string) []EnrichedTeam {
	var out []EnrichedTeam
	var gone func(string) bool
	for id, t := range teams {
		if t.ContactPoint != "" {
			if gone == nil {
				gone = missing(ctx)
			}
			if gone(t.ContactPoint) {
				log.DefaultLogger.Warn("The team's contact point doesn't exist in Grafana; its enriched alert rule is removed", "team", id, "contactPoint", t.ContactPoint)
				continue
			}
			out = append(out, EnrichedTeam{ID: id, Name: name(ctx, id), ContactPoint: t.ContactPoint})
		}
	}
	slices.SortFunc(out, func(x, y EnrichedTeam) int { return ownership.CompareIDs(x.ID, y.ID) })
	return out
}
