package card

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"image/png"
	"slices"
	"strings"
	"time"
)

// Email is a card as an email says it (docs/contributing/design/chat-platforms.md): the subject, the HTML body, its plain-text
// twin, and the graph image to attach inline, which the HTML shows as cid:EmailImageCID (or by the storage link, with
// nothing attached, for a team whose emails link the image: Notice.LinkedImages). The channel (pkg/engine/channels/email)
// adds the headers and the MIME structure.
type Email struct {
	Subject    string
	HTML, Text string
	// Image is the PNG of the graph; nil: none (the body leaves its place out)
	Image []byte
}

// EmailImageCID is the Content-ID of the graph image the body shows.
const EmailImageCID = "graph@azxmod-healthmodels"

// emailColors are the state colors (STATE_COLORS in the panel), the same everywhere.
var emailColors = map[string]string{"Healthy": "#73BF69", "Degraded": "#FFBF00", "Unhealthy": "#F2495C", "Unknown": "#8E8E8E"}

// emailColor is the state's color: the health state's, green for a card that recovered or closed.
func emailColor(s cardState) string {
	switch {
	case s.state == "Resolved" || s.state == "Closed" || s.state == "Reading Azure again":
		return emailColors["Healthy"]
	case emailColors[s.state] != "":
		return emailColors[s.state]
	}
	return emailColors["Unhealthy"]
}

// emailState is the notice's cardState, with its mute, Follow, Resolve and closing as the other renderers have it.
func emailState(n Notice) cardState {
	s := noticeState(n)
	s.mute, s.muteKey, s.resolve, s.follow = n.Mute, MuteKey(TeamGroup(n.Team, GroupKey(n.Payload))), n.Resolve, n.Follow
	s.ownerCard = n.Mode == ModeOwner
	s.incident, s.number, s.flapped = n.Incident, n.IncidentNumber, n.Flapped
	s.raw = true
	if n.Closed != nil {
		s.close(*n.Closed)
	}
	return s
}

// emailSubject is "[<State>] <commitment> · <model>".
func emailSubject(s cardState) string {
	prefix := ""
	if s.alert.Labels["test"] == "true" {
		prefix = "TEST · "
	}
	subject := prefix + "[" + s.state + "] " + s.title
	if m := s.alert.Labels["model"]; m != "" {
		subject += " · " + m
	}
	if s.number > 0 {
		subject += " · " + s.incidentText()
	}
	// A subject stays a line or two when encoded (RFC 5322 asks for 78 characters per line)
	if r := []rune(subject); len(r) > maxSubjectRunes {
		subject = string(r[:maxSubjectRunes-1]) + "…"
	}
	return subject
}

// maxSubjectRunes is the longest subject.
const maxSubjectRunes = 150

// EmailThreadID is the card's stable id for its Message-ID: the team's group and when the incident started, so a card
// keeps its id across every notification, and a later incident of the same commitment is a thread of its own.
func EmailThreadID(n Notice) string {
	s := noticeState(n)
	started := s.alert.StartsAt
	if t, err := time.Parse(time.RFC3339, s.alert.Labels["fired"]); err == nil {
		started = t
	}
	sum := sha256.Sum256([]byte(TeamGroup(n.Team, GroupKey(n.Payload)) + "|" + started.UTC().Format(time.RFC3339)))
	return hex.EncodeToString(sum[:10])
}

// Footers of the emails: what the email is decides what it says about the thread.
const (
	footerOpen   = "Sent by AzX Health Models. Updates to this alert arrive as replies to this email."
	footerClosed = "Sent by AzX Health Models. This alert is closed. A new alert arrives as a new email."
	footerTest   = "Sent by AzX Health Models. This is a test: no alert was raised."
)

// emailFooter is the last line of an email: a test says so, a recovery or a manual resolve says the alert is closed,
// any other says that updates arrive as replies to the email.
func emailFooter(s cardState) string {
	switch {
	case s.alert.Labels[LabelTestCard] == "true":
		return footerTest
	case s.closed != nil || !s.firing:
		return footerClosed
	}
	return footerOpen
}

// emailLink is a button of the email.
type emailLink struct{ title, url string }

// emailGroups are the email's links in the rows it shows: Grafana (Open model, Open entity, Timeline, Alert in
// Grafana), Actions (Acknowledge, Mute or Unmute, Resolve) and Azure (quiet text links: Health model, Alert).
type emailGroups struct{ grafana, actions, azure []emailLink }

func (g emailGroups) empty() bool { return len(g.grafana)+len(g.actions)+len(g.azure) == 0 }

