package changes

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func TestChannelGroup(t *testing.T) {
	g := "0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0"
	link := "https://teams.microsoft.com/l/channel/19%3Aabc%40thread.tacv2/Alerts?groupId=" + g + "&tenantId=x"
	if got := channelGroup(link); got != g {
		t.Errorf("link: %q", got)
	}
	for _, in := range []string{"19:abc@thread.tacv2", "https://teams.microsoft.com/l/channel/x/y?groupId=nope", ""} {
		if got := channelGroup(in); got != "" {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestCleanMentions(t *testing.T) {
	got, err := cleanMentions([]card.Mention{
		{Tag: " a ", Name: "oncall", Rules: map[string]string{"Unhealthy": "once", "Degraded": "off"}},
		{Tag: "a", Name: "oncall", Rules: map[string]string{"Unhealthy": "every"}}, // twice: the first stays
		{Tag: "b", Name: "none", Rules: map[string]string{"Unhealthy": ""}},        // no rule: dropped
	})
	if err != nil || len(got) != 1 || got[0].Tag != "a" || len(got[0].Rules) != 1 || got[0].Rules["Unhealthy"] != "once" {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, bad := range []card.Mention{
		{Tag: "a", Name: "x", Rules: map[string]string{"Healthy": "once"}},
		{Tag: "a", Name: "x", Rules: map[string]string{"Unhealthy": "always"}},
		{Tag: "a", Rules: map[string]string{"Unhealthy": "once"}},
	} {
		if _, err := cleanMentions([]card.Mention{bad}); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	// An off rule is no rule when comparing
	if !SameMentions([]card.Mention{{Tag: "a", Name: "x", Rules: map[string]string{"Unhealthy": "once", "Degraded": "off"}}},
		[]card.Mention{{Tag: "a", Name: "x", Rules: map[string]string{"Unhealthy": "once"}}}) {
		t.Error("an off rule differs from none")
	}
}
