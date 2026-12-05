package resourcetypes

import (
	"fmt"
	"strings"
)

// Effective is the shipped rows with the changes on top: an edited row keeps the change's name and icon, a hidden one
// stays in its place as {Type, Hidden}, a change with no shipped row is an added row (after the shipped ones, in the
// changes' order). A tombstone without a shipped row is dropped. Custom has no shipped rows: pass nil.
func Effective(shipped, changes []Type) []Type {
	byKey := map[string]Type{}
	for _, c := range changes {
		byKey[c.Key()] = c
	}
	out := make([]Type, 0, len(shipped)+len(changes))
	have := map[string]bool{}
	for _, s := range shipped {
		have[s.Key()] = true
		c, changed := byKey[s.Key()]
		switch {
		case !changed:
			out = append(out, s)
		case c.Hidden:
			out = append(out, Type{Type: s.Type, Hidden: true})
		default:
			out = append(out, Type{Type: s.Type, Name: c.Name, Icon: c.Icon})
		}
	}
	for _, c := range changes {
		if !have[c.Key()] && !c.Hidden {
			out = append(out, Type{Type: c.Type, Name: c.Name, Icon: c.Icon})
			have[c.Key()] = true
		}
	}
	return out
}

// NothingToHide lists the hidden rows of a provider catalog whose type isn't shipped (a validation problem of a
// save or an upload; Parse can't check it, as the shipped files are parsed with it).
func NothingToHide(name string, rows []Type) []string {
	shipped := map[string]bool{}
	for _, s := range ShippedTypes(name) {
		shipped[s.Key()] = true
	}
	var out []string
	for i, r := range rows {
		if r.Hidden && name != Custom && !shipped[r.Key()] {
			out = append(out, fmt.Sprintf("types[%d] %s: nothing shipped to hide", i, strings.TrimSpace(r.Type)))
		}
	}
	return out
}

// Counts say what a file changes against the shipped rows (the upload preview).
type Counts struct {
	// Renamed are the shipped rows whose name or icon differ
	Renamed int `json:"renamed"`
	// Added are the rows the shipped list lacks
	Added int `json:"added"`
	// Hidden are the shipped rows the file hides
	Hidden int `json:"hidden"`
	// Equal are the rows dropped for being the shipped row
	Equal int `json:"equal"`
}

// Diff is the changes a file's rows make against the shipped ones: the rows that differ or are new, and the hidden
// shipped rows as tombstones. Rows equal to a shipped row are dropped (counted), rows the file lacks change nothing, a
// tombstone for a type that isn't shipped is dropped. For custom (no shipped rows) every row is an added one.
func Diff(file, shipped []Type) ([]Type, Counts) {
	by := map[string]Type{}
	for _, s := range shipped {
		by[s.Key()] = s
	}
	var out []Type
	var n Counts
	for _, f := range file {
		s, isShipped := by[f.Key()]
		switch {
		case f.Hidden && isShipped:
			out = append(out, Type{Type: s.Type, Hidden: true})
			n.Hidden++
		case f.Hidden:
		case !isShipped:
			out = append(out, Type{Type: strings.TrimSpace(f.Type), Name: strings.TrimSpace(f.Name), Icon: f.Icon})
			n.Added++
		case strings.TrimSpace(f.Name) == s.Name && f.Icon == s.Icon:
			n.Equal++
		default:
			out = append(out, Type{Type: s.Type, Name: strings.TrimSpace(f.Name), Icon: f.Icon})
			n.Renamed++
		}
	}
	return out, n
}

// Changes are the stored changes tidied against the shipped rows (Download my changes): rows equal to the shipped
// row and tombstones without one are dropped.
func Changes(shipped, changes []Type) []Type {
	out, _ := Diff(changes, shipped)
	return out
}

// Set is the effective catalogs as one lookup by type (lower case). The catalogs are disjoint (CatalogOf), so
// order doesn't matter. A hidden type is in it with Hidden set.
type Set map[string]Type

// Build is the effective catalogs from the stored changes by catalog name; no changes: the shipped rows.
func Build(changes map[string][]Type) Set {
	s := Set{}
	for _, name := range Names {
		for _, t := range Effective(ShippedTypes(name), changes[name]) {
			s[t.Key()] = t
		}
	}
	return s
}

var defaults = Build(nil)
