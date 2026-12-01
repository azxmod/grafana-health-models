package settings

import (
	"testing"
	"time"
)

func TestReopenWithin(t *testing.T) {
	for in, want := range map[string]time.Duration{
		`{}`:                      DefaultReopenWithin,
		`{"reopenWithin":5}`:      5 * time.Minute,
		`{"reopenWithin":"15"}`:   15 * time.Minute,
		`{"reopenWithin":" 20 "}`: 20 * time.Minute,
		`{"reopenWithin":0}`:      -1,
		`{"reopenWithin":""}`:     DefaultReopenWithin,
		`{"reopenWithin":"x"}`:    DefaultReopenWithin,
		`{"reopenWithin":-3}`:     DefaultReopenWithin,
		`{"reopenWithin":99999}`:  DefaultReopenWithin,
	} {
		if got := ReopenWithin([]byte(in)); got != want {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}
