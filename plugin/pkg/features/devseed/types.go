package devseed

import (
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
)

// Plan is what a run writes. Times are instants (RFC 3339); every list may be empty.
type Plan struct {
	// Tag names the run (letters, digits, - and _, up to 40)
	Tag string `json:"tag"`
	// Alerts are the incidents with their events
	Alerts []Alert `json:"alerts,omitempty"`
	// Transitions and Signals are the health history of entities and signals
	Transitions []Transition `json:"transitions,omitempty"`
	Signals     []Signal     `json:"signals,omitempty"`
	// Windows are maintenance windows that have ended
	Windows []maintenance.Window `json:"windows,omitempty"`
	// Cards are closed cards' records
	Cards []Card `json:"cards,omitempty"`
}

// Alert is one incident: its model and entity, when it fired, the names the timeline shows for them and its events,
// oldest first.
type Alert struct {
	Model      string    `json:"model"`
	Entity     string    `json:"entity"`
	Fired      time.Time `json:"fired"`
	Commitment string    `json:"commitment,omitempty"`
	ModelName  string    `json:"modelName,omitempty"`
	Events     []Event   `json:"events"`
}

// Event is one thing that happened to the alert (an alertevents.Kind in Kind). Card names the event's card within the run
// (the Ref of a Card): the server makes the card's key from it, in a namespace the notifier never uses.
type Event struct {
	At     time.Time      `json:"at"`
	Kind   string         `json:"kind"`
	Actor  string         `json:"actor,omitempty"`
	Card   string         `json:"card,omitempty"`
	Team   string         `json:"team,omitempty"`
	Detail map[string]any `json:"detail,omitempty"`
}

// Transition is a change of an entity's state.
type Transition struct {
	Model    string    `json:"model"`
	Entity   string    `json:"entity"`
	At       time.Time `json:"at"`
	Previous string    `json:"previous,omitempty"`
	New      string    `json:"new"`
	Reason   string    `json:"reason,omitempty"`
}

// Signal is a change of a signal's state.
type Signal struct {
	Model   string    `json:"model"`
	Entity  string    `json:"entity"`
	Signal  string    `json:"signal"`
	At      time.Time `json:"at"`
	State   string    `json:"state"`
	Value   *float64  `json:"value,omitempty"`
	Context string    `json:"context,omitempty"`
}

// Card is a closed card's record: its name within the run (Ref) and the team's ID, which the server makes its key from,
// when it closed and how (By and Reason: resolved manually; Why: closed for a reason), and the alert it showed (Labels:
// model_id, entity, state, severity).
type Card struct {
	Ref    string            `json:"ref"`
	Team   string            `json:"team,omitempty"`
	Fired  time.Time         `json:"fired"`
	Closed time.Time         `json:"closed"`
	By     string            `json:"by,omitempty"`
	Reason string            `json:"reason,omitempty"`
	Why    string            `json:"why,omitempty"`
	Labels map[string]string `json:"labels"`
}

// Manifest is the keys of what a run wrote; Cards are the keys the server made.
type Manifest struct {
	Alerts      []AlertKey   `json:"alerts,omitempty"`
	Transitions []Transition `json:"transitions,omitempty"`
	Signals     []Signal     `json:"signals,omitempty"`
	Cards       []string     `json:"cards,omitempty"`
	Windows     []string     `json:"windows,omitempty"`
}

// AlertKey is an incident's key.
type AlertKey struct {
	Model  string    `json:"model"`
	Entity string    `json:"entity"`
	Fired  time.Time `json:"fired"`
}

// Result is what a run did: the counts of what it wrote or took back, and the tags it took back.
type Result struct {
	Tags        []string `json:"tags,omitempty"`
	Alerts      int      `json:"alerts"`
	Events      int      `json:"events"`
	Transitions int      `json:"transitions"`
	Signals     int      `json:"signals"`
	Windows     int      `json:"windows"`
	Cards       int      `json:"cards"`
	// Skipped is what the run left out because real data was there: an incident the database already has or would join,
	// an entity or signal whose history already has rows in the run's span
	Skipped []string `json:"skipped,omitempty"`
}
