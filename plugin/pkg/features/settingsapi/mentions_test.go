package settingsapi

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
)

const mentionBody = `{"mentions":[{"tag":"product and delivery","models":["online-shop"],"unhealthy":"once","degraded":"once"},{"tag":"Oncall","match":"hm-*","unhealthy":"every"}]}`

func (x *fixture) chatTags() {
	x.tags = []settingsfile.TagRef{{ID: "t-pd", Name: "Product and Delivery"}, {ID: "t-on", Name: "Oncall"}, {ID: "t-a", Name: "Twin"}, {ID: "t-b", Name: "twin"}}
}

// A mention names its tag, which the plugin looks up in the chat (case ignored) and stores by ID with the model scope;
// GET answers the form that was sent.
func TestAMentionIsDeclaredByTagNameAndModelScope(t *testing.T) {
	x := newFixture(t)
	x.chatTags()
	x.must("PUT", "/teams/Platform%20team", mentionBody, 200)
	ms := x.ops.Get().Teams["2"].Mentions
	if len(ms) != 2 || ms[0].Tag != "t-pd" || ms[0].Name != "Product and Delivery" || len(ms[0].Models) != 1 || ms[0].Models[0] != "custom/online-shop" ||
		ms[0].Rules["Unhealthy"] != "once" || ms[1].Tag != "t-on" || ms[1].Match != "hm-*" || ms[1].Rules["Unhealthy"] != "every" || ms[1].Rules["Degraded"] != "" {
		t.Fatalf("stored %+v", ms)
	}
	if got := x.must("GET", "/teams/Platform%20team", "", 200); !sameJSON(t, got, mentionBody) {
		t.Errorf("GET %s\nwant %s", got, mentionBody)
	}
	rev := x.ops.Get().Rev("team", "2")
	x.must("PUT", "/teams/Platform%20team", mentionBody, 200)
	if x.ops.Get().Rev("team", "2") != rev {
		t.Error("the same body again wrote the team")
	}
}

func TestAMentionWithoutOneTagIsRefusedAndSaysWhich(t *testing.T) {
	x := newFixture(t)
	x.chatTags()
	if code, out := x.admin("PUT", "/teams/Platform%20team", `{"mentions":[{"tag":"Nobody","unhealthy":"once"}]}`); code != 400 || !strings.Contains(out, `Nobody`) {
		t.Errorf("no tag: %d %s", code, out)
	}
	if code, out := x.admin("PUT", "/teams/Platform%20team", `{"mentions":[{"tag":"twin","unhealthy":"once"}]}`); code != 400 || !strings.Contains(out, "t-a") || !strings.Contains(out, "tagId") {
		t.Errorf("two tags: %d %s", code, out)
	}
	x.must("PUT", "/teams/Platform%20team", `{"mentions":[{"tag":"twin","tagId":"t-b","unhealthy":"once"}]}`, 200)
	if ms := x.ops.Get().Teams["2"].Mentions; len(ms) != 1 || ms[0].Tag != "t-b" {
		t.Errorf("by ID: %+v", ms)
	}
	x.problem, x.tags = "Set the team's Teams channel first", nil
	if code, out := x.admin("PUT", "/teams/Platform%20team", `{"mentions":[{"tag":"Oncall","unhealthy":"once"}]}`); code != 502 || !strings.Contains(out, "channel first") {
		t.Errorf("no list: %d %s", code, out)
	}
	if code, _ := x.admin("PUT", "/teams/Platform%20team", `{"mentions":[{"tag":"Oncall","models":["no-such-model"],"unhealthy":"once"}]}`); code != 404 && code != 400 {
		t.Errorf("a model nobody lists: %d", code)
	}
}

func TestTheLockFlagLocksTheMentions(t *testing.T) {
	x := newFixture(t)
	x.chatTags()
	x.must("PUT", "/teams/Platform%20team?lock=true", mentionBody, 200)
	if !x.ops.Get().Teams["2"].API.Locks("mentions") {
		t.Fatalf("not locked: %+v", x.ops.Get().Teams["2"].API)
	}
	x.must("PUT", "/teams/Platform%20team", `{"mentions":[]}`, 200)
	if len(x.ops.Get().Teams["2"].Mentions) != 0 {
		t.Error("an empty list clears them")
	}
}
