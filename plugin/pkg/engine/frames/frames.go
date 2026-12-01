// Package frames is a query answer's frames as the engine reads them: each frame's name and its fields' values by
// field name. Whoever runs the query (Grafana's query API in the plugin) parses its answer into them.
//
// Must not import: anything of this module.
package frames

import (
	"fmt"
	"strconv"
)

// Frame is one frame of a datasource query's answer: its name and its fields' values by field name.
type Frame struct {
	Name string
	Cols map[string][]any
	// Labels are the labels of its first labeled field (a numeric series' labels, as firedAlerts has them)
	Labels map[string]string
	// Partial: the answer is missing what a source that failed would have added (meta.custom.partial, as modelList sets it)
	Partial bool
	// Unjudged: the IDs asked about (the query's check) whose absence from the list means nothing (meta.custom.unjudged)
	Unjudged []string
}

// Str is the string at row i of the field, "" when there's none.
func (f Frame) Str(name string, i int) string {
	if i < len(f.Cols[name]) {
		s, _ := f.Cols[name][i].(string)
		return s
	}
	return ""
}

// Cell is the value at row i of the field as text, for comparing rows: a number with two decimals (how the graph
// draws figures), "" when there's none.
func (f Frame) Cell(name string, i int) string {
	if i >= len(f.Cols[name]) || f.Cols[name][i] == nil {
		return ""
	}
	if v, ok := f.Cols[name][i].(float64); ok {
		return strconv.FormatFloat(v, 'f', 2, 64)
	}
	return fmt.Sprint(f.Cols[name][i])
}

// Number is the number at row i of the field, 0 when there's none.
func (f Frame) Number(name string, i int) float64 {
	v, _ := f.Num(name, i)
	return v
}

// Num is the number at row i of the field; false when there's none (a missing or null value).
func (f Frame) Num(name string, i int) (float64, bool) {
	if i < len(f.Cols[name]) {
		v, ok := f.Cols[name][i].(float64)
		return v, ok
	}
	return 0, false
}

// Ptr is the number at row i of the field, nil when there's none.
func (f Frame) Ptr(name string, i int) *float64 {
	if v, ok := f.Num(name, i); ok {
		return &v
	}
	return nil
}

// Bool is the boolean at row i of the field, false when there's none.
func (f Frame) Bool(name string, i int) bool {
	if i < len(f.Cols[name]) {
		b, _ := f.Cols[name][i].(bool)
		return b
	}
	return false
}
