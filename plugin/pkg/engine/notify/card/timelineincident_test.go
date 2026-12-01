package card

import (
	"strings"
	"testing"
	"time"
)

// The Timeline button names the card's incident (&fired=, milliseconds) when it is known, on the card and in the email.
func TestTimelineButtonNamesTheIncident(t *testing.T) {
	n := firingNotice()
	n.Incident = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	want := "section=timeline" + "\\u0026fired=1793527200000" // the JSON escapes the &
	if s := noticeJSON(n); !strings.Contains(s, want) {
		t.Errorf("the card's Timeline link lacks the incident:\n%s", s)
	}
	if e := EmailMessage(n); !strings.Contains(e.Text, "section=timeline&fired=1793527200000") {
		t.Errorf("the email's Timeline link lacks the incident:\n%s", e.Text)
	}
	n.Incident = time.Time{}
	if s := noticeJSON(n); strings.Contains(s, "fired=") {
		t.Errorf("a card with no known incident names one:\n%s", s)
	}
}
