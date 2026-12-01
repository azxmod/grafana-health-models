// Package tagread reads the tags a team can mention: the tags of the Teams team its channel belongs to (Microsoft Graph,
// List teamworkTags, through the Teams bot) or, for a team with a Slack channel, the Slack workspace's user groups. The
// Mentions box lists them (pkg/features/mentions) and the settings file and API look a tag up by its name among them
// (pkg/platform/namesread).
//
// Invariants:
//   - A list that can't be had is a Problem in words the settings show, never an error: a team on a Workflow link, without
//     a channel, without its Teams team or without the chat's bot has none, and says why.
//   - The settings file's and API's lookups are cached for a minute per Teams team or workspace: the file is planned
//     again every few seconds and Graph is not asked each time.
//
// Must not import: pkg/features, pkg/app, pkg/engine/channels (the app hands the readers in).
package tagread

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Reader reads the tags; the app fills it from the chat channels it runs.
type Reader struct {
	// Tags reads the tags of a Teams team (nil: no Teams bot is set up)
	Tags func(ctx context.Context, teamsTeam string) ([]card.Tag, error)
	// Groups reads the Slack workspace's user groups (nil: no Slack app is set up)
	Groups func(ctx context.Context) ([]card.Tag, error)

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	at   time.Time
	tags []card.Tag
	// problem is a failed read, kept for failedFor
	problem string
}

// cacheFor is how long the settings file's and API's lookups keep a list, failedFor a failed read (the file is planned
// again every few seconds: a Graph that is down is not asked each time).
const (
	cacheFor  = time.Minute
	failedFor = 30 * time.Second
)

// Why the list is empty, in words the settings show.
const (
	noBot      = "Mentions need the Teams bot, which isn't set up in the plugin's settings."
	workflow   = "Mentions need the bot in a standard channel: this team posts through a Workflow link, which can't mention."
	noChannel  = "Set the team's Teams channel first: mentions go with the bot's cards."
	noSlack    = "Mentions need the Slack app's bot token, which isn't set in the plugin's settings."
	noSlackCh  = "Set the Slack channel first."
	noTeamsTag = "To list the tags, paste the channel's link (… › Copy link) in Teams channel above."
)

// List are the tags the team's chat has, sorted by name (slack: the Slack user groups, else the Teams tags), or why
// there are none. The team's Channel and TeamsTeam say where to look.
func (r *Reader) List(ctx context.Context, t operations.Team, slack bool) (tags []card.Tag, problem string) {
	tags, problem = r.read(ctx, t, slack, false)
	slices.SortFunc(tags, func(x, y card.Tag) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return tags, problem
}

// Lookup are the tags of the team's chat as the settings file and API name them: the team's own, with the channel a
// declaration sets in place of the stored one (a pasted link tells its Teams team), through the one-minute cache.
func (r *Reader) Lookup(ctx context.Context, t operations.Team, slack bool, channel string) ([]settingsfile.TagRef, string) {
	channel = strings.TrimSpace(channel)
	switch {
	case slack:
		if channel != "" {
			t.Slack = channel // the declaration's channel counts as the team's, so one request sets both
		}
	case channel != "" && channel != t.Channel:
		t.TeamsTeam = changes.ChannelGroup(channel)
		t.Channel = channel
	default:
		if g := changes.ChannelGroup(channel); g != "" {
			t.TeamsTeam = g
		}
	}
	tags, problem := r.Cached(ctx, t, slack)
	var out []settingsfile.TagRef
	for _, tag := range tags {
		out = append(out, settingsfile.TagRef{ID: tag.ID, Name: tag.Name})
	}
	return out, problem
}

// Cached is List through the one-minute cache, for the lookups of the settings file and API.
func (r *Reader) Cached(ctx context.Context, t operations.Team, slack bool) (tags []card.Tag, problem string) {
	return r.read(ctx, t, slack, true)
}

func (r *Reader) read(ctx context.Context, t operations.Team, slack, useCache bool) ([]card.Tag, string) {
	var key string
	switch {
	case slack && r.Groups == nil:
		return nil, noSlack
	case slack && t.Slack == "":
		return nil, noSlackCh
	case slack:
		key = "slack"
	case r.Tags == nil:
		return nil, noBot
	case t.Workflow != "":
		return nil, workflow
	case t.Channel == "":
		return nil, noChannel
	case t.TeamsTeam == "":
		return nil, noTeamsTag
	default:
		key = "teams|" + strings.ToLower(t.TeamsTeam)
	}
	if useCache {
		r.mu.Lock()
		c, ok := r.cache[key]
		r.mu.Unlock()
		if ok && c.problem != "" && time.Since(c.at) < failedFor {
			return nil, c.problem
		}
		if ok && c.problem == "" && time.Since(c.at) < cacheFor {
			return slices.Clone(c.tags), ""
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var tags []card.Tag
	var err error
	if slack {
		if tags, err = r.Groups(ctx); err != nil {
			return nil, r.failed(key, slackProblem(err), useCache)
		}
	} else if tags, err = r.Tags(ctx, t.TeamsTeam); err != nil {
		return nil, r.failed(key, problem(err), useCache)
	}
	if useCache {
		r.mu.Lock()
		if r.cache == nil {
			r.cache = map[string]cached{}
		}
		r.cache[key] = cached{at: time.Now(), tags: slices.Clone(tags)}
		r.mu.Unlock()
	}
	return tags, ""
}

// failed keeps a failed read for the cached lookups and says why.
func (r *Reader) failed(key, why string, useCache bool) string {
	if useCache {
		r.mu.Lock()
		if r.cache == nil {
			r.cache = map[string]cached{}
		}
		r.cache[key] = cached{at: time.Now(), problem: why}
		r.mu.Unlock()
	}
	return why
}

func slackProblem(err error) string {
	out := "Can't read the Slack user groups: " + card.Explain(err)
	if next := card.NextStep(err); next != "" {
		out += " " + next
	}
	return out
}

// problem is a failed read in words: what the person who sets the team up can do.
func problem(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "Microsoft Graph didn't answer in time: try again."
	}
	return "Can't read the team's tags: " + err.Error()
}
