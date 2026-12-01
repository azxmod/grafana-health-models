package card

import (
	"strings"
	"testing"
	"time"
)

// A reason people type when they resolve a card is text on the card and in the thread, never a link.
func TestResolveReasonIsNotMarkdown(t *testing.T) {
	const reason = "[open](https://evil.example)"
	n := firingNotice()
	n.Closed = &Closed{By: "alice", At: time.Now(), Reason: reason}
	if s := noticeJSON(n); strings.Contains(s, reason) || !strings.Contains(s, `\\[open\\]\\(https://evil`) {
		t.Errorf("the closed card's reason is not escaped:\n%s", s)
	}
	if l := ResolvedLine("", "alice", reason); strings.Contains(l.Text, reason) || !strings.Contains(l.Text, `\[open\]\(https://evil`) {
		t.Errorf("the thread line's reason is not escaped: %q", l.Text)
	}
	if l := ResolvedLine("", "alice", ""); l.Text != "Resolved manually by alice" {
		t.Errorf("without a reason: %q", l.Text)
	}
}
