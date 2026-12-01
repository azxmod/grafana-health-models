package maintenance

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// maxTargets is how many models one window may name.
const maxTargets = 50

// maxName is the longest name of a window.
const maxName = 60

// windowRequest is the body of POST /maintenance and PUT /maintenance/{id}. End or Duration (a Go duration: "90m",
// "2h") sets the end; Start defaults to now.  The models' names and the entities' titles
// are looked up.
type windowRequest struct {
	Targets  []targetRequest `json:"targets"`
	Start    string          `json:"start"`
	End      string          `json:"end"`
	Duration string          `json:"duration"`
	Name     string          `json:"name"`
	Reason   string          `json:"reason"`
	// Rev is the revision an edit read (PUT only); none: not checked
	Rev *int64 `json:"rev"`
	// Repeat makes it a repeating window: its rule replaces Start, End and Duration (the occurrence is worked out from it)
	Repeat *hmmaint.Repeat `json:"repeat"`
	// Zone is the time zone a once window was entered in (an IANA name); empty: none recorded
	Zone string `json:"zone"`
}

// targetRequest is one model of the window: the Model (no entities), or entities (each with everything below it).
type targetRequest struct {
	ModelID  string   `json:"modelId"`
	Entities []string `json:"entities"`
}

// newWindow validates the request and makes the window; msg is the reason it can't (with the HTTP status).
func (s *Windows) newWindow(ctx context.Context, req windowRequest, by string, now time.Time) (w records.Window, status int, msg string) {
	bad := func(m string) (records.Window, int, string) { return records.Window{}, http.StatusBadRequest, m }
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return bad("Give the window a name.")
	}
	if len([]rune(name)) > maxName {
		return bad(fmt.Sprintf("The name is limited to %d characters.", maxName))
	}
	if strings.TrimSpace(req.Reason) == "" {
		return bad("Give the reason: it is shown on the cards.")
	}
	if req.Repeat != nil {
		return s.newRepeating(ctx, req, name, by, now)
	}
	if req.Zone != "" {
		if _, err := time.LoadLocation(req.Zone); err != nil || req.Zone == "Local" {
			return bad(fmt.Sprintf("%q is not a time zone (such as Europe/Prague).", req.Zone))
		}
	}
	start := now
	if req.Start != "" {
		t, err := time.Parse(time.RFC3339, req.Start)
		if err != nil {
			return bad("start is not a time (RFC 3339).")
		}
		start = t
	}
	start = start.UTC()
	if start.Before(now) {
		start = now.UTC() // a start in the past is now
	}
	var end time.Time
	switch {
	case req.End != "":
		t, err := time.Parse(time.RFC3339, req.End)
		if err != nil {
			return bad("end is not a time (RFC 3339).")
		}
		end = t.UTC()
	case req.Duration != "":
		d, err := time.ParseDuration(req.Duration)
		if err != nil || d <= 0 {
			return bad("duration is not a length of time such as 90m or 2h.")
		}
		end = start.Add(d)
	default:
		return bad("Give the end or a duration.")
	}
	switch {
	case !end.After(start):
		return bad("The end must be after the start.")
	case end.Sub(start) > maxWindow:
		return bad("A window can last at most 90 days.")
	}
	targets, err := s.describe(ctx, req.Targets)
	if err != nil {
		return bad(err.Error())
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	return records.Window{Window: hmmaint.Window{ID: hex.EncodeToString(id), Start: start, End: end,
		Name: name, Reason: notify.Clip(strings.TrimSpace(req.Reason), 200), By: by, Targets: targets, Zone: req.Zone}, Created: now.UTC()}, 0, ""
}

