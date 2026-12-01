package settings

import "testing"

func TestParseFlapChanges(t *testing.T) {
	for js, want := range map[string]int{
		``:                           DefaultFlapChanges,
		`{}`:                         DefaultFlapChanges,
		`{"flappingChanges":10}`:     10,
		`{"flappingChanges":"8"}`:    8,
		`{"flappingChanges":""}`:     DefaultFlapChanges,
		`{"flappingChanges":"x"}`:    DefaultFlapChanges,
		`{"flappingChanges":1}`:      DefaultFlapChanges,
		`{"flappingChanges":"-3"}`:   DefaultFlapChanges,
		`{"flappingChanges":" 12 "}`: 12,
	} {
		if got := FlapChanges([]byte(js)); got != want {
			t.Errorf("%q: %d, want %d", js, got, want)
		}
	}
}
