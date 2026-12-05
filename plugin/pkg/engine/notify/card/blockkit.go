package card

import (
	"cmp"
	"strconv"
	"strings"
	"time"
)

// Slack Block Kit renderer: the same content as the Teams card (cardState, ThreadLine), in Slack's format. The Slack
// channel (pkg/engine/channels/slack) sends SlackMessage as chat.postMessage's and chat.update's body, and SlackThread as
// a reply's. Slack's limits: 50 blocks, 3,000 characters in a text block, 150 in a header, 75 in a button.

// SlackMessage is the body of a Slack message without its channel: the fallback text (what notifications and previews
// show) and the blocks.
type SlackMessage struct {
	Text   string           `json:"text"`
	Blocks []map[string]any `json:"blocks"`
}

const (
	slackText   = 2900
	slackHeader = 150
	slackButton = 75
)

// slackEscape makes typed text plain text in Slack's mrkdwn: Slack asks for &, < and > only.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// slackTime is a time the reader sees in their own zone (Slack's date formatting; the fallback after | is UTC).
func slackTime(t time.Time) string {
	u := t.UTC()
	return "<!date^" + strconv.FormatInt(u.Unix(), 10) + "^{date_short_pretty} {time}|" + u.Format("2006-01-02 15:04") + " UTC>"
}

// slackClip cuts (escaped) text to n runes, with an ellipsis, never inside an entity such as &amp;.
func slackClip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n-1])
	if i := strings.LastIndex(cut, "&"); i >= 0 && !strings.Contains(cut[i:], ";") {
		cut = cut[:i]
	}
	return cut + "…"
}

// slackMentions is the line of user group mentions, "" without tags.
func slackMentions(tags []Tag) string {
	var parts []string
	for _, t := range tags {
		parts = append(parts, "<!subteam^"+t.ID+">")
	}
	return strings.Join(parts, " ")
}

// slackEmoji is a state's (or a thread line's) emoji, from the Adaptive Cards icon names the cards share.
func slackEmoji(icon string) string {
	switch icon {
	case "ErrorCircle":
		return ":red_circle:"
	case "Warning":
		return ":large_yellow_circle:"
	case "CheckmarkCircle":
		return ":large_green_circle:"
	case "Checkmark":
		return ":white_check_mark:"
	case "Info":
		return ":information_source:"
	case "AlertSnooze":
		return ":no_bell:"
	case "CalendarClock":
		return ":calendar:"
	}
	return ":white_circle:"
}

func mrkdwn(text string) map[string]any { return map[string]any{"type": "mrkdwn", "text": text} }

func slackSection(text string) map[string]any {
	return map[string]any{"type": "section", "text": mrkdwn(slackClip(text, slackText))}
}

func slackContext(texts ...string) map[string]any {
	var els []any
	for _, t := range texts {
		els = append(els, mrkdwn(slackClip(t, slackText)))
	}
	return map[string]any{"type": "context", "elements": els}
}

// slackState is the notice's card state for Slack.
func slackState(n Notice) cardState {
	s := noticeState(n)
	s.mute, s.muteKey, s.resolve, s.follow = n.Mute, MuteKey(TeamGroup(n.Team, GroupKey(n.Payload))), n.Resolve, n.Follow
	s.incident, s.number, s.flapped = n.Incident, n.IncidentNumber, n.Flapped
	s.ownerCard, s.notify = n.Mode == ModeOwner, n.Notify
	s.esc = slackEscape
	if n.Closed != nil && !n.Closed.NoRecord && !n.Closed.Replaced {
		s.close(*n.Closed)
	}
	return s
}

