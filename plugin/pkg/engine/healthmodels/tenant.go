package healthmodels

import (
	"regexp"
	"strings"
)

// DefaultTenant is the key the models without a tenant are shown under (the Tenants tab names it).
const DefaultTenant = "default"

// MaxTenantKey is the longest tenant key a custom model's file may name.
const MaxTenantKey = 128

var guid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// TenantKey is the key a tenant is known by: trimmed, and an ID (a GUID) in lower case, so a custom model that joins
// an Azure tenant by its ID matches whatever case it is written in. "" stays "": the Default tenant.
func TenantKey(s string) string {
	s = strings.TrimSpace(s)
	if guid.MatchString(s) {
		return strings.ToLower(s)
	}
	return s
}

// IsTenantID is whether the key is a tenant ID (a GUID, as Azure's tenants are) rather than a name a person wrote.
func IsTenantID(key string) bool { return guid.MatchString(key) }

// SubscriptionOf is the Azure subscription ID of the model ("" for a source that has none).
func (m Model) SubscriptionOf() string {
	if m.ScopeLabel == "Subscription" {
		return m.Scope
	}
	return ""
}

// TenantOf is the key a model is filtered and named by: its tenant, or DefaultTenant.
func (m Model) TenantOf() string {
	if m.Tenant == "" {
		return DefaultTenant
	}
	return m.Tenant
}
