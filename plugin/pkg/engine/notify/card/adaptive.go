package card

import (
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// wideMentions is how many tags share the facts row with the time at the wide widths; more go under it.
const wideMentions = 2

// AdaptiveMessage is the Teams message: an Adaptive Card 1.5: the header (state icon,
// heading, badges), Azure's description, a line with the time and the model, the muted line, the health graph image
// and link buttons. Teams only opens links (Action.OpenUrl). The graph image has the nested models opened along the
// failing path.
func AdaptiveMessage(n Notice) map[string]any {
	p, img := n.Payload, embeddedImage(n)
	s := noticeState(n)
	s.mute, s.muteKey, s.resolve, s.follow = n.Mute, MuteKey(TeamGroup(n.Team, GroupKey(p))), n.Resolve, n.Follow
	s.incident, s.number, s.flapped = n.Incident, n.IncidentNumber, n.Flapped
	s.ownerCard, s.notify = n.Mode == ModeOwner, n.Notify
	var entities []any
	s.mention, entities = mentionParts(n.Notify)
	if n.Closed != nil {
		if n.Closed.NoRecord || n.Closed.Replaced {
			return closedMessage(n.Closed.orphanText())
		}
		s.close(*n.Closed)
	}
	c := s.alert

	// The details: Azure's description (the cause), the graph
	var details []any
	var text any
	if s.text != "" {
		text = description(s.text)
		details = append(details, text)
	}
	short := len([]rune(s.text)) < longDescription
	// The model is a fact of the details, after the cause and before the graph (a collapsed card hides it with them)
	if line := s.modelLine(); line != nil {
		details = append(details, line)
	}
	if image := graphImageElement(img, "Health graph of "+c.Labels["model"]+", focused on "+s.title+" ("+s.state+")"); image != nil {
		details = append(details, image)
	}

	body := []any{s.header()}
	body = append(body, s.metaRows()...)
	msteams := map[string]any{"width": "Full"}
	if entities != nil {
		msteams["entities"] = entities // the mentions themselves are in the cause rows, or in the details
	}
	actions := s.buttons(strings.TrimRight(p.ExternalURL, "/"))
	cardActions := actions
	status := statusLine(imageProblem(n, img))
	muted := s.mutedLine()
	// A firing card shows everything. A resolved one is collapsed, so the channel isn't filled with large cards: one
	// line, with the details behind Show details (Action.ToggleVisibility, handled by the Teams client).
	if s.firing {
		// Azure's description (the cause) with the mentions, then the graph
		if s.text != "" {
			details = details[1:]
		}
		body = append(body, s.causeRows(text, short)...)
		if muted != nil {
			body = append(body, muted)
		}
		body = append(body, details...)
		if status != nil {
			body = append(body, status)
		}
		if s.detail != "" {
			// The read error as Grafana gave it, behind the Details toggle of the header
			body = append(body, map[string]any{"type": "Container", "id": detailsID, "isVisible": false, "items": []any{
				map[string]any{"type": "TextBlock", "text": healthmodels.EscapeMarkdown(s.detail), "wrap": true, "isSubtle": true, "size": "Small"}}})
		}
	} else {
		// Collapsed: a small "Details ⌄" / "Hide ⌃" toggle at the right (the whole column is clickable) that shows
		// the rest: the cause as it was while the card fired with the tags it mentioned (the same rows as the open
		// card's), the graph, the status line and the buttons (the card has no card-level actions then)
		if s.text != "" {
			details = details[1:]
		}
		details = append(s.causeRows(text, short), details...)
		if status != nil {
			details = append(details, status)
		}
		if muted != nil {
			details = append([]any{muted}, details...)
		}
		// Teams refuses an ActionSet without actions ("Malformed activity payload"): a card without links has none
		if len(actions) > 0 {
			details = append(details, map[string]any{"type": "ActionSet", "actions": actions})
		}
		body = append(body, map[string]any{"type": "Container", "id": detailsID, "isVisible": false, "items": details})
		cardActions = nil
	}

	return map[string]any{
		"type": "message",
		// What Teams' Activity feed and toasts show instead of "Card" (the activity's summary)
		"summary": s.heading,
		"attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive",
			"content": map[string]any{
				"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
				"type":    "AdaptiveCard",
				"version": "1.5",
				"msteams": msteams,
				// Spoken
				"speak":        s.heading + prefixed(" in ", c.Labels["model"]),
				"fallbackText": s.heading,
				"body":         body,
				"actions":      cardActions,
			},
		}},
	}
}

// modeColumns are the small "icon + Following · read-only" in the muted text color: the icon, and with word the
// word after it.
func (s cardState) modeColumns(word bool) []any {
	cols := []any{map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
		map[string]any{"type": "Icon", "name": s.modeIcon(), "size": "xxSmall", "color": "Default"}}}}
	if word {
		cols = append(cols, map[string]any{"type": "Column", "width": "auto", "spacing": "ExtraSmall", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "TextBlock", "text": s.shownMode(), "size": "Small", "isSubtle": true, "wrap": true}}})
	}
	return cols
}