// emailLinks sorts the card's links into the groups, the dropdowns flattened; each address once.
func (s cardState) emailLinks(base string) emailGroups {
	var g emailGroups
	seen := map[string]bool{}
	add := func(title, u string) {
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		switch title {
		case "Acknowledge", "Mute", "Unmute", "Resolve":
			g.actions = append(g.actions, emailLink{title, u})
		case "Health model in Azure":
			g.azure = append(g.azure, emailLink{"Health model", u})
		case "Alert in Azure":
			g.azure = append(g.azure, emailLink{"Alert", u})
		default:
			g.grafana = append(g.grafana, emailLink{title, u})
		}
	}
	_, entityURL := s.dashboardURLs(base)
	add("Open model", s.modelPageURL(base))
	add("Open entity", entityURL)
	var flat func(ls []link)
	flat = func(ls []link) {
		for _, l := range ls {
			title := l.title
			if title == "Health model" {
				title = "Open model"
			}
			add(title, l.url)
			flat(l.menu)
		}
	}
	flat(s.links(base))
	return g
}

// emailTime is a time in UTC, the same for every reader.
func emailTime(t time.Time) string { return t.UTC().Format("Mon 2 Jan 2006, 15:04 UTC") }

// emailHead is the document's head: it says the email has a dark version (color-scheme, for Apple Mail and others),
// and the dark colors for the readers that apply the media query, Outlook.com and the new Outlook (the [data-ogsc] and
// [data-ogsb] selectors, which their own recoloring puts on the elements). The body's inline colors are the light
// version; classic Outlook inverts those itself, which stays readable because no text has a background of its own
// (only the card and the page do, and the buttons' fill is a dark blue).
const emailHead = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` +
	`<meta name="color-scheme" content="light dark"><meta name="supported-color-schemes" content="light dark"><style>` +
	`:root{color-scheme:light dark;supported-color-schemes:light dark}` +
	`@media (prefers-color-scheme: dark){` +
	`.hm-page{background:#111217 !important}.hm-card{background:#181b1f !important;border-color:#2c3235 !important}` +
	`.hm-text{color:#d8d9da !important}.hm-sub{color:#9fa7b3 !important}.hm-line{border-color:#2c3235 !important}` +
	`.hm-pill{border-color:#464c54 !important;color:#c7d0d9 !important}.hm-link{color:#6e9fff !important;border-color:#6e9fff !important}` +
	`.hm-img{border-color:#2c3235 !important}}` +
	`[data-ogsb] .hm-page{background:#111217 !important}[data-ogsb] .hm-card{background:#181b1f !important}` +
	`[data-ogsc] .hm-text{color:#d8d9da !important}[data-ogsc] .hm-sub{color:#9fa7b3 !important}` +
	`[data-ogsc] .hm-pill{color:#c7d0d9 !important}[data-ogsc] .hm-link{color:#6e9fff !important}` +
	`</style></head>`

// emailImageLink is the storage link the email shows the image by: the one the attached PNG is (light, else dark);
// "" when the team's emails embed it or the notice has no link, and the PNG is attached.
func emailImageLink(n Notice) string {
	if !n.LinkedImages {
		return ""
	}
	if n.Image.Light != "" {
		return n.Image.Light
	}
	return n.Image.Dark
}

// emailImageMaxWidth is the card's inner width in CSS pixels (640 less the 24 px padding each side).
const emailImageMaxWidth = 592

// emailImage is the graph's image element, a link to href: src is the storage link, "" for the attached PNG. The image
// is drawn at 2x, so an attached one is shown at half its pixels, at most the card's width (a linked one at its own width).
func emailImage(s cardState, src, href, pngData string) string {
	attachedPNG := src == ""
	if attachedPNG {
		src = "cid:" + EmailImageCID
	}
	alt := html.EscapeString("Health graph of " + s.alert.Labels["model"] + ", focused on " + s.title + " (" + s.state + ")")
	size := ""
	if cfg, err := png.DecodeConfig(strings.NewReader(pngData)); err == nil && attachedPNG {
		size = fmt.Sprintf(` width="%d"`, min(cfg.Width/2, emailImageMaxWidth))
	}
	img := `<img src="` + html.EscapeString(src) + `" alt="` + alt + `"` + size + ` class="hm-img" style="display:block;max-width:100%;height:auto;border:1px solid #d9dde3;border-radius:4px">`
	if href == "" {
		return img
	}
	return `<a href="` + html.EscapeString(href) + `" style="text-decoration:none">` + img + `</a>`
}

// emailImageHref is where a click on the image goes: the full-size image when the email links it, else the model's page
// with the entity picked.
func emailImageHref(s cardState, base, link string) string {
	if link != "" {
		return link
	}
	return s.modelPageURL(base)
}

// attached is the PNG to attach: none when the body links the image.
func attached(link, png string) []byte {
	if link != "" {
		return nil
	}
	return []byte(png)
}

// EmailMessage is the first email of a card: the state and since when, the commitment and model, Azure's description,
// the owner team, the mode, the mute, the graph image and the buttons.
func EmailMessage(n Notice) Email {
	s := emailState(n)
	return emailCard(n, s, emailView{heading: s.heading, chip: s.state, text: s.text, severity: s.firing})
}

// emailView is what the email's card says where it isn't the state's own words: a recovery says "healthy again".
type emailView struct {
	heading, chip, text string
	// severity shows the alert's severity chip
	severity bool
}

// emailCard is the card of an email: the chips, the heading, the text, the facts, the image and the buttons, the footer.
func emailCard(n Notice, s cardState, v emailView) Email {
	base := strings.TrimRight(n.Payload.ExternalURL, "/")
	var h, t strings.Builder
	esc := html.EscapeString
	color := emailColor(s)
	badgeText := "#ffffff"
	if color == emailColors["Degraded"] {
		badgeText = "#1f2933" // dark on amber
	}

	h.WriteString(emailHead + `<body class="hm-page hm-text" style="margin:0;padding:0;background:#f3f4f6;font-family:Segoe UI,Helvetica,Arial,sans-serif;color:#1f2933">`)
	h.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" class="hm-page" style="background:#f3f4f6"><tr><td align="center" style="padding:24px 12px">`)
	h.WriteString(`<table role="presentation" width="640" cellpadding="0" cellspacing="0" class="hm-card" style="max-width:640px;width:100%;background:#ffffff;border-radius:8px;border:1px solid #d9dde3;overflow:hidden">`)
	fmt.Fprintf(&h, `<tr><td style="height:6px;background:%s;font-size:0;line-height:0">&nbsp;</td></tr>`, color)
	h.WriteString(`<tr><td style="padding:20px 24px 4px">`)
	fmt.Fprintf(&h, `<span style="display:inline-block;padding:2px 10px;border-radius:10px;background:%s;color:%s;font-size:12px;font-weight:600">%s</span>`,
		color, badgeText, esc(v.chip))
	if sev := s.alert.Labels["severity"]; sev != "" && v.severity {
		fmt.Fprintf(&h, ` <span class="hm-pill" style="display:inline-block;padding:2px 10px;border-radius:10px;border:1px solid #c5cad1;font-size:12px;color:#52606d">%s</span>`, esc(sev))
	}
	if s.number > 0 {
		fmt.Fprintf(&h, ` <span class="hm-pill" style="display:inline-block;padding:2px 10px;border-radius:10px;border:1px solid #c5cad1;font-size:12px;color:#52606d">Incident %s</span>`, s.incidentText())
	}
	if s.flapped > 0 {
		fmt.Fprintf(&h, ` <span class="hm-pill" style="display:inline-block;padding:2px 10px;border-radius:10px;border:1px solid #c5cad1;font-size:12px;color:#52606d">%s</span>`, esc(FlapBadge(s.flapped)))
	}
	fmt.Fprintf(&h, `<div class="hm-text" style="font-size:20px;font-weight:600;margin-top:10px">%s</div>`, esc(v.heading))
	h.WriteString(`</td></tr>`)
	t.WriteString(v.heading + "\n\n")
	if s.number > 0 {
		t.WriteString("Incident " + s.incidentText() + "\n\n")
	}

	if v.text != "" {
		fmt.Fprintf(&h, `<tr><td class="hm-text" style="padding:4px 24px;font-size:14px;line-height:1.5;color:#3e4c59">%s</td></tr>`, esc(v.text))
		t.WriteString(v.text + "\n\n")
	}
	if s.detail != "" {
		fmt.Fprintf(&h, `<tr><td class="hm-sub" style="padding:4px 24px;font-size:12px;line-height:1.5;color:#7b8794">%s</td></tr>`, esc(s.detail))
		t.WriteString(s.detail + "\n\n")
	}

	facts := [][2]string{{"State", v.chip}, {"Commitment", s.title}}
	if m := s.alert.Labels["model"]; m != "" {
		facts = append(facts, [2]string{"Model", m})
	}
	if o := s.alert.Labels["owner"]; o != "" {
		facts = append(facts, [2]string{"Owner", o})
	}
	if text, _ := s.holdText(emailTime); text != "" {
		facts = append(facts, [2]string{"Notifications", text})
	}
	h.WriteString(`<tr><td style="padding:12px 24px"><table role="presentation" cellpadding="0" cellspacing="0" class="hm-text" style="font-size:14px;color:#1f2933">`)
	for _, f := range facts {
		fmt.Fprintf(&h, `<tr><td class="hm-sub" style="padding:2px 16px 2px 0;color:#7b8794;vertical-align:top">%s</td><td style="padding:2px 0">%s</td></tr>`, esc(f[0]), esc(f[1]))
		t.WriteString(f[0] + ": " + f[1] + "\n")
	}
	h.WriteString(`</table></td></tr>`)

	link := emailImageLink(n)
	if link != "" || len(n.Image.PNG) > 0 {
		h.WriteString(`<tr><td style="padding:8px 24px">` + emailImage(s, link, emailImageHref(s, base, link), string(n.Image.PNG)) + `</td></tr>`)
	} else if p := n.Image.Problem; p != "" {
		fmt.Fprintf(&h, `<tr><td class="hm-sub" style="padding:8px 24px;font-size:13px;color:#7b8794">No image: %s</td></tr>`, esc(p))
	}

	if g := s.emailLinks(base); !g.empty() {
		h.WriteString(`<tr><td style="padding:12px 24px 12px">`)
		t.WriteString("\n")
		mode := ""
		if m := s.shownMode(); m != "" {
			mode = fmt.Sprintf(`<span class="hm-sub" style="display:inline-block;margin:0 0 8px 8px;padding:9px 0;font-size:12px;color:#7b8794">%s</span>`, m)
		}
		rows := [][]emailLink{g.grafana, g.actions}
		last := 0 // the mode note ends the last row of buttons
		for i, r := range rows {
			if len(r) > 0 {
				last = i
			}
		}
		for i, r := range rows {
			if len(r) == 0 {
				continue
			}
			h.WriteString(`<div>`)
			for j, l := range r {
				class, bg, fg := ` class="hm-link"`, "transparent", "#1f4e9f"
				if i == 0 && j == 0 && l.title == "Open model" {
					class, bg, fg = "", "#1f4e9f", "#ffffff"
				}
				fmt.Fprintf(&h, `<a href="%s"%s style="display:inline-block;margin:0 8px 8px 0;padding:8px 16px;border-radius:4px;border:1px solid #1f4e9f;background:%s;color:%s;font-size:14px;font-weight:600;text-decoration:none">%s</a>`,
					esc(l.url), class, bg, fg, esc(l.title))
				t.WriteString(l.title + ": " + l.url + "\n")
			}
			if i == last {
				h.WriteString(mode)
			}
			h.WriteString(`</div>`)
		}
		if len(g.azure) > 0 {
			h.WriteString(`<div class="hm-sub" style="margin:4px 0 0;font-size:13px;color:#7b8794">In Azure: `)
			for i, l := range g.azure {
				if i > 0 {
					h.WriteString(" &middot; ")
				}
				fmt.Fprintf(&h, `<a href="%s" class="hm-link" style="color:#1f4e9f;text-decoration:underline">%s</a>`, esc(l.url), esc(l.title))
				t.WriteString(l.title + " in Azure: " + l.url + "\n")
			}
			h.WriteString(`</div>`)
		}
		if m := s.shownMode(); m != "" {
			t.WriteString("Mode: " + m + "\n")
		}
		h.WriteString(`</td></tr>`)
	}
	foot := emailFooter(s)
	fmt.Fprintf(&h, `<tr><td class="hm-line hm-sub" style="padding:12px 24px;border-top:1px solid #e4e7eb;font-size:12px;color:#7b8794">%s</td></tr>`, esc(foot))
	t.WriteString("\n-- \n" + foot + "\n")
	h.WriteString(`</table></td></tr></table></body></html>`)
	return Email{Subject: emailSubject(s), HTML: h.String(), Text: t.String(), Image: attached(link, n.Image.PNG)}
}

// EmailMembersTarget is the part of a team's email target that says it emails its members, and which team's: the
// channel reads the members when it sends (it is no address, so the address check drops it). It is the team's own,
// so two teams that email their members are two destinations, never one.
func EmailMembersTarget(team string) string { return "(members:" + team + ")" }

// isEmailMembers is whether an entry of an email target is EmailMembersTarget's.
func isEmailMembers(a string) bool {
	return strings.HasPrefix(a, "(members:") && strings.HasSuffix(a, ")")
}

// OnlyMembers is whether an email target has no listed address: it only says that the team emails its members.
func OnlyMembers(target string) bool {
	as := EmailAddresses(target)
	return len(as) > 0 && !slices.ContainsFunc(as, func(a string) bool { return !isEmailMembers(a) })
}

// EmailAddresses splits a team's email target (the addresses, comma separated) into its addresses.
func EmailAddresses(target string) []string {
	var out []string
	for _, a := range strings.FieldsFunc(target, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}
