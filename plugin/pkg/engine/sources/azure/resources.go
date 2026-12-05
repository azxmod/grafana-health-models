package azurehm

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// EntityResource returns the entity's Azure resource and its ARM type; "", "" without one (or when its ID isn't
// a resource's).
func (s *Service) EntityResource(e healthmodels.Entity) (id, resourceType string) {
	g := e.Properties.SignalGroups.AzureResource
	if g == nil || g.AzureResourceID == "" {
		return "", ""
	}
	if t := armType(g.AzureResourceID); t != "" {
		return g.AzureResourceID, t
	}
	return "", ""
}

// armType is the type of an Azure resource ID, as ARM names it: the provider namespace and each type down to the
// resource, "Microsoft.Sql/servers/databases" for a database. "" when the ID isn't a resource's.
func armType(id string) string {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	// …/providers/<ns>/<type>/<name>[/<type>/<name>]…; the last providers segment, for extension resources
	p := -1
	for i, s := range parts {
		if strings.EqualFold(s, "providers") {
			p = i
		}
	}
	if p < 0 {
		return ""
	}
	rest := parts[p+1:]
	if len(rest) < 3 || len(rest)%2 != 1 {
		return ""
	}
	types := []string{rest[0]}
	for i := 1; i < len(rest); i += 2 {
		types = append(types, rest[i])
	}
	return strings.Join(types, "/")
}

// nestedRefPattern is an Azure resource entity's resource ID when it is another health model (Microsoft's
// "Nested health models"): the model's ID, or, when the reference picks one of its entities instead of its root,
// that entity under it.
var nestedRefPattern = regexp.MustCompile(`(?i)^(/subscriptions/[0-9a-f-]+/resourceGroups/[\w.()-]{1,90}/providers/Microsoft\.CloudHealth/healthmodels/[a-zA-Z][a-zA-Z0-9-]{1,42}[a-zA-Z0-9])(?:/entities/([a-zA-Z0-9][a-zA-Z0-9-]{1,258}[a-zA-Z0-9]))?$`)

// NestedModel is the health model an entity nests (its Azure resource is a health model), with the referenced
// entity when it isn't the root; "" for other entities. Azure carries the nested model's (root) state in an
// external signal it adds to the entity (nestedhealthmodel-<GUID>).
func (s *Service) NestedModel(e healthmodels.Entity) (modelID, entity string) {
	g := e.Properties.SignalGroups.AzureResource
	if g == nil {
		return "", ""
	}
	m := nestedRefPattern.FindStringSubmatch(g.AzureResourceID)
	if m == nil {
		return "", ""
	}
	return m[1], m[2]
}

// ResourceTenants returns each resource's Microsoft Entra tenant, by lower-cased resource ID, from Resource Graph,
// so portal links open in the resource's directory. IDs that aren't plain resource IDs are skipped (they're
// inlined into the query), and resources the identity can't see are missing from the result.
func (s *Service) ResourceTenants(ctx context.Context, ids []string) (map[string]string, error) {
	// A resource's tenant doesn't change: what was read is kept for an hour, so a viewer's entity view asks Resource
	// Graph only for resources it hasn't seen
	tenants := map[string]string{}
	var quoted []string
	now := s.now()
	for _, id := range ids {
		if !resourceIDPattern.MatchString(id) {
			continue
		}
		low := strings.ToLower(id)
		if t, ok := s.tenants.get(low, now); ok {
			tenants[low] = t
			continue
		}
		quoted = append(quoted, fmt.Sprintf("'%s'", low))
	}
	if len(quoted) == 0 {
		return tenants, nil
	}
	rows, err := azure.ResourceGraph[struct {
		ID       string `json:"id"`
		TenantID string `json:"tenantId"`
	}](ctx, s.client, fmt.Sprintf("resources | where tolower(id) in (%s) | project id, tenantId", strings.Join(quoted, ", ")))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		low := strings.ToLower(r.ID)
		tenants[low] = r.TenantID
		s.tenants.put(low, r.TenantID, now, time.Hour)
	}
	return tenants, nil
}

// tenantsMax is how many resources' tenants are kept: one per resource ID, more than any other cache holds.
const tenantsMax = 5000

// Azure Resource Health: https://learn.microsoft.com/rest/api/resourcehealth/
const resourceHealthAPIVersion = "2025-05-01"

// Only plain resource IDs, so the request can't reach other ARM paths: no query string, fragment or "..".
var resourceIDPattern = regexp.MustCompile(`(?i)^/subscriptions/[0-9a-f-]+/resourceGroups/[\w.()-]{1,90}/providers/[a-z0-9.]+(/[\w()-]+(\.[\w()-]+)*)+$`)

