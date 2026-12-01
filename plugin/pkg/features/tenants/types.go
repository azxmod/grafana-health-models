package tenants

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// API serves the Tenants tab's resources. pkg/app fills it and mounts the handlers.
type API struct {
	Ops *operations.Store
	// SaveFailed answers a save of the operations that failed
	SaveFailed func(w http.ResponseWriter, err error)
}

// Entry is one named tenant as GET tenants answers it.
type Entry struct {
	Name string `json:"name"`
	// Rev is the revision of the tenant's document: a save sends it back as ?rev=
	Rev        int64             `json:"rev"`
	LastChange *ownership.Change `json:"lastChange,omitempty"`
}

// Reply is GET tenants: the named tenants by key.
type Reply struct {
	Tenants map[string]Entry `json:"tenants"`
}

func view(ops operations.Ops) Reply {
	out := Reply{Tenants: map[string]Entry{}}
	for key, t := range ops.Tenants {
		out.Tenants[key] = Entry{Name: t.Name, Rev: ops.Rev(state.KindTenant, key), LastChange: t.LastChange}
	}
	return out
}
