package format

import (
	"strings"
	"testing"
)

func TestModelTenant(t *testing.T) {
	parse := func(tenant string) (*Model, []Error) {
		return Parse("shop.yaml", []byte(strings.Replace(shop, "name: shop\ntags:", "name: shop\n"+tenant+"tags:", 1)))
	}
	if m, errs := parse(""); len(errs) > 0 || m.Model.Tenant != "" || m.Model.TenantOf() != "default" {
		t.Errorf("no tenant: %v", errs)
	}
	if m, errs := parse("tenant: ' aws-prod '\n"); len(errs) > 0 || m.Model.Tenant != "aws-prod" {
		t.Errorf("trimmed key: %v", errs)
	}
	if m, errs := parse("tenant: AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE\n"); len(errs) > 0 || m.Model.Tenant != "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" {
		t.Errorf("an Azure tenant ID joins in lower case: %v", errs)
	}
	for name, tenant := range map[string]string{"blank": "tenant: '  '\n", "too long": "tenant: " + strings.Repeat("a", 129) + "\n"} {
		if _, errs := parse(tenant); len(errs) == 0 || !strings.Contains(errs[0].Error(), "tenant") {
			t.Errorf("%s: %v", name, errs)
		}
	}
}
