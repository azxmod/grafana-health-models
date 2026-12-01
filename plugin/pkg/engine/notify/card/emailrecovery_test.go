package card

import (
	"strings"
	"testing"
	"time"
)

func recoveredNotice() Notice {
	n := emailNotice()
	n.Payload.Alerts = []Alert{alert("resolved", "Healthy")}
	n.IncidentNumber = 39
	n.Cause = "Customers can't complete their orders."
	n.Image = GraphImage{PNG: "png"}
	return n
}

func recoveryLines() []ThreadLine {
	own := StateLine("Checkout", "Healthy", "11 min")
	own.Own = true
	return []ThreadLine{StateLine("Payment gateway", "Healthy", ""), own}
}

// The recovery email is the alert email's card in the healthy color: chips, one title with the duration, the cause that
// cleared as one line, the fact table, the Grafana buttons without the actions, the email footer.
func TestEmailRecoveryIsTheAlertCard(t *testing.T) {
	n := recoveredNotice()
	e := EmailReply(recoveryLines(), &n)
	for _, want := range []string{
		">Healthy</span>", "Incident #39", "Checkout is healthy again after 11 min", "Cause cleared: Payment gateway",
		"#73BF69", ">Commitment</td>", ">Model</td>", ">Open model<", ">Open entity<", "Sent by AzX Health Models. This alert is closed.",
	} {
		if !strings.Contains(e.HTML, want) {
			t.Errorf("the HTML lacks %q:\n%s", want, e.HTML)
		}
	}
	for _, bad := range []string{">Acknowledge<", ">Mute<", ">Resolve<", "in this thread", "Customers can"} {
		if strings.Contains(e.HTML, bad) {
			t.Errorf("the HTML has %q", bad)
		}
	}
	for _, want := range []string{"Checkout is healthy again after 11 min", "Cause cleared: Payment gateway", "State: Healthy", "Open model: ", "-- \n" + footerClosed} {
		if !strings.Contains(e.Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, e.Text)
		}
	}
	if string(e.Image) != "png" {
		t.Errorf("image %q", e.Image)
	}
}

// Without a cause line the recovery says nothing of the description the card had; a card resolved by a person says who, with the reason.
func TestEmailRecoveryWithoutCauseAndManualResolve(t *testing.T) {
	n := recoveredNotice()
	own := StateLine("Checkout", "Healthy", "")
	own.Own = true
	e := EmailReply([]ThreadLine{own}, &n)
	if strings.Contains(e.HTML, "Customers can") || strings.Contains(e.Text, "Customers can") || strings.Contains(e.HTML, "Cause cleared") {
		t.Errorf("the description is still there:\n%s", e.HTML)
	}
	n.Closed = &Closed{By: "alex", At: time.Now(), Reason: "Fixed by restarting the worker"}
	e = EmailReply([]ThreadLine{ResolvedLine("Checkout", "alex", "x")}, &n)
	for _, want := range []string{"Checkout resolved manually by alex", "Resolved manually</span>", "Fixed by restarting the worker", "#73BF69"} {
		if !strings.Contains(e.HTML, want) {
			t.Errorf("manual resolve: the HTML lacks %q", want)
		}
	}
	if strings.Contains(e.HTML, ">Resolve<") {
		t.Error("a closed card has a Resolve button")
	}
}

// A reply to a card still firing stays the lines; the footers say replies, not a thread.
func TestEmailFooterIsEmailWording(t *testing.T) {
	if !strings.Contains(footerOpen, "replies to this email") || strings.Contains(footerOpen+footerClosed, "thread") {
		t.Errorf("footers: %q %q", footerOpen, footerClosed)
	}
	n := emailNotice()
	e := EmailReply([]ThreadLine{{Text: "Checkout is degraded"}}, &n)
	if !strings.Contains(e.HTML, "Checkout is degraded") || strings.Contains(e.HTML, "healthy again") {
		t.Errorf("a firing card's reply isn't the lines:\n%s", e.HTML)
	}
}

// The image is a link: to the model with the entity picked, or to the full-size image when the email links it.
func TestEmailImageIsALink(t *testing.T) {
	n := emailNotice()
	n.Image = GraphImage{PNG: "png"}
	e := EmailMessage(n)
	if !strings.Contains(e.HTML, `<a href="http://g:3000/a/azxmod-healthmodels-app/models/`) || !strings.Contains(e.HTML, "entity=checkout") ||
		!strings.Contains(e.HTML, `"><img src="cid:`) {
		t.Errorf("the image isn't a link to the model with the entity:\n%s", e.HTML)
	}
	n.LinkedImages = true
	n.Image = GraphImage{Light: lightLink}
	if e := EmailMessage(n); !strings.Contains(e.HTML, `<a href="`+lightLink+`" style="text-decoration:none"><img src="`+lightLink+`"`) {
		t.Errorf("a linked image doesn't link itself:\n%s", e.HTML)
	}
}
