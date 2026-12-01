package maintenance

import (
	"strings"
	"time"
)

// Window is a maintenance window: planned work on one or more targets, each all entities of a model or chosen ones
// (and everything below them in the model's graph). The app plugin owns the windows (pkg/engine/notify holds the
// notifications of what they cover back); the datasource reads them to show the badge and the band. Model IDs are
// opaque.
type Window struct {
	ID    string    `json:"id"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	// Name is what the window is called (1-60 characters); windows saved without one are called by their reason's first line
	Name string `json:"name,omitempty"`
	// Reason is shown on the cards; By is the login that scheduled it
	Reason  string   `json:"reason,omitempty"`
	By      string   `json:"by,omitempty"`
	Targets []Target `json:"targets"`
	// Repeat makes the window a series: Start and End are then its current occurrence (the one running, else the
	// next), and the app moves them on to the next when one has ended. Nil: a window that happens once.
	Repeat *Repeat `json:"repeat,omitempty"`
	// Zone is the time zone a window that happens once was entered in (a repeating window has its own in Repeat)
	Zone string `json:"zone,omitempty"`
	// Series is the ID of the repeating window an occurrence that ran belongs to (set on the past occurrences only)
	Series string `json:"series,omitempty"`
}

// Target is one model of a window: the Model (no entities: all its entities) or the listed entities, each covering everything
// below it. What a nesting entity stands for is not followed: it has its own model ID and is its own target. Windows saved with the
// fields "whole" and "below" read the same: a Model target had no entities, and a listed entity always covered what is below it.
type Target struct {
	// ModelID is the model as its source names it; Model its display name
	ModelID string `json:"modelId"`
	Model   string `json:"model,omitempty"`
	// Entities are the chosen entities; none means the Model
	Entities []TargetEntity `json:"entities,omitempty"`
}

// IsModel is whether the target is the Model: it has no entities, so it covers all of them.
func (t Target) IsModel() bool { return len(t.Entities) == 0 }

// TargetEntity is an entity of a target: its name, and its title when it has one.
type TargetEntity struct {
	Name  string `json:"name"`
	Title string `json:"title,omitempty"`
}

// Label is the entity's title, else its name.
func (e TargetEntity) Label() string {
	if e.Title != "" {
		return e.Title
	}
	return e.Name
}

// Name is the model's display name, else its ID.
func (t Target) Name() string {
	if t.Model != "" {
		return t.Model
	}
	return t.ModelID
}

// Label is the window as text, for the annotations and the card: "Maintenance <name>: <reason>".
func (w Window) Label() string {
	text := "Maintenance " + w.Name
	if w.Reason != "" {
		text += ": " + w.Reason
	}
	return text
}

// Edge is a parent-child relationship between two entities of a model.
type Edge struct{ Parent, Child string }

// Active is whether the window holds at now.
func (w Window) Active(now time.Time) bool { return !now.Before(w.Start) && now.Before(w.End) }

// Status is "upcoming", "active" or "past" at now.
func (w Window) Status(now time.Time) string {
	switch {
	case now.Before(w.Start):
		return "upcoming"
	case now.Before(w.End):
		return "active"
	}
	return "past"
}

// TargetOf is the window's target on the model.
func (w Window) TargetOf(modelID string) (Target, bool) {
	for _, t := range w.Targets {
		if strings.EqualFold(t.ModelID, modelID) {
			return t, true
		}
	}
	return Target{}, false
}

// Covers is whether the window is on the entity of the model: the Model, a listed entity, or an entity
// below one. edges is read only when the answer needs the model's graph; an error from it means not covered.
func (w Window) Covers(modelID, entity string, edges func() ([]Edge, error)) bool {
	t, ok := w.TargetOf(modelID)
	if !ok {
		return false
	}
	if t.IsModel() {
		return true
	}
	for _, e := range t.Entities {
		if e.Name == entity {
			return true
		}
	}
	if edges == nil {
		return false
	}
	list, err := edges()
	if err != nil {
		return false
	}
	for _, e := range t.Entities {
		if Descendants(list, e.Name)[entity] {
			return true
		}
	}
	return false
}

// Entities is the set of the entities (names) the window covers in the model among all, given the model's edges.
func (w Window) Entities(modelID string, all []string, edges []Edge) map[string]bool {
	out := map[string]bool{}
	t, ok := w.TargetOf(modelID)
	if !ok {
		return out
	}
	if t.IsModel() {
		for _, e := range all {
			out[e] = true
		}
		return out
	}
	for _, e := range t.Entities {
		out[e.Name] = true
		for d := range Descendants(edges, e.Name) {
			out[d] = true
		}
	}
	return out
}

// Summary is the window's targets in one line, for a row: "example-shop", "online-shop: Storage, Order queue",
// "example-shop, online-shop: Storage, Order queue", always the names. Detail has one line per target,
// for a tooltip.
func (w Window) Summary() string {
	var models, entities []string
	for _, t := range w.Targets {
		models = append(models, t.Name())
		for _, e := range t.Entities {
			entities = append(entities, e.Label())
		}
	}
	s := strings.Join(models, ", ")
	if len(entities) > 0 {
		s += ": " + strings.Join(entities, ", ")
	}
	return s
}

// Detail is one line per target ("example-shop: all entities", "online-shop: Storage, Order queue").
func (w Window) Detail() string {
	lines := make([]string, 0, len(w.Targets))
	for _, t := range w.Targets {
		if t.IsModel() {
			lines = append(lines, t.Name()+": all entities")
			continue
		}
		titles := make([]string, len(t.Entities))
		for i, e := range t.Entities {
			titles[i] = e.Label()
		}
		lines = append(lines, t.Name()+": "+strings.Join(titles, ", "))
	}
	return strings.Join(lines, "\n")
}

// Descendants is every entity below root (not root itself), following the edges downwards.
func Descendants(edges []Edge, root string) map[string]bool {
	children := map[string][]string{}
	for _, e := range edges {
		children[e.Parent] = append(children[e.Parent], e.Child)
	}
	seen := map[string]bool{root: true}
	out := map[string]bool{}
	for queue := []string{root}; len(queue) > 0; queue = queue[1:] {
		for _, c := range children[queue[0]] {
			if !seen[c] {
				seen[c] = true
				out[c] = true
				queue = append(queue, c)
			}
		}
	}
	return out
}
