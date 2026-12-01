package settingsapi

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// The form of a declared setting. The plugin normalizes what a PUT gives (a filter left out is all, a pasted channel link is
// its ID, entity names take the model's casing, every entity is the word all, an empty value is nothing). A provider that
// compares what it sent with what GET answers would see a change at every plan, so GET answers a declared key in the form
// the PUT gave, for as long as the current value is what that form made (Declared.Norm); once the value differs (it was
// changed on a page) GET answers the current value, in the normalized form.

const none = "null"

// declared is what a PUT declares for the document: the keys it names and their forms (Norm is set in the same change).
func declared(b body, names map[string]string, lock bool) *operations.Declared {
	d := &operations.Declared{Locked: lock, Form: map[string]json.RawMessage{}}
	for _, k := range slices.Sorted(maps.Keys(names)) {
		if !b.keys[k] {
			continue
		}
		d.Fields = append(d.Fields, names[k])
		if names[k] == operations.FieldWorkflow {
			continue // a secret: no form
		}
		d.Form[k] = b.raw[k]
	}
	slices.Sort(d.Fields)
	return d
}

// asMap is a value as its JSON keys.
func asMap(v any) map[string]json.RawMessage {
	raw, _ := json.Marshal(v)
	out := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// normOf is what GET answers now for each declared key but the Workflow link: its normalized value, null for none.
func normOf(cur map[string]json.RawMessage, d *operations.Declared, names map[string]string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, f := range names {
		if !d.Has(f) || f == operations.FieldWorkflow {
			continue
		}
		if v, ok := cur[k]; ok {
			out[k] = v
		} else {
			out[k] = json.RawMessage(none)
		}
	}
	return out
}

// shape is the object as GET answers it: each declared key in the form the PUT gave while the value is what it made,
// else its current value; a key with no value answers nothing.
func shape(cur map[string]json.RawMessage, d *operations.Declared, names map[string]string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, f := range names {
		if !d.Has(f) {
			continue
		}
		now, has := cur[k]
		if f != operations.FieldWorkflow {
			if form, ok := d.Form[k]; ok {
				if was, ok := d.Norm[k]; ok && sameValue(was, now, has) {
					out[k] = form
					continue
				}
			}
		}
		if has {
			out[k] = now
		}
	}
	return out
}

func sameValue(was, now json.RawMessage, has bool) bool {
	if !has {
		now = json.RawMessage(none)
	}
	return bytes.Equal(was, now)
}

func mapsEqual(a, b map[string]json.RawMessage) bool {
	return maps.EqualFunc(a, b, func(x, y json.RawMessage) bool { return bytes.Equal(x, y) })
}
