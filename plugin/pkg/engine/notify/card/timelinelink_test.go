package card

import (
	"strings"
	"testing"
	"time"
)

// timelineButton is the card's own Timeline button: the Alerts page's drawer by the card's key, as a button of its own,
// not an item of another button's menu.
func timelineButton(n Notice) string {
	return `{"iconUrl":"icon:History","title":"Timeline","type":"Action.OpenUrl","url":"` + strings.TrimRight(n.Payload.ExternalURL, "/") + `/a/azxmod-healthmodels-app/alerts?handle=` +
		MuteKey(TeamGroup(n.Team, GroupKey(n.Payload))) + `\u0026section=timeline"}`
}

// Every card of an alert has the Timeline button: open, resolved (behind its Details), closed with Resolve, and a
// Following team's copy; the "can't read" card has none.
func TestTimelineButtonIsOnEveryCardOfAnAlert(t *testing.T) {
	open := firingNotice()
	resolved := firingNotice()
	resolved.Payload.Alerts[0].Status = "resolved"
	closed := firingNotice()
	closed.Closed = &Closed{By: "alice", At: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)}
	follow := firingNotice()
	follow.Follow = &Following{}
	for name, n := range map[string]Notice{"open": open, "resolved": resolved, "closed": closed, "following": follow} {
		if s := noticeJSON(n); !strings.Contains(s, timelineButton(n)) {
			t.Errorf("%s card lacks the Timeline button %s:\n%s", name, timelineButton(n), s)
		}
		if strings.Contains(noticeJSON(n), `"menuActions":[{"iconUrl":"icon:History"`) {
			t.Errorf("%s card has Timeline in a menu", name)
		}
	}
	readError := firingNotice()
	readError.Payload.Alerts[0].Labels["alertname"] = "DatasourceError"
	if s := noticeJSON(readError); strings.Contains(s, `"title":"Timeline"`) {
		t.Errorf("the read error card has a Timeline button:\n%s", s)
	}
	// The email has it too, as a button
	if e := EmailMessage(open); !strings.Contains(e.HTML, "section=timeline") || !strings.Contains(e.Text, "section=timeline") {
		t.Errorf("the email lacks the Timeline link:\n%s", e.Text)
	}
}
