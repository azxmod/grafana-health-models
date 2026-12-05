package settingsfile

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/settingsfile"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

const mentionsFile = `teams:
  - name: Platform team
    mentions:
      - tag: product and delivery
        models: [online-shop]
        unhealthy: once
        degraded: once
      - tag: Oncall
        unhealthy: every
`

func (x *fixture) chatTags() {
	x.tags = []settingsfile.TagRef{{ID: "t-pd", Name: "Product and Delivery"}, {ID: "t-on", Name: "Oncall"}}
}

func TestMentionsAreAppliedByTagNameWithTheirModelScope(t *testing.T) {
	x := newFixture(t)
	x.chatTags()
	x.write(mentionsFile)
	x.apply()
	team := x.ops().Teams["2"]
	if len(team.Mentions) != 2 || team.Mentions[0].Tag != "t-pd" || team.Mentions[0].Models[0] != "custom/online-shop" || team.Mentions[1].Tag != "t-on" || len(team.Mentions[1].Models) != 0 {
		t.Fatalf("mentions %+v, notes %q", team.Mentions, x.notes())
	}
	if !operations.IsManaged(team.Managed, operations.FieldMentions) {
		t.Errorf("the box is locked by the file: %v", team.Managed)
	}
	rev := x.ops().Rev("team", "2")
	x.later()
	x.apply()
	if x.ops().Rev("team", "2") != rev {
		t.Error("the same file again wrote the team")
	}
}

// A name that fits no tag leaves that entry out with a note; the mention the team has by that name stays while the
// rest of the list is applied.
func TestAMentionWhoseTagIsGoneKeepsItsStoredTagAndIsNoted(t *testing.T) {
	x := newFixture(t)
	x.chatTags()
	x.write(mentionsFile)
	x.apply()
	x.tags = []settingsfile.TagRef{{ID: "t-on", Name: "Oncall"}, {ID: "t-pd2", Name: "Delivery"}} // Product and Delivery was renamed
	x.later()
	x.apply()
	ms := x.ops().Teams["2"].Mentions
	if len(ms) != 2 || ms[0].Tag != "t-pd" || ms[1].Tag != "t-on" || !strings.Contains(x.notes(), `no tag is named "product and delivery"`) {
		t.Errorf("mentions %+v, notes %q", ms, x.notes())
	}
}

func TestAMentionNamingSeveralTagsOrAnUnreadableChatIsNotApplied(t *testing.T) {
	x := newFixture(t)
	x.tags = []settingsfile.TagRef{{ID: "a", Name: "Oncall"}, {ID: "b", Name: "oncall"}}
	x.write("teams:\n  - name: Platform team\n    mentions:\n      - tag: Oncall\n        unhealthy: once\n")
	x.apply()
	if len(x.ops().Teams["2"].Mentions) != 0 || !strings.Contains(x.notes(), "add tagId") {
		t.Errorf("several: %+v, notes %q", x.ops().Teams["2"].Mentions, x.notes())
	}
	x.write("teams:\n  - name: Platform team\n    mentions:\n      - tag: Oncall\n        tagId: b\n        unhealthy: once\n")
	x.apply()
	if ms := x.ops().Teams["2"].Mentions; len(ms) != 1 || ms[0].Tag != "b" {
		t.Errorf("by ID: %+v", ms)
	}
	x.tags, x.problem = nil, "Can't read the team's tags: boom"
	x.later()
	x.apply()
	if ms := x.ops().Teams["2"].Mentions; len(ms) != 1 || ms[0].Tag != "b" || !strings.Contains(x.notes(), "boom") || !operations.IsManaged(x.ops().Teams["2"].Managed, operations.FieldMentions) {
		t.Errorf("unreadable: %+v managed %v notes %q", ms, x.ops().Teams["2"].Managed, x.notes())
	}
}

// A scope whose models no source lists yet is not applied: the tag would otherwise be mentioned for every card.
func TestAMentionScopedToAModelNobodyListsWaits(t *testing.T) {
	x := newFixture(t)
	x.chatTags()
	x.write("teams:\n  - name: Platform team\n    mentions:\n      - tag: Oncall\n        models: [later-shop]\n        unhealthy: once\n")
	x.apply()
	if len(x.ops().Teams["2"].Mentions) != 0 || !strings.Contains(x.notes(), "later-shop") {
		t.Errorf("mentions %+v, notes %q", x.ops().Teams["2"].Mentions, x.notes())
	}
	x.models = append(x.models, [7]string{"custom/later-shop", "later-shop", "default", "", "custom", "", ""})
	x.labels = map[string]string{"custom/later-shop": "later-shop · in online-shop"}
	x.later()
	x.apply()
	if ms := x.ops().Teams["2"].Mentions; len(ms) != 1 || ms[0].Models[0] != "custom/later-shop" {
		t.Errorf("after it appears: %+v", ms)
	}
}

func TestASlackUserGroupAndAMatchPattern(t *testing.T) {
	x := newFixture(t)
	x.tags = []settingsfile.TagRef{{ID: "S0SRE", Name: "SRE"}}
	x.write("teams:\n  - name: Platform team\n    mentions:\n      - tag: sre\n        chat: slack\n        match: \"online-*\"\n        degraded: every\n")
	x.apply()
	ms := x.ops().Teams["2"].Mentions
	if len(ms) != 1 || ms[0].Chat != card.ChatSlack || ms[0].Tag != "S0SRE" || ms[0].Match != "online-*" || ms[0].Rules["Degraded"] != "every" {
		t.Errorf("mentions %+v, notes %q", ms, x.notes())
	}
}
