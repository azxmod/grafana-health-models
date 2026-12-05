package graph

import (
	"strings"
	"testing"
)

func TestPortalResourceURLTenant(t *testing.T) {
	id := "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/shop"
	tenants := map[string]string{strings.ToLower(id): "11111111-1111-1111-1111-111111111111"}
	if got := portalResourceURL(id, tenants); got != "https://portal.azure.com/#@11111111-1111-1111-1111-111111111111/resource"+id {
		t.Errorf("with the tenant: %s", got)
	}
	if got := portalResourceURL(id, nil); got != "https://portal.azure.com/#resource"+id {
		t.Errorf("without the tenant: %s", got)
	}
}
