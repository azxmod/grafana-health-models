package card

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func slackJSON(t *testing.T, m SlackMessage) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestSlackFiringCard(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["model"] = "Shop <&> model"
	a.Labels["severity"] = "Sev1"
	p := Payload{Alerts: []Alert{a}, ExternalURL: "http://g:3000/"}
	n := Notice{Payload: p, Notify: []Tag{{ID: "S0123", Name: "oncall"}}, Image: GraphImage{Light: "https://img/l.png", Dark: "https://img/d.png"}}
	m := SlackMessageOf(n, "")
	out := slackJSON(t, m)
	for _, want := range []string{`"type":"header"`, ":red_circle:", "Checkout is unhealthy", "<!subteam^S0123>", "Model: Shop &lt;&amp;&gt; model",
		`"image_url":"https://img/l.png"`, `"type":"actions"`, `"url":"http://g:3000/a/azxmod-healthmodels-app/models/%2Fsubscriptions%2F0%2F`, "`Sev1`", "<!date^"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if strings.Contains(out, "Following") {
		t.Errorf("an acting card says Following: %s", out)
	}
	if len(m.Blocks) > 50 {
		t.Errorf("%d blocks", len(m.Blocks))
	}
}

func TestSlackUploadedImageAndCopy(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("firing", "Degraded")}, ExternalURL: "http://g:3000"}
	n := Notice{Payload: p, Follow: &Following{}, Image: GraphImage{Light: "https://img/l.png"}}
	out := slackJSON(t, SlackMessageOf(n, "F123"))
	if !strings.Contains(out, `"slack_file":{"id":"F123"}`) || strings.Contains(out, "image_url") {
		t.Errorf("the uploaded file is not the image: %s", out)
	}
	if !strings.Contains(out, "Following · read-only") {
		t.Errorf("a copy doesn't say it follows: %s", out)
	}
	if strings.Contains(out, `"Mute"`) || strings.Contains(out, `"Resolve"`) {
		t.Errorf("a copy has action buttons: %s", out)
	}
}

func TestSlackMutedResolvedAndClosed(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}, ExternalURL: "http://g:3000"}
	mute := &Muted{Until: time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC), By: "ann", Reason: "a <b>"}
	out := slackJSON(t, SlackMessageOf(Notice{Payload: p, Mute: mute}, ""))
	if !strings.Contains(out, ":large_green_circle:") || !strings.Contains(out, "Muted until <!date^") || !strings.Contains(out, "a &lt;b&gt;") {
		t.Errorf("resolved muted card: %s", out)
	}
	orphan := slackJSON(t, SlackMessageOf(Notice{Payload: p, Closed: &Closed{By: "ann", NoRecord: true}}, ""))
	if !strings.Contains(orphan, "Closed by ann") || strings.Contains(orphan, "actions") {
		t.Errorf("orphan: %s", orphan)
	}
}

func TestSlackThreadAndTime(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m := SlackThread([]ThreadLine{{Text: "Chat  Unhealthy", Icon: "ErrorCircle"}, {Text: "Cart <!channel>", Icon: "Checkmark"}}, at, []Tag{{ID: "S1"}})
	out := slackJSON(t, m)
	for _, want := range []string{"<!subteam^S1>", ":red_circle: *Chat  Unhealthy*", "Cart &lt;!channel&gt;", "<!date^1767323045^", "2026-01-02 03:04 UTC"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if m.Text != "Chat Unhealthy · Cart &lt;!channel&gt;" {
		t.Errorf("fallback text %q", m.Text)
	}
}

// A closed card's reason is escaped once, and what people typed never pings through the fallback text.
func TestSlackClosedReasonIsEscapedOnce(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}, ExternalURL: "http://g:3000"}
	out := slackJSON(t, SlackMessageOf(Notice{Payload: p, Closed: &Closed{By: "ann", Reason: "p95 > 2s & rising"}}, ""))
	if !strings.Contains(out, "p95 &gt; 2s &amp; rising") || strings.Contains(out, "&amp;gt;") || strings.Contains(out, "&amp;amp;") {
		t.Errorf("the reason is not escaped exactly once: %s", out)
	}
	a := alert("firing", "Unhealthy")
	a.Labels["commitment"] = "Cart <!channel>"
	m := SlackMessageOf(Notice{Payload: Payload{Alerts: []Alert{a}}}, "")
	if strings.Contains(m.Text, "<!channel>") {
		t.Errorf("the fallback text pings: %q", m.Text)
	}
}

// A long cause is clipped before the mentions are added, and never inside an entity.
func TestSlackClipKeepsMentionsAndEntities(t *testing.T) {
	a := alert("firing", "Unhealthy")
	a.Labels["description"] = strings.Repeat("a&b ", 2000)
	out := slackJSON(t, SlackMessageOf(Notice{Payload: Payload{Alerts: []Alert{a}}, Notify: []Tag{{ID: "S0SRE"}}}, ""))
	if !strings.Contains(out, "<!subteam^S0SRE>") || !strings.Contains(out, "…") {
		t.Errorf("the mention is lost or the cause not clipped: %.300s", out)
	}
	if got := slackClip("xx&amp;yy", 6); got != "xx…" {
		t.Errorf("clip inside an entity: %q", got)
	}
}