// header is the card's first line: the state's icon and the heading in the state's color, then from the standard width
// the mode and the badges (Azure's state, the severity); below it they are the row under it (metaRows).
// Compact: no colored band (Teams pads a styled container generously); theme colors, so the contrast holds in
// light, dark and high contrast.
func (s cardState) header() map[string]any {
	color := map[string]string{"attention": "Attention", "warning": "Warning", "good": "Good"}[s.style]
	columns := []any{
		map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "Icon", "name": s.icon, "style": "Filled", "size": "Small", "color": color},
		}},
		map[string]any{"type": "Column", "width": "stretch", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "TextBlock", "text": s.heading, "weight": "Bolder", "wrap": true, "color": color},
		}},
	}
	// What the channel does with the card: the small eye and the mode in muted text, before the badges (no row of its
	// own: a closed card keeps its height). Below the standard width a firing card keeps the line for the title and has
	// them as the row under it (metaRows); a card that no longer fires is one row down to narrow, with the mode as its
	// icon only from narrow, and has them under the title at very narrow.
	badgesFrom := "atLeast:standard"
	if !s.firing {
		badgesFrom = "atLeast:narrow"
	}
	if s.shownMode() != "" {
		columns = append(columns, map[string]any{"type": "Column", "width": "auto", "targetWidth": "atLeast:standard", "verticalContentAlignment": "Center",
			"items": []any{map[string]any{"type": "ColumnSet", "columns": s.modeColumns(true)}}})
		if !s.firing {
			icon := s.modeColumns(false)[0].(map[string]any)
			icon["targetWidth"] = "Narrow"
			columns = append(columns, icon)
		}
	}
	for _, b := range s.badges() {
		b["targetWidth"] = badgesFrom
		columns = append(columns, b)
	}
	if !s.firing || s.detail != "" {
		columns = append(columns, s.toggleColumns()...) // the collapsed card is this one row
	}
	return map[string]any{"type": "ColumnSet", "columns": columns}
}

// badges are the header's badges, one column each: Azure's alert state while it fires (New, or Acknowledged once
// someone takes it in Azure), and the severity. Muting shows in its own line under the facts.
func (s cardState) badges() []map[string]any {
	var out []map[string]any
	labels := s.alert.Labels
	if s.firing {
		switch {
		case strings.EqualFold(labels["azure_state"], "Acknowledged"):
			// Ack, short for the header; the hint says it in full and where
			ack := badge("Ack", "Default", "Checkmark", "Tint")
			ack["items"].([]any)[0].(map[string]any)["tooltip"] = "Acknowledged in Azure"
			out = append(out, ack)
		case strings.EqualFold(labels["azure_state"], "New"):
			out = append(out, badge("New", "Default", "", "Filled"))
		}
	}
	if sev := labels["severity"]; sev != "" {
		out = append(out, badge(sev, severityStyle(sev, s.firing), "", "Filled"))
	}
	if s.number > 0 {
		out = append(out, badge(s.incidentText(), "Default", "", "Tint"))
	}
	if s.flapped > 0 {
		out = append(out, badge(FlapBadge(s.flapped), "Warning", "", "Tint"))
	}
	return out
}

// causeRows are the card's description (the cause) and the mentions. text is the description element (nil without
// one), short whether it is a single line of text. From the standard width a short description with at most
// wideMentions tags has them at its right end; otherwise, and at narrow, the mentions are one wrapped line under it, so
// the text is never squeezed. At very narrow they are a line each, so no tag breaks inside. A card without a
// description has the mentions alone.
func (s cardState) causeRows(text any, short bool) []any {
	if s.mention == nil {
		if text == nil {
			return nil
		}
		return []any{text}
	}
	joined := map[string]any{"type": "TextBlock", "text": s.mention["text"], "wrap": true, "size": "Small", "spacing": "Small"}
	var very []any
	if text != nil {
		very = append(very, text)
	}
	very = append(very, s.mentionLines()...)
	veryRow := map[string]any{"type": "Container", "targetWidth": "VeryNarrow", "items": very}
	switch {
	case text == nil:
		joined["targetWidth"] = "atLeast:narrow"
		return []any{joined, veryRow}
	case !short || len(s.notify) > wideMentions:
		return []any{map[string]any{"type": "Container", "targetWidth": "atLeast:narrow", "items": []any{text, joined}}, veryRow}
	}
	right := map[string]any{"type": "TextBlock", "text": s.mention["text"], "wrap": true, "size": "Small", "horizontalAlignment": "Right"}
	wide := map[string]any{"type": "ColumnSet", "targetWidth": "atLeast:standard", "columns": []any{
		map[string]any{"type": "Column", "width": "stretch", "items": []any{text}},
		map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{right}}}}
	narrow := map[string]any{"type": "Container", "targetWidth": "Narrow", "items": []any{text, joined}}
	return []any{wide, narrow, veryRow}
}

