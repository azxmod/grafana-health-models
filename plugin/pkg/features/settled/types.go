package settled

import (
	"encoding/json"
	"time"
)

// Key is the series of a read (healthmodels.SettledKey).
type Key struct {
	Source  string `json:"source"`
	Model   string `json:"model"`
	Entity  string `json:"entity"`
	Signal  string `json:"signal"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
}

// Window is one settled window: its reply, as the reader encoded it.
type Window struct {
	Start time.Time       `json:"start"`
	End   time.Time       `json:"end"`
	Body  json.RawMessage `json:"body"`
}

// GetReply is the answer of GET settled.
type GetReply struct {
	Windows []Window `json:"windows"`
}

// PutRequest is the body of PUT settled.
type PutRequest struct {
	Key     Key      `json:"key"`
	Windows []Window `json:"windows"`
}
