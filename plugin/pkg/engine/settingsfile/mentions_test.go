package settingsfile

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMentionModelsAreNamesOrObjectsInAFileAndTheAPI(t *testing.T) {
	src := "teams:\n  - name: Platform team\n    mentions:\n      - tag: Oncall\n        unhealthy: once\n        models:\n          - example-shop\n          - {name: example-shop-payments, source: azure}\n"
	e, errs := Parse("a.yaml", []byte(src))
	if len(errs) != 0 {
		t.Fatalf("%v", errs)
	}
	ms := *e.Teams[0].Entry.Mentions
	if len(ms[0].Models) != 2 || ms[0].Models[0].Name != "example-shop" || ms[0].Models[1].Source != "azure" {
		t.Fatalf("%+v", ms)
	}
	b, _ := json.Marshal(ms[0].Models)
	if string(b) != `["example-shop",{"name":"example-shop-payments","source":"azure"}]` {
		t.Errorf("JSON %s", b)
	}
	var back []MentionModel
	if err := json.Unmarshal(b, &back); err != nil || len(back) != 2 || back[1].Source != "azure" {
		t.Errorf("read back %+v %v", back, err)
	}
}

func TestAMentionNeedsATagAndARule(t *testing.T) {
	for _, c := range []struct{ yaml, want string }{
		{"      - unhealthy: once\n", "tag is required"},
		{"      - tag: x\n", "never mentioned"},
		{"      - tag: x\n        unhealthy: always\n", "unhealthy"},
		{"      - tag: x\n        unhealthy: once\n        match: \"[\"\n", "not a pattern"},
		{"      - tag: x\n        unhealthy: once\n      - tag: X\n        degraded: every\n", "listed twice"},
	} {
		_, errs := Parse("a.yaml", []byte("teams:\n  - name: T\n    mentions:\n"+c.yaml))
		if len(errs) == 0 || !strings.Contains(errs[0].Msg, c.want) {
			t.Errorf("%q: %v", c.yaml, errs)
		}
	}
}
