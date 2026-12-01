package tenants

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// ttl is how long the models' tenants are kept before the lists are read again; the lists are the datasources' own
// (cached by their sources), so this only spares a read per card. A read that failed counts as a read: the next try is
// a ttl later.
const ttl = time.Minute

// firstWait is how long the first card waits for the first read; later cards never wait, they use what was read.
const firstWait = 10 * time.Second

// Resolver says what a card tells of a model's tenant: the tenant's name, looked up each time a card is drawn (never
// kept in an alert's labels), and nothing while the models are in one tenant. It serves the models' tenants as last
// read and refreshes them in the background, one read at a time.
type Resolver struct {
	Lists dsroute.Lister
	Ops   *operations.Store

	mu     sync.Mutex
	snap   *snapshot
	readAt time.Time
	// flight is closed when the read in progress ends (nil: none)
	flight chan struct{}
}

// snapshot is what a read of the model lists found: each model's tenant key (by lower-case ID), Azure's name for it
// and whether the models have two or more tenants.
type snapshot struct {
	by, azure map[string]string
	multi     bool
}

// Text is the tenant fact for the model: your name for its tenant, else Azure's, else the key a custom model's file
// names ("Default" for a model without one); "" when the models share one tenant, the model is not listed, the lists
// were never read, or the tenant is an ID nobody named.
func (r *Resolver) Text(modelID string) string {
	if r == nil || r.Lists == nil {
		return ""
	}
	s := r.current()
	id := strings.ToLower(modelID)
	if s == nil || !s.multi || s.by[id] == "" {
		return ""
	}
	return Label(s.by[id], r.Ops.Get().Tenants, s.azure[id])
}

// current is the last read, started again in the background when it is older than ttl. Only before the first read does
// it wait (at most firstWait) for it.
func (r *Resolver) current() *snapshot {
	r.mu.Lock()
	if r.flight == nil && (r.snap == nil || time.Since(r.readAt) > ttl) {
		r.flight = make(chan struct{})
		go r.refresh(r.flight)
	}
	s, flight := r.snap, r.flight
	r.mu.Unlock()
	if s == nil && flight != nil {
		select {
		case <-flight:
		case <-time.After(firstWait):
		}
		r.mu.Lock()
		s = r.snap
		r.mu.Unlock()
	}
	return s
}

// refresh reads the lists with a timeout of its own, keeps what it found and ends the flight.
func (r *Resolver) refresh(flight chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r.reload(ctx)
	r.mu.Lock()
	r.flight = nil
	r.mu.Unlock()
	close(flight)
}

// reload reads the model lists once and keeps the answer: a failed read keeps what was kept, a partial union (a
// datasource that could not be read) updates the models but keeps whether there were several tenants, so the Tenant
// line does not come and go with a datasource's trouble. Either way the next read is a ttl away.
func (r *Resolver) reload(ctx context.Context) {
	fs, err := r.Lists.ModelLists(ctx, map[string]any{"queryType": "modelList"})
	r.mu.Lock()
	defer r.mu.Unlock()
	r.readAt = time.Now()
	if err != nil {
		return
	}
	by, azure, partial := map[string]string{}, map[string]string{}, false
	seen := map[string]bool{}
	list := dsroute.ReadModelList(fs)
	partial = list.Partial // policy: a partial list updates the models but keeps whether there were several tenants
	for _, row := range list.Rows {
		id, tenant := row.ID, row.Tenant
		if id == "" || tenant == "" {
			continue
		}
		if _, ok := by[strings.ToLower(id)]; !ok {
			by[strings.ToLower(id)] = tenant
		}
		if row.TenantName != "" {
			azure[strings.ToLower(id)] = row.TenantName
		}
		seen[tenant] = true
	}
	multi := len(seen) > 1
	if partial && r.snap != nil {
		multi = r.snap.multi
	}
	r.snap = &snapshot{by: by, azure: azure, multi: multi}
}

// Label is what shows for a tenant key: the name people gave it, else Azure's name for it (azure, "" when not known),
// else "Default", else a key a custom model's file wrote (cut when long), as the pages show it (src/tenants.ts
// tenantLabel). A tenant ID nobody named is "": an ID is never read as a name, only the Tenants tab shows it.
func Label(key string, names map[string]operations.Tenant, azure string) string {
	if t, ok := names[key]; ok && t.Name != "" {
		return t.Name
	}
	if azure != "" {
		return azure
	}
	if key == healthmodels.DefaultTenant {
		return "Default"
	}
	if healthmodels.IsTenantID(key) {
		return ""
	}
	if r := []rune(key); len(r) > 28 {
		return string(r[:27]) + "…"
	}
	return key
}
