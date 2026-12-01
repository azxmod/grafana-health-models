package format

import (
	"strings"
	"testing"
)

func TestParseResourceType(t *testing.T) {
	with := func(v string) string {
		return strings.Replace(shop, "    icon: UserFlow\n", "    icon: UserFlow\n    resourceType: "+v+"\n", 1)
	}
	m, errs := Parse("shop.yaml", []byte(with("' AWS::S3::Bucket '")))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if got := m.Entities[1].Properties.ResourceType; got != "AWS::S3::Bucket" {
		t.Errorf("resourceType = %q", got)
	}
	// A type no catalog has is accepted: the catalogs change at run time
	if _, errs := Parse("shop.yaml", []byte(with("Contoso.Widgets/gadgets"))); len(errs) > 0 {
		t.Errorf("unknown type: %v", errs)
	}
	for name, v := range map[string]string{"blank": "'  '", "control": `"a\tb"`} {
		_, errs := Parse("shop.yaml", []byte(with(v)))
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "entities[1].resourceType") {
			t.Errorf("%s: %v", name, errs)
		}
	}
}
