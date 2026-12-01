package appdata

import (
	"encoding/json"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

// The operations' catalogs become the effective set the cards' lookup reads.
func TestTypeSetIsTheShippedRowsWithTheChangesOnTop(t *testing.T) {
	var s AppSettings
	doc := `{"catalogs":{"azure":{"types":[{"type":"Microsoft.Storage/storageAccounts","name":"Blob storage","icon":"database"},
		{"type":"Microsoft.Cache/redis","hidden":true}]},"custom":{"types":[{"type":"shop/queue-worker","name":"Queue worker","icon":"envelope"}]}}}`
	if err := json.Unmarshal([]byte(doc), &s); err != nil {
		t.Fatal(err)
	}
	set := s.TypeSet()
	for typ, want := range map[string]string{
		"Microsoft.Storage/storageAccounts": "Blob storage",
		"Microsoft.Cache/redis":             "Redis", // hidden: the fallback
		"shop/queue-worker":                 "Queue worker",
		"Microsoft.Web/sites":               "App Service",
	} {
		if name, _ := resourcetypes.Lookup(typ, set); name != want {
			t.Errorf("%s = %q, want %q", typ, name, want)
		}
	}
	if name, _ := resourcetypes.Lookup("Microsoft.Storage/storageAccounts", AppSettings{}.TypeSet()); name != "Storage account" {
		t.Errorf("without changes = %q", name)
	}
}
