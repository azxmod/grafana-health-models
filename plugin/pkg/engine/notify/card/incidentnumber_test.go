package card

import (
	"encoding/json"
	"strings"
	"testing"
)

// The incident's number is on the Teams card (a badge) and in the email (subject, pill, text); a card without one says nothing.
func TestIncidentNumberOnTheCardAndTheEmail(t *testing.T) {
	n := emailNotice()
	n.IncidentNumber = 123
	b, _ := json.Marshal(AdaptiveMessage(n))
	if !strings.Contains(string(b), `"text":"#123"`) {
		t.Errorf("the Teams card lacks the number")
	}
	e := EmailMessage(n)
	if e.Subject != "[Unhealthy] Checkout · shop · #123" || !strings.Contains(e.HTML, "Incident #123") || !strings.Contains(e.Text, "Incident #123") {
		t.Errorf("email: %q", e.Subject)
	}
	n.IncidentNumber = 0
	b, _ = json.Marshal(AdaptiveMessage(n))
	e = EmailMessage(n)
	if strings.Contains(string(b), `"#`) || strings.Contains(e.Subject, "#") || strings.Contains(e.HTML, "Incident #") {
		t.Errorf("a card without a number says one")
	}
}
