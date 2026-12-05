package operations

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

// MergeRows puts the rows a page changed on top of the rows stored now. base is the stored rows as the page read
// them, mine what the page saves, theirs what is stored. A row (by its type) that the page left alone keeps what is
// stored; one it changed (added, edited, removed) takes the page's version, unless someone else changed it differently
// since: then ok is false and nothing merges. A nil base (the page didn't say) never merges.
func MergeRows(base, mine, theirs []resourcetypes.Type) (merged []resourcetypes.Type, ok bool) {
	if base == nil {
		return nil, false
	}
	index := func(rows []resourcetypes.Type) map[string]resourcetypes.Type {
		m := make(map[string]resourcetypes.Type, len(rows))
		for _, r := range rows {
			m[r.Key()] = r
		}
		return m
	}
	b, m, t := index(base), index(mine), index(theirs)
	keys := map[string]bool{}
	for _, rows := range [][]resourcetypes.Type{base, mine, theirs} {
		for _, r := range rows {
			keys[r.Key()] = true
		}
	}
	// What each key ends as: the page's version when it changed the row, else the stored one
	result := map[string]*resourcetypes.Type{}
	for k := range keys {
		bv, inBase := b[k]
		mv, inMine := m[k]
		tv, inTheirs := t[k]
		pageChanged := inBase != inMine || (inMine && bv != mv)
		theirsChanged := inBase != inTheirs || (inTheirs && bv != tv)
		switch {
		case !pageChanged:
			if inTheirs {
				result[k] = &tv
			}
		case !theirsChanged || (inMine == inTheirs && mv == tv):
			if inMine {
				result[k] = &mv
			}
		default:
			return nil, false
		}
	}
	// Their order, then the rows the page added in its own
	seen := map[string]bool{}
	for _, r := range theirs {
		if v := result[r.Key()]; v != nil {
			merged = append(merged, *v)
		}
		seen[r.Key()] = true
	}
	for _, r := range mine {
		if v := result[r.Key()]; v != nil && !seen[r.Key()] {
			merged = append(merged, *v)
			seen[r.Key()] = true
		}
	}
	return merged, true
}
