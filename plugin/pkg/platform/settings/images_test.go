package settings

import "testing"

func TestImagesLinked(t *testing.T) {
	for _, tc := range []struct {
		json         string
		teams, email bool
		bad          bool
	}{
		{`{}`, false, false, false},
		{`{"teamsImages":"linked"}`, true, false, false},
		{`{"emailImages":" Linked "}`, false, true, false},
		{`{"teamsImages":"embedded","emailImages":"-"}`, false, false, false},
		{`{"teamsImages":"sideways","emailImages":"linked"}`, false, true, true},
		{`not json`, false, false, false},
	} {
		teams, email, err := ImagesLinked([]byte(tc.json))
		if teams != tc.teams || email != tc.email || (err != nil) != tc.bad {
			t.Errorf("%s: teams %v email %v err %v, want %v %v bad %v", tc.json, teams, email, err, tc.teams, tc.email, tc.bad)
		}
	}
}