// SlackMessageOf is the Slack message of a card. file is the ID of the uploaded image (a Slack file), "" to show the
// notice's storage link (Light, else Dark) or none.
func SlackMessageOf(n Notice, file string) SlackMessage {
	if n.Closed != nil && (n.Closed.NoRecord || n.Closed.Replaced) {
		text := n.Closed.orphanText()
		return SlackMessage{Text: slackEscape(text), Blocks: []map[string]any{slackSection(":white_check_mark: " + slackEscape(text))}}
	}
	s := slackState(n)
	c := s.alert
	base := strings.TrimRight(n.Payload.ExternalURL, "/")
	blocks := []map[string]any{{"type": "header", "text": map[string]any{"type": "plain_text", "emoji": true,
		"text": slackClip(slackEmoji(s.icon)+" "+s.heading, slackHeader)}}}

	// What the channel does with the card, the badges and the time
	var meta []string
	if m := s.shownMode(); m != "" {
		meta = append(meta, "_"+slackEscape(m)+"_")
	}
	if s.firing {
		switch azure := strings.ToLower(c.Labels["azure_state"]); azure {
		case "acknowledged":
			meta = append(meta, "`Ack`")
		case "new":
			meta = append(meta, "`New`")
		}
	}
	if sev := c.Labels["severity"]; sev != "" {
		meta = append(meta, "`"+slackEscape(sev)+"`")
	}
	if s.number > 0 {
		meta = append(meta, "`"+s.incidentText()+"`")
	}
	if s.flapped > 0 {
		meta = append(meta, "`"+slackEscape(FlapBadge(s.flapped))+"`")
	}
	at := c.StartsAt
	if s.closed != nil {
		at = s.closed.At
	} else if !s.firing && !c.EndsAt.IsZero() {
		at = c.EndsAt
	}
	if !at.IsZero() {
		meta = append(meta, slackTime(at))
	}
	if len(meta) > 0 {
		blocks = append(blocks, slackContext(strings.Join(meta, "  ·  ")))
	}

	// The cause and who is mentioned
	// (a closed card's reason was escaped by close already); the cause is clipped before the mentions are added, so
	// no mention is cut
	text := s.text
	if s.closed == nil || s.closed.Why != "" {
		text = slackEscape(text)
	}
	text = slackClip(text, slackText-300)
	if m := slackMentions(n.Notify); m != "" {
		text = strings.TrimSpace(text + "\n" + m)
	}
	if text != "" {
		blocks = append(blocks, slackSection(text))
	}
	if s.detail != "" {
		blocks = append(blocks, slackContext(slackEscape(s.detail)))
	}
	if hold, icon := s.holdText(slackTime); hold != "" {
		blocks = append(blocks, slackContext(slackEmoji(icon)+" "+hold))
	}
	if model := c.Labels["model"]; model != "" {
		blocks = append(blocks, slackContext("Model: "+slackEscape(model)))
	}

	// The graph: the uploaded file, else the storage link
	alt := slackClip("Health graph of "+c.Labels["model"]+", focused on "+s.title+" ("+s.state+")", 1900)
	switch link := cmp.Or(n.Image.Light, n.Image.Dark); {
	case file != "":
		blocks = append(blocks, map[string]any{"type": "image", "slack_file": map[string]any{"id": file}, "alt_text": alt})
	case link != "" && !strings.HasPrefix(link, "data:"):
		blocks = append(blocks, map[string]any{"type": "image", "image_url": link, "alt_text": alt})
	default:
		if problem := imageProblem(n, n.Image); problem != "" {
			blocks = append(blocks, slackContext(":warning: Graph not shown: "+slackEscape(problem)))
		}
	}

	if actions := slackButtons(s.links(base)); actions != nil {
		blocks = append(blocks, map[string]any{"type": "actions", "elements": actions})
	}
	return SlackMessage{Text: slackEscape(s.heading), Blocks: blocks}
}

// slackButtons are the card's links as link buttons; a split button's menu entries follow it (Slack has no split buttons).
func slackButtons(links []link) []any {
	var out []any
	var add func(l link)
	add = func(l link) {
		out = append(out, map[string]any{"type": "button", "text": map[string]any{"type": "plain_text", "text": slackClip(l.title, slackButton)},
			"url": l.url, "action_id": "open_" + strconv.Itoa(len(out))})
		for _, m := range l.menu {
			add(m)
		}
	}
	for _, l := range links {
		add(l)
	}
	if len(out) > 25 {
		out = out[:25]
	}
	return out
}

// SlackThread is a reply in a card's thread: the changes, one per line, then their time; the tags mentioned first.
func SlackThread(lines []ThreadLine, at time.Time, notify []Tag) SlackMessage {
	var text []string
	if m := slackMentions(notify); m != "" {
		text = append(text, m)
	}
	for _, l := range lines {
		text = append(text, slackEmoji(l.Icon)+" *"+slackEscape(l.Text)+"*")
	}
	return SlackMessage{Text: slackEscape(ThreadSummary(lines)), Blocks: []map[string]any{
		slackSection(strings.Join(text, "\n")), slackContext(slackTime(at))}}
}