// newRepeating is newWindow for a request with a repeat rule: the window holds its current occurrence (the running one, else the
// next), which the watcher moves on when it has ended.
func (s *Windows) newRepeating(ctx context.Context, req windowRequest, name, by string, now time.Time) (w records.Window, status int, msg string) {
	bad := func(m string) (records.Window, int, string) { return records.Window{}, http.StatusBadRequest, m }
	rule := *req.Repeat
	for _, l := range []*[]int{&rule.Weekdays, &rule.DaysOfMonth, &rule.Ordinals} {
		*l = slices.Compact(slices.Sorted(slices.Values(*l)))
	}
	if rule.StartsOn == "" {
		if loc, err := time.LoadLocation(rule.Location); err == nil {
			rule.StartsOn = now.In(loc).Format(time.DateOnly)
		}
	}
	if err := rule.Validate(); err != nil {
		return bad(err.Error())
	}
	start, end, ok := rule.Next(time.Time{}, now)
	if !ok {
		return bad("The window repeats until a date that has passed, or has no occurrence.")
	}
	targets, err := s.describe(ctx, req.Targets)
	if err != nil {
		return bad(err.Error())
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	return records.Window{Window: hmmaint.Window{ID: hex.EncodeToString(id), Start: start, End: end, Name: name,
		Reason: notify.Clip(strings.TrimSpace(req.Reason), 200), By: by, Targets: targets, Repeat: &rule}, Created: now.UTC()}, 0, ""
}

// describe checks the targets and fills in the models' names and the entities' titles (the entities checked against
// the model's graph), from the datasource. Without Grafana access, or when the datasource can't answer, the ID and the
// entity name stand in.
func (s *Windows) describe(ctx context.Context, reqs []targetRequest) ([]hmmaint.Target, error) {
	if len(reqs) == 0 {
		return nil, fmt.Errorf("Add at least one model to the window.")
	}
	if len(reqs) > maxTargets {
		return nil, fmt.Errorf("A window can name at most %d models.", maxTargets)
	}
	var names map[string]string
	if s.models != nil || s.lists != nil {
		var err error
		if names, err = s.modelNames(ctx); err != nil {
			log.DefaultLogger.Warn("Listing the models for a maintenance window failed", "error", err)
			names = nil
		}
	}
	var out []hmmaint.Target
	for _, r := range reqs {
		id := strings.TrimSpace(r.ModelID)
		if id == "" {
			return nil, fmt.Errorf("Choose the model in every target.")
		}
		name := id
		if names != nil {
			found := false
			for mid, nm := range names {
				if strings.EqualFold(mid, id) {
					id, name, found = mid, nm, true
				}
			}
			if !found {
				return nil, fmt.Errorf("No such model: %s", id)
			}
		}
		if slices.ContainsFunc(out, func(t hmmaint.Target) bool { return strings.EqualFold(t.ModelID, id) }) {
			return nil, fmt.Errorf("%s is in the window twice: one target per model.", name)
		}
		t := hmmaint.Target{ModelID: id, Model: name}
		if len(r.Entities) > 0 {
			var err error
			if t.Entities, err = s.entitiesOf(ctx, id, name, r.Entities); err != nil {
				return nil, err
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// entitiesOf are the entities as targets, each checked against the model's graph (once) and given its title; the
// name stands in when the graph can't be read.
func (s *Windows) entitiesOf(ctx context.Context, modelID, model string, names []string) ([]hmmaint.TargetEntity, error) {
	titles := map[string]string{}
	nodes, _, err := s.graphOf(ctx, modelID)
	if err != nil {
		log.DefaultLogger.Warn("Reading the graph for a maintenance window failed", "error", err)
		nodes = nil
	}
	for _, nd := range nodes {
		titles[nd.ID] = cmp.Or(nd.Title, nd.ID)
	}
	var out []hmmaint.TargetEntity
	for _, n := range names {
		n = strings.TrimSpace(n)
		if slices.ContainsFunc(out, func(e hmmaint.TargetEntity) bool { return e.Name == n }) {
			continue
		}
		title := n
		if nodes != nil {
			t, ok := titles[n]
			if !ok {
				return nil, fmt.Errorf("No entity %q in model %s", n, model)
			}
			title = t
		}
		out = append(out, hmmaint.TargetEntity{Name: n, Title: title})
	}
	return out, nil
}

// modelNames are the models' names by ID: the injected reader (tests), else the datasource's modelList.
func (s *Windows) modelNames(ctx context.Context) (map[string]string, error) {
	if s.models != nil {
		return s.models(ctx)
	}
	frames, err := s.lists.ModelLists(ctx, map[string]any{"queryType": "modelList"})
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	// policy: a partial list is used as it is (the names that are there)
	for _, r := range dsroute.ReadModelList(frames).Rows {
		names[r.ID] = r.Name
	}
	return names, nil
}
