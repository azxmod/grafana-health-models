package app

import (
	"context"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// notifierOperations are the operations the notifier follows, with the owner team's name the enriched alert and the email show
// (the operations hold team IDs).
func (a *App) notifierOperations() notify.Operations {
	ops := a.ops.Get().ForNotifier()
	owner := ops.Owner
	ops.Owner = func(modelID string) string {
		id := owner(modelID)
		if id == "" {
			return ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return a.teamName(ctx, id)
	}
	ops.Tenant = a.tenantText
	ops.TeamName = func(id string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return a.teamName(ctx, id)
	}
	return ops
}

// stateStatus is the state as the Configuration and Health models pages show it: Problem says what's wrong ("" none).
type stateStatus struct {
	Holding bool `json:"holding"`
	// NoDatabase is why there is no usable database (not configured, can't be opened, still opening, failing); the pages
	// show it in one banner. "" when the state can be used.
	NoDatabase string `json:"noDatabase,omitempty"`
	// Lost says why this instance stopped holding the state while it ran
	Lost    string `json:"lost,omitempty"`
	Problem string `json:"problem,omitempty"`
}

func statusOf(st *state.Store) stateStatus {
	s := stateStatus{Holding: st.Holding()}
	if why := st.Lost(); why != "" {
		s.Lost = why
		s.Problem = "This instance of the plugin lost the state (" + why + ") and is waiting for the state. It does not post " +
			"or save; the instance holding the state does. It takes the state back once that instance stops renewing it."
	}
	if e := st.ReadError(); e != "" {
		s.NoDatabase = e
		s.Problem = "No database: " + e
	}
	return s
}

// operationsReply is GET /operations: the operations and the state's status.
type operationsReply struct {
	Operations operations.Shown `json:"operations"`
	State      stateStatus      `json:"state"`
}

// handleGetOperations is GET /operations, for everyone who can use the plugin (the frontend's default model and the
// datasource's alerting read them).
func (a *App) handleGetOperations(w http.ResponseWriter, _ *http.Request) {
	reply.SendJSON(w, http.StatusOK, operationsReply{Operations: a.ops.Get().Shown(), State: statusOf(a.state)})
}

// saveFailed answers a save of the operations that failed (reply.SaveFailed), with the state's problem for a read-only one.
func saveFailed(w http.ResponseWriter, st *state.Store, err error) {
	reply.SaveFailed(w, err, func() string { return statusOf(st).Problem })
}
