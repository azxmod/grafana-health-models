package core

import (
	"encoding/json"
	"testing"
)

func TestParseQueryExpandModeAndAllEntity(t *testing.T) {
	for raw, want := range map[string]ExpandMode{
		`"all"`: ExpandAll, `"All"`: ExpandAll, `"Failing path"`: ExpandFailing, `"failing"`: ExpandFailing,
		`"Off"`: "", `false`: "", `true`: "", `""`: "",
	} {
		q, err := ParseQuery(json.RawMessage(`{"queryType":"graph","modelId":"m","expandNested":` + raw + `}`))
		if err != nil || q.ExpandNested != want {
			t.Errorf("expandNested %s = %q (%v), want %q", raw, q.ExpandNested, err, want)
		}
	}
	q, _ := ParseQuery(json.RawMessage(`{"queryType":"alerts","modelId":"m","entity":"*"}`))
	if q.Entity != "" {
		t.Errorf("the All value is entity %q, want none", q.Entity)
	}
}
