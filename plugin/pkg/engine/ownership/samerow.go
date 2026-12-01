package ownership

import (
	"slices"
	"time"
)

// SameRow is whether two subscription rows say the same (nil: no row), when the page read one and the model has one.
func SameRow(a, b *Subscription) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.At, y.At = time.Time{}, time.Time{}
	x.Entities, y.Entities = slices.Clone(x.Entities), slices.Clone(y.Entities) // sorted below: not the callers' slices
	slices.Sort(x.Entities)
	slices.Sort(y.Entities)
	if x.Kind == "" {
		x.Kind = KindAssigned
	}
	if y.Kind == "" {
		y.Kind = KindAssigned
	}
	if x.Filter == FilterAll {
		x.Filter = ""
	}
	if y.Filter == FilterAll {
		y.Filter = ""
	}
	return x.Kind == y.Kind && x.All == y.All && x.Filter == y.Filter && x.Channel == y.Channel && slices.Equal(x.Entities, y.Entities)
}
