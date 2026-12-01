package azurehm

import (
	"strings"
	"testing"
)

// The model list's tenantId and subscriptionId are GUIDs: the recorder's anonymizer replaces them, the same ID by the
// same placeholder, so no real tenant or subscription lands in a recording.
func TestAnonymizerReplacesTenantAndSubscriptionIDs(t *testing.T) {
	a := newAnonymizer()
	row := `{"id":"/subscriptions/aaaaaaaa-1111-2222-3333-444444444444/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/m",` +
		`"tenantId":"bbbbbbbb-1111-2222-3333-444444444444","subscriptionId":"AAAAAAAA-1111-2222-3333-444444444444"}`
	got := a.text(row)
	for _, real := range []string{"aaaaaaaa", "bbbbbbbb"} {
		if strings.Contains(strings.ToLower(got), real) {
			t.Fatalf("a real ID is left: %s", got)
		}
	}
	if !strings.Contains(got, `"tenantId":"00000000-0000-0000-0000-000000000002"`) ||
		strings.Count(got, "00000000-0000-0000-0000-000000000001") != 2 {
		t.Errorf("placeholders are not consistent: %s", got)
	}
}
