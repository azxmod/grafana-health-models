package changes

import (
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// CatalogChange is a save of one catalog's changes.
type CatalogChange struct {
	// Rows are the changes to store: the page's rows against the shipped ones, or all rows for custom
	Rows []resourcetypes.Type
	// Base are the changes as the page read them; nil: the save replaces them all (an upload, a reset)
	Base []resourcetypes.Type
	// What is the change text for n stored rows
	What func(n int) string
}

// CatalogRows are the changes a catalog's rows make: against the shipped rows for a provider, all rows (trimmed) for
// custom. The counts say what the rows add, change and hide.
func CatalogRows(name string, rows []resourcetypes.Type) ([]resourcetypes.Type, resourcetypes.Counts) {
	if name == resourcetypes.Custom {
		out := make([]resourcetypes.Type, 0, len(rows))
		for _, t := range rows {
			out = append(out, resourcetypes.Type{Type: strings.TrimSpace(t.Type), Name: strings.TrimSpace(t.Name), Icon: t.Icon})
		}
		return out, resourcetypes.Counts{Added: len(out)}
	}
	return resourcetypes.Diff(rows, resourcetypes.ShippedTypes(name))
}

// ApplyCatalog is the rules of a save of a catalog's changes. rev is the document's revision now, read the one the page
// read (nil: no check). A save made from an older revision lands on top when the rows it changed are not rows someone
// else changed since (c.Base); else it is refused with operations.StaleError. Rows equal to the stored ones change
// nothing: the document comes back as it was with an empty text.
func ApplyCatalog(rev int64, read *int64, before operations.Catalog, c CatalogChange, who audit.Auditor) (operations.Catalog, string, error) {
	rows, what := c.Rows, c.What(len(c.Rows))
	if operations.Stale(rev, read, func() bool {
		merged, ok := operations.MergeRows(c.Base, rows, before.Types)
		if ok {
			rows, what = merged, c.What(len(merged))
		}
		return ok
	}) {
		return before, "", operations.StaleError{Last: before.LastChange}
	}
	if slices.Equal(before.Types, rows) {
		return before, "", nil
	}
	return operations.Catalog{Types: rows, LastChange: &ownership.Change{By: who.By, At: who.Now.UTC(), What: what}}, what, nil
}