// mentionLines are the mentions at very narrow: one line per tag when there are several, so a tag never breaks inside
// and the tags don't read as one run.
func (s cardState) mentionLines() []any {
	if len(s.notify) < 2 {
		return []any{map[string]any{"type": "TextBlock", "text": s.mention["text"], "wrap": true, "size": "Small", "spacing": "Small"}}
	}
	var out []any
	for i, t := range s.notify {
		spacing := "None"
		if i == 0 {
			spacing = "Small"
		}
		out = append(out, map[string]any{"type": "TextBlock", "text": "<at>" + t.Name + "</at>", "wrap": true, "size": "Small", "spacing": spacing})
	}
	return out
}

// metaRows are the mode and the badges directly under the title where the header keeps the line for the title (none
// for a card with neither). A firing card has one row at narrow and below: at narrow the mode is its icon and word, at
// very narrow its icon only, so the row never wraps. A card that no longer fires has the row at very narrow only (icon
// only), since from narrow its header is one row.
func (s cardState) metaRows() []any {
	var badges []any
	for _, b := range s.badges() {
		badges = append(badges, b) // badges() are columns already
	}
	row := func(width string, mode []any) map[string]any {
		return map[string]any{"type": "ColumnSet", "targetWidth": width, "spacing": "Small", "columns": append(append([]any{}, mode...), badges...)}
	}
	var mode []any
	if s.shownMode() != "" {
		mode = s.modeColumns(false)
	}
	switch {
	case len(mode) == 0 && len(badges) == 0:
		return nil
	case !s.firing:
		return []any{row("VeryNarrow", mode)}
	case len(mode) == 0:
		return []any{row("atMost:narrow", nil)}
	}
	return []any{row("Narrow", s.modeColumns(true)), row("VeryNarrow", mode)}
}

// toggleColumns are the Details toggle at the right end of the header of a card that doesn't fire: a chevron, down while
// the details are hidden and up while they show, the same at every width.
func (s cardState) toggleColumns() []any {
	return []any{toggleColumn(showID, "ChevronDown", "Details", true), toggleColumn(hideID, "ChevronUp", "Hide details", false)}
}

// buttons are the card's links (cardState.links) as split buttons (Action.OpenUrl with menuActions, Adaptive Cards
// 1.5): a click takes the link, the dropdown holds the ones behind it. base is Grafana's URL.
func (s cardState) buttons(base string) []any {
	var actions []any
	for _, l := range s.links(base) {
		actions = append(actions, openURL(l))
	}
	return actions
}

// openURL is a link as an Action.OpenUrl, with its menu as menuActions.
func openURL(l link) map[string]any {
	b := map[string]any{"type": "Action.OpenUrl", "title": l.title, "url": l.url, "iconUrl": "icon:" + l.icon}
	if len(l.menu) > 0 {
		var menu []any
		for _, m := range l.menu {
			menu = append(menu, openURL(m))
		}
		b["menuActions"] = menu
	}
	return b
}

// closedMessage is the short card that replaces a message the plugin had no record of, closed with Resolve: one line,
// no buttons.
func closedMessage(text string) map[string]any {
	return map[string]any{
		"type":    "message",
		"summary": text,
		"attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive",
			"content": map[string]any{
				"$schema":      "http://adaptivecards.io/schemas/adaptive-card.json",
				"type":         "AdaptiveCard",
				"version":      "1.5",
				"msteams":      map[string]any{"width": "Full"},
				"speak":        text,
				"fallbackText": text,
				"body": []any{map[string]any{"type": "ColumnSet", "columns": []any{
					map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
						map[string]any{"type": "Icon", "name": "CheckmarkCircle", "style": "Filled", "size": "Small", "color": "Good"}}},
					map[string]any{"type": "Column", "width": "stretch", "verticalContentAlignment": "Center", "items": []any{
						map[string]any{"type": "TextBlock", "text": text, "wrap": true, "weight": "Bolder", "color": "Good"}}},
				}}},
			},
		}},
	}
}

// mutedLine is the small line saying the commitment is muted ("Muted until <time> by <login>: <reason>") or in
// maintenance ("Maintenance <name>: <reason>, until <time>"), nil when it isn't. The time is the reader's own (teamsTime).
func (s cardState) mutedLine() map[string]any {
	if s.mute == nil {
		return nil
	}
	text, icon := s.holdText(teamsTime)
	return map[string]any{"type": "ColumnSet", "columns": []any{
		map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "Icon", "name": icon, "size": "xxSmall", "color": "Default"},
		}},
		map[string]any{"type": "Column", "width": "stretch", "spacing": "ExtraSmall", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "TextBlock", "text": text, "size": "Small", "isSubtle": true, "wrap": true},
		}},
	}}
}
