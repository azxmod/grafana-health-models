package healthmodels

import "testing"

func TestTenantKeyAndTenantOf(t *testing.T) {
	for in, want := range map[string]string{
		"":                                     "",
		"  aws-prod ":                          "aws-prod",
		"Shop AWS":                             "Shop AWS",
		"AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
	} {
		if got := TenantKey(in); got != want {
			t.Errorf("TenantKey(%q) = %q; want %q", in, got, want)
		}
	}
	if got := (Model{}).TenantOf(); got != DefaultTenant {
		t.Errorf("no tenant: %q", got)
	}
	if got := (Model{Tenant: "aws-prod"}).TenantOf(); got != "aws-prod" {
		t.Errorf("tenant: %q", got)
	}
}
