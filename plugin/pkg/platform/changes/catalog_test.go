package changes

import (
	"errors"
	"fmt"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func rowsText(n int) string { return fmt.Sprintf("%d rows", n) }

func tp(key, name string) resourcetypes.Type { return resourcetypes.Type{Type: key, Name: name} }

func TestApplyCatalogStampsTheChange(t *testing.T) {
	got, what, err := ApplyCatalog(3, ptr(int64(3)), operations.Catalog{}, CatalogChange{Rows: []resourcetypes.Type{tp("a", "A")}, What: rowsText}, who)
	if err != nil || what != "1 rows" || len(got.Types) != 1 || got.LastChange == nil || got.LastChange.By != "alice" || got.LastChange.What != what {
		t.Fatalf("got %+v, %q, %v", got, what, err)
	}
}

func TestApplyCatalogSameRowsChangeNothing(t *testing.T) {
	before := operations.Catalog{Types: []resourcetypes.Type{tp("a", "A")}, LastChange: &ownership.Change{By: "bob"}}
	got, what, err := ApplyCatalog(1, nil, before, CatalogChange{Rows: []resourcetypes.Type{tp("a", "A")}, What: rowsText}, who)
	if err != nil || what != "" || got.LastChange.By != "bob" {
		t.Fatalf("got %+v, %q, %v", got, what, err)
	}
}

func TestApplyCatalogStaleSaveIsRefusedOrMerged(t *testing.T) {
	// Someone else added b since the page read [a]; the page now adds c
	stored := operations.Catalog{Types: []resourcetypes.Type{tp("a", "A"), tp("b", "B")}, LastChange: &ownership.Change{By: "bob"}}
	base := []resourcetypes.Type{tp("a", "A")}
	got, what, err := ApplyCatalog(5, ptr(int64(4)), stored, CatalogChange{Rows: []resourcetypes.Type{tp("a", "A"), tp("c", "C")}, Base: base, What: rowsText}, who)
	if err != nil || len(got.Types) != 3 || what != "3 rows" {
		t.Fatalf("a save of rows nobody else touched merges: got %+v, %q, %v", got, what, err)
	}
	// Both changed row a differently: refused with who changed it last
	_, _, err = ApplyCatalog(5, ptr(int64(4)), operations.Catalog{Types: []resourcetypes.Type{tp("a", "Other")}, LastChange: &ownership.Change{By: "bob"}},
		CatalogChange{Rows: []resourcetypes.Type{tp("a", "Mine")}, Base: base, What: rowsText}, who)
	var stl operations.StaleError
	if !errors.As(err, &stl) || stl.Last == nil || stl.Last.By != "bob" {
		t.Fatalf("want StaleError by bob, got %v", err)
	}
	// An upload (no base) never merges
	_, _, err = ApplyCatalog(5, ptr(int64(4)), stored, CatalogChange{Rows: []resourcetypes.Type{tp("z", "Z")}, What: rowsText}, who)
	if !errors.As(err, &stl) {
		t.Fatalf("a replace from an older revision is stale, got %v", err)
	}
}

func TestCatalogRowsForCustomTrimsAndCountsAll(t *testing.T) {
	rows, counts := CatalogRows(resourcetypes.Custom, []resourcetypes.Type{tp(" x ", " X ")})
	if len(rows) != 1 || rows[0].Type != "x" || rows[0].Name != "X" || counts.Added != 1 {
		t.Fatalf("got %+v %+v", rows, counts)
	}
}
