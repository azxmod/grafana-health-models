package card

import (
	"strings"
	"testing"
)

func emailNotice() Notice {
	p := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}, ExternalURL: "http://g:3000/"}
	return Notice{Payload: p, Team: "7", Resolve: "tok"}
}

func TestEmailSubjectAndBody(t *testing.T) {
	n := emailNotice()
	n.Image = GraphImage{PNG: "png"}
	e := EmailMessage(n)
	if e.Subject != "[Unhealthy] Checkout · shop" {
		t.Errorf("subject %q", e.Subject)
	}
	for _, want := range []string{
		`<meta name="color-scheme" content="light dark">`, `supported-color-schemes`, "prefers-color-scheme: dark", "[data-ogsc]", "[data-ogsb]",
		"cid:" + EmailImageCID, "Checkout is unhealthy", "Open model", "Open entity", "Mute", "Resolve",
		"/a/azxmod-healthmodels-app/resolve?c=tok", "var-model=", "#F2495C",
	} {
		if !strings.Contains(e.HTML, want) {
			t.Errorf("the HTML lacks %q", want)
		}
	}
	for _, want := range []string{"State: Unhealthy", "Commitment: Checkout", "Model: shop", "Open model: http://g:3000/a/azxmod-healthmodels-app/models/%2Fsubscriptions%2F0%2F"} {
		if !strings.Contains(e.Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, e.Text)
		}
	}
	if string(e.Image) != "png" {
		t.Errorf("image %q", e.Image)
	}
	// Light version for forced inversion: no text sits in a box with a white background of its own
	if strings.Count(e.HTML, "background:#ffffff") != 1 {
		t.Errorf("more than the card has a white background: %d", strings.Count(e.HTML, "background:#ffffff"))
	}
}

func TestEmailWithoutImageNamesTheProblem(t *testing.T) {
	n := emailNotice()
	n.Image = GraphImage{Problem: "rendering failed"}
	e := EmailMessage(n)
	if strings.Contains(e.HTML, "cid:") || !strings.Contains(e.HTML, "No image: rendering failed") || len(e.Image) != 0 {
		t.Errorf("image %d bytes, html has cid: %v", len(e.Image), strings.Contains(e.HTML, "cid:"))
	}
}

func TestEmailEscapesWhatPeopleTyped(t *testing.T) {
	n := emailNotice()
	n.Mute = &Muted{By: "<b>x</b>", Reason: "a & b"}
	e := EmailMessage(n)
	if strings.Contains(e.HTML, "<b>x</b>") || !strings.Contains(e.HTML, "&lt;b&gt;x&lt;/b&gt;") {
		t.Errorf("the mute's login isn't escaped:\n%s", e.HTML)
	}
}

func TestEmailResolvedSubjectAndFollowCopy(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}, ExternalURL: "http://g:3000"}
	if got := EmailMessage(Notice{Payload: p}).Subject; got != "[Resolved] Checkout · shop" {
		t.Errorf("subject %q", got)
	}
	n := emailNotice()
	n.Follow = &Following{}
	e := EmailMessage(n)
	if !strings.Contains(e.Text, "Mode: "+CopyLabel) || !strings.Contains(e.HTML, ">"+CopyLabel+"</span>") || strings.Contains(e.HTML, "acknowledge?alert") {
		t.Errorf("a copy says it is read-only and has no Acknowledge:\n%s", e.Text)
	}
	if a := emailNotice(); strings.Contains(EmailMessage(a).Text, "Mode:") {
		t.Errorf("a responsible team's card says a mode:\n%s", EmailMessage(a).Text)
	}
}

func TestEmailReply(t *testing.T) {
	lines := []ThreadLine{{Text: "Checkout is degraded (was unhealthy)", Color: "Warning"}}
	e := EmailReply(lines, nil)
	if len(e.Image) != 0 || !strings.Contains(e.HTML, "Checkout is degraded") || strings.Contains(e.HTML, "cid:") || e.Text != "Checkout is degraded (was unhealthy)\n\n-- \n"+footerOpen+"\n" {
		t.Errorf("reply without a notice: %+v", e)
	}
	n := emailNotice()
	n.Image = GraphImage{PNG: "x"}
	e = EmailReply(lines, &n)
	if string(e.Image) != "x" || !strings.Contains(e.HTML, "cid:"+EmailImageCID) || !strings.Contains(e.Text, "Open model: http://g:3000/a/azxmod-healthmodels-app/models/") {
		t.Errorf("reply with the image: %+v", e)
	}
}

func TestEmailFooterSaysWhatTheEmailIs(t *testing.T) {
	open := emailNotice()
	closed := Notice{Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}, ExternalURL: "http://g:3000"}}
	test := emailNotice()
	test.Payload.Alerts[0].Labels[LabelTestCard] = "true"
	realTest := emailNotice() // tools/card: a real card of a test group
	realTest.Payload.Alerts[0].Labels["test"] = "true"
	testResolved := closed
	testResolved.Payload = Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}
	testResolved.Payload.Alerts[0].Labels[LabelTestCard] = "true"
	for name, c := range map[string]struct {
		n    Notice
		want string
	}{"open": {open, footerOpen}, "recovered": {closed, footerClosed}, "test": {test, footerTest}, "test recovered": {testResolved, footerTest}, "real test alert": {realTest, footerOpen}} {
		e := EmailMessage(c.n)
		if !strings.Contains(e.HTML, c.want) || !strings.Contains(e.Text, "-- \n"+c.want+"\n") {
			t.Errorf("%s: the footer isn't %q:\n%s", name, c.want, e.Text)
		}
		if r := EmailReply([]ThreadLine{{Text: "x"}}, &c.n); name != "test recovered" && !strings.Contains(r.Text, c.want) {
			t.Errorf("%s: the reply's footer isn't %q:\n%s", name, c.want, r.Text)
		}
	}
	if strings.Contains(EmailMessage(open).HTML, "Replies in this thread") {
		t.Error("the old footer is back")
	}
}

func TestEmailThreadIDIsStablePerCardAndIncident(t *testing.T) {
	a := emailNotice()
	b := emailNotice()
	b.Payload.Alerts[0].Labels = map[string]string{}
	for k, v := range a.Payload.Alerts[0].Labels {
		b.Payload.Alerts[0].Labels[k] = v
	}
	if EmailThreadID(a) != EmailThreadID(b) {
		t.Error("the same card has two ids")
	}
	b.Payload.Alerts[0].Labels["state"] = "Degraded" // a state change is the same thread
	if EmailThreadID(a) != EmailThreadID(b) {
		t.Error("a state change started a new thread")
	}
	b.Payload.Alerts[0].Labels["fired"] = "2026-10-23T09:12:00Z" // a later incident
	if EmailThreadID(a) == EmailThreadID(b) {
		t.Error("a later incident shares the thread")
	}
	c := a
	c.Team = "8"
	if EmailThreadID(a) == EmailThreadID(c) {
		t.Error("two teams share a thread")
	}
}

func TestEmailAddresses(t *testing.T) {
	got := EmailAddresses("a@x.com, b@x.com;c@x.com\n d@x.com ,,")
	if strings.Join(got, "|") != "a@x.com|b@x.com|c@x.com|d@x.com" {
		t.Errorf("%v", got)
	}
}
