package azurehm

import (
	"context"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// tenantNamesVersion is the API version of Tenants - List (https://learn.microsoft.com/rest/api/resources/tenants/list).
const tenantNamesVersion = "2022-12-01"

// tenantNamesTTL is how long the names read are kept; a failed read is kept for a shorter time, so an identity that may
// not list tenants is not asked on every page.
const (
	tenantNamesKey    = "names"
	tenantNamesTTL    = time.Hour
	tenantNamesFailed = 10 * time.Minute
)

// TenantNames is the display name of each tenant the identity can see, by tenant ID in lower case (ARM: GET /tenants).
// The call is best effort: a tenant it doesn't return (a delegated one, say) has no name, and an error is an empty
// answer, never a failure of the page that asked.
func (s *Service) TenantNames(ctx context.Context) (map[string]string, error) {
	if names, ok := s.tenantNames.get(tenantNamesKey, s.now()); ok {
		return names, nil
	}
	// Callers asking at once share one read
	v, _, _ := s.flights.Do("tenantNames", func() (any, error) { return s.readTenantNames(ctx), nil })
	return v.(map[string]string), nil
}

// readTenantNames asks ARM for the names and keeps what it answered; a failure keeps what was read, for less time.
func (s *Service) readTenantNames(ctx context.Context) map[string]string {
	names := map[string]string{}
	ttl := tenantNamesTTL
	next := "/tenants?api-version=" + tenantNamesVersion
	for page := 0; next != "" && page < 5; page++ {
		var out struct {
			Value []struct {
				TenantID    string `json:"tenantId"`
				DisplayName string `json:"displayName"`
			} `json:"value"`
			NextLink string `json:"nextLink"`
		}
		if err := s.client.Do(ctx, "GET", next, nil, &out); err != nil {
			ttl = tenantNamesFailed
			break
		}
		for _, t := range out.Value {
			if t.DisplayName = strings.TrimSpace(t.DisplayName); t.DisplayName != "" {
				names[healthmodels.TenantKey(t.TenantID)] = t.DisplayName
			}
		}
		next = out.NextLink
	}
	s.tenantNames.put(tenantNamesKey, names, s.now(), ttl)
	return names
}
