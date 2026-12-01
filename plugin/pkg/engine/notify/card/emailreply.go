package card

import (
	"fmt"
	"html"
	"strings"
)

// EmailReply is the body of a reply in the card's thread. A reply to a card that ended (the alert recovered, or the card was
// closed) is the alert email's card again, in the healthy color (recoveryView); any other is the lines (the new state,
// what its dependencies did) and, when n is given, the image again and the model's link. The subject is the thread's
// (the channel sets it).
func EmailReply(lines []ThreadLine, n *Notice) Email {
	if n != nil {
		s := emailState(*n)
		if v, ok := recoveryView(s, lines); ok {
			s.resolve = "" // the alert is closed: nothing to resolve
			return emailCard(*n, s, v)
		}
	}
	var h, t strings.Builder
	esc := html.EscapeString
	h.WriteString(emailHead + `<body class="hm-page hm-text" style="margin:0;padding:12px;font-family:Segoe UI,Helvetica,Arial,sans-serif;color:#1f2933;font-size:14px;background:#ffffff">`)
	for _, l := range lines {
		color := map[string]string{"Attention": emailColors["Unhealthy"], "Warning": emailColors["Degraded"], "Good": emailColors["Healthy"]}[l.Color]
		if color == "" {
			color = "#7b8794"
		}
		fmt.Fprintf(&h, `<div class="hm-text" style="margin:0 0 6px;padding:6px 12px;border-left:4px solid %s;font-size:15px;font-weight:600">%s</div>`, color, esc(l.Text))
		t.WriteString(l.Text + "\n")
	}
	var png []byte
	foot := footerOpen
	if n != nil {
		s := emailState(*n)
		foot = emailFooter(s)
		link := emailImageLink(*n)
		png = attached(link, n.Image.PNG)
		base := strings.TrimRight(n.Payload.ExternalURL, "/")
		if link != "" || len(n.Image.PNG) > 0 {
			h.WriteString(`<div style="margin-top:12px">` + emailImage(s, link, emailImageHref(s, base, link), n.Image.PNG) + `</div>`)
		}
		if u := s.modelPageURL(n.Payload.ExternalURL); u != "" {
			fmt.Fprintf(&h, `<p style="margin-top:12px"><a href="%s" class="hm-link" style="color:#1f4e9f">Open model</a></p>`, esc(u))
			t.WriteString("\nOpen model: " + u + "\n")
		}
	}
	fmt.Fprintf(&h, `<p class="hm-sub" style="margin-top:16px;font-size:12px;color:#7b8794">%s</p>`, esc(foot))
	t.WriteString("\n-- \n" + foot + "\n")
	h.WriteString(`</body></html>`)
	return Email{HTML: h.String(), Text: t.String(), Image: png}
}

// recoveryView is what the card of a reply says when the alert ended: "<Commitment> is healthy again after 11 min" in a
// Healthy chip, and the cause that cleared as one line ("Cause cleared: Payment gateway", the entities whose lines say
// they are healthy again); a card closed by a person or for a reason says it as its own heading and text. ok is false
// for a card still firing or for the read error's.
func recoveryView(s cardState, lines []ThreadLine) (emailView, bool) {
	switch {
	case s.closed != nil && s.closed.Why == "" && s.closed.By != "" && !s.closed.NoRecord && !s.closed.Replaced:
		heading := s.title + " resolved manually by " + s.closed.By
		if s.alert.Labels["test"] == "true" {
			heading = "TEST · " + heading
		}
		return emailView{heading: heading, chip: "Resolved manually", text: s.text, severity: true}, true
	case s.closed != nil:
		return emailView{heading: s.heading, chip: s.state, text: s.text, severity: true}, true
	case s.firing || s.isError:
		return emailView{}, false
	}
	heading := s.title + " is healthy again"
	var cleared []string
	for _, l := range lines {
		switch {
		case l.Own && l.Rest != "":
			heading += " after " + l.Rest
		case !l.Own && l.Entity != "" && l.Color == "Good":
			cleared = append(cleared, l.Entity)
		}
	}
	if s.alert.Labels["test"] == "true" {
		heading = "TEST · " + heading
	}
	text := "" // the alert's description reads as still broken
	if len(cleared) > 0 {
		text = "Cause cleared: " + strings.Join(cleared, ", ")
	}
	return emailView{heading: heading, chip: "Healthy", text: text, severity: true}, true
}