// ResourceHealthEvents returns a resource's availability transitions and impacting events between from
// and to, newest first. Resource Health keeps about 30 days.
func (s *Service) ResourceHealthEvents(ctx context.Context, resourceID string, from, to time.Time) ([]healthmodels.ResourceHealthEvent, error) {
	if !resourceIDPattern.MatchString(resourceID) {
		return nil, fmt.Errorf("invalid Azure resource ID %q", resourceID)
	}
	if !s.resourceHealthCoversType(armType(resourceID)) {
		return nil, healthmodels.ErrResourceHealthUnsupported
	}
	// The API lists every event it keeps in one call whatever the range, so the call is made once, when a window that
	// isn't settled (or isn't in the store) needs it, and fills all the windows of the read
	var (
		once    sync.Once
		all     []healthmodels.ResourceHealthEvent
		listErr error
	)
	list := func() ([]healthmodels.ResourceHealthEvent, error) {
		once.Do(func() {
			all, listErr = listAll[healthmodels.ResourceHealthEvent](ctx, s, resourceID+"/providers/Microsoft.ResourceHealth/availabilityStatuses?api-version="+resourceHealthAPIVersion)
		})
		return all, listErr
	}
	key := healthmodels.SettledKey{Source: sourceName, Entity: resourceID, Kind: healthmodels.SettledResourceHealth}
	read, _, err := healthmodels.ReadSettled(ctx, s.settled, key, healthmodels.AlignedSlots(from, to, resourceHealthWindow), s.now().Add(-s.Settle), 1,
		func(ctx context.Context, sl healthmodels.Slot) ([]healthmodels.ResourceHealthEvent, bool, error) {
			events, err := list()
			if err != nil {
				return nil, false, err
			}
			var in []healthmodels.ResourceHealthEvent
			for _, e := range events {
				if t := e.Properties.OccurredTime; !t.Before(sl.Start) && t.Before(sl.End) {
					in = append(in, e)
				}
			}
			return in, true, nil
		})
	if err != nil {
		if unsupportedByResourceHealth(err) {
			s.rhUnsupported.put(strings.ToLower(armType(resourceID)), struct{}{}, s.now(), rhUnsupportedTTL)
			return nil, healthmodels.ErrResourceHealthUnsupported
		}
		return nil, err
	}
	var events []healthmodels.ResourceHealthEvent
	for _, in := range read {
		for _, e := range in {
			if t := e.Properties.OccurredTime; !t.Before(from) && !t.After(to) {
				events = append(events, e)
			}
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].Properties.OccurredTime.After(events[j].Properties.OccurredTime)
	})
	return events, nil
}

// resourceHealthWindow is how long a stored window of a resource's Resource Health events is: a day, aligned to the epoch.
const resourceHealthWindow = 24 * time.Hour

// ResourceHealthCovers is whether Resource Health can have events for the entity: it has an Azure resource whose type
// Resource Health covers. A health model (an entity that nests one) and the types Resource Health refused are out.
func (s *Service) ResourceHealthCovers(e healthmodels.Entity) bool {
	id, typ := s.EntityResource(e)
	if id == "" {
		return false
	}
	if m, _ := s.NestedModel(e); m != "" {
		return false
	}
	return s.resourceHealthCoversType(typ)
}

func (s *Service) resourceHealthCoversType(typ string) bool {
	return !strings.EqualFold(typ, "Microsoft.CloudHealth/healthmodels") && !s.hasUnsupported(typ)
}

// unsupportedByResourceHealth is whether Resource Health answered that it doesn't cover the resource's type: 422
// UnsupportedResourceType, or the other codes it uses for a type or provider it doesn't know.
func unsupportedByResourceHealth(err error) bool {
	var armErr *azure.Error
	if !errors.As(err, &armErr) {
		return false
	}
	switch strings.ToLower(armErr.Code) {
	case "unsupportedresourcetype", "resourcetypenotsupported", "noregisteredproviderfound", "invalidresourcetype":
		return true
	}
	return false
}

// rhUnsupportedTTL is how long a resource type Resource Health refused is remembered, so the next pick doesn't ask again.
const rhUnsupportedTTL = time.Hour

// hasUnsupported is whether Resource Health refused the resource type lately.
func (s *Service) hasUnsupported(typ string) bool {
	_, refused := s.rhUnsupported.get(strings.ToLower(typ), s.now())
	return refused
}
