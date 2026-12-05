package card

import (
	"cmp"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The collapsed details on a resolved card, and the two labels of its toggle; the same for a long description.
const (
	detailsID = "details"
	showID    = "showDetails"
	hideID    = "hideDetails"
	// the same toggle as a chevron only, on the narrow widths
	descShort = "descShort"
	descFull  = "descFull"
	moreID    = "moreDescription"
	lessID    = "lessDescription"
)

// longDescription is the length from which a description may not fit 3 lines on a narrow card, so it gets a toggle.
const longDescription = 160

// description is Azure's alert description: up to 3 lines, and when it may be longer, a small "More ⌄" /
// "Less ⌃" toggle at its bottom right that swaps the 3 lines for the full text (Teams doesn't expand truncated text).
func description(text string) map[string]any {
	short := map[string]any{"type": "TextBlock", "id": descShort, "text": text, "wrap": true, "isSubtle": true, "maxLines": 3}
	if len([]rune(text)) < longDescription {
		delete(short, "id")
		return short
	}
	full := map[string]any{"type": "TextBlock", "id": descFull, "text": text, "wrap": true, "isSubtle": true, "isVisible": false}
	return map[string]any{"type": "ColumnSet", "columns": []any{
		map[string]any{"type": "Column", "width": "stretch", "items": []any{short, full}},
		map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Bottom",
			"selectAction": map[string]any{"type": "Action.ToggleVisibility", "title": "Show or hide the full description",
				"tooltip": "Show or hide the full description", "targetElements": []any{descShort, descFull, moreID, lessID}},
			"items": []any{toggleLabel(moreID, "More", "ChevronDown", true), toggleLabel(lessID, "Less", "ChevronUp", false)}},
	}}
}

// toggleColumn is one of the two chevrons of the details toggle (Details when collapsed, Hide details when open): a
// click on it shows or hides the details and swaps the chevrons. The action's title is the chevron's name for a screen
// reader and its tooltip.
func toggleColumn(id, icon, title string, visible bool) map[string]any {
	c := map[string]any{"type": "Column", "id": id, "width": "auto", "verticalContentAlignment": "Center",
		"selectAction": map[string]any{"type": "Action.ToggleVisibility", "title": title, "tooltip": title,
			"targetElements": []any{detailsID, showID, hideID}},
		"items": []any{map[string]any{"type": "Icon", "name": icon, "size": "xSmall", "color": "Accent"}}}
	if !visible {
		c["isVisible"] = false
	}
	return c
}

// toggleLabel is the small accent-colored "Details ⌄" / "Hide ⌃" label of the details toggle.
func toggleLabel(id, text, icon string, visible bool) map[string]any {
	l := map[string]any{"type": "ColumnSet", "id": id, "columns": []any{
		map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "TextBlock", "text": text, "color": "Accent", "size": "Small"},
		}},
		map[string]any{"type": "Column", "width": "auto", "spacing": "ExtraSmall", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "Icon", "name": icon, "size": "xxSmall", "color": "Accent"},
		}},
	}}
	if !visible {
		l["isVisible"] = false
	}
	return l
}

// graphImageElement is the graph as an Image (dark, with the light one as a themed URL), nil without one.
func graphImageElement(img GraphImage, alt string) map[string]any {
	if img.Dark == "" && img.Light == "" {
		return nil
	}
	image := map[string]any{"type": "Image", "url": cmp.Or(img.Dark, img.Light), "altText": alt,
		// Too small to read on the narrowest widths (meeting chat pane): the Health model button is there
		"targetWidth": "atLeast:Narrow", "msteams": map[string]any{"allowExpand": true}}
	if img.Dark != "" && img.Light != "" {
		// url is the dark image, so only the light one is named (an embedded image isn't repeated)
		image["themedUrls"] = []any{map[string]any{"theme": "Light", "url": img.Light}}
	}
	return image
}

// statusLine is a small warning line when something didn't work (the graph couldn't be made), so it isn't silent;
// nil without a problem.
func statusLine(problem string) map[string]any {
	if problem == "" {
		return nil
	}
	return map[string]any{"type": "ColumnSet", "columns": []any{
		map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "Icon", "name": "Warning", "size": "xxSmall", "color": "Warning"},
		}},
		map[string]any{"type": "Column", "width": "stretch", "spacing": "ExtraSmall", "verticalContentAlignment": "Center", "items": []any{
			map[string]any{"type": "TextBlock", "text": "Graph not shown: " + problem, "size": "Small", "isSubtle": true, "wrap": true},
		}},
	}}
}

// badge is a small label (Adaptive Cards Badge) in its own header column; older hosts show plain text.
// appearance Filled is solid; Tint with style Default is a light gray (Acknowledged: taken care of, in the background).
func badge(text, style, icon, appearance string) map[string]any {
	b := map[string]any{"type": "Badge", "text": text, "style": style, "appearance": appearance, "shape": "Rounded",
		"size": "Medium", "fallback": map[string]any{"type": "TextBlock", "text": text, "isSubtle": true, "size": "Small"}}
	if icon != "" {
		b["icon"] = icon
	}
	return map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{b}}
}

// severityStyle colors Azure's severity: Sev0 and Sev1 red, Sev2 amber, the rest blue; gray once resolved.
func severityStyle(sev string, firing bool) string {
	switch {
	case !firing:
		return "Subtle"
	case sev == "Sev0" || sev == "Sev1":
		return "Attention"
	case sev == "Sev2":
		return "Warning"
	}
	return "Informative"
}

// teamsTime uses Teams' card date and time functions, so each reader sees their own time zone.
func teamsTime(t time.Time) string {
	s := t.UTC().Format("2006-01-02T15:04:05Z")
	return "{{DATE(" + s + ", SHORT)}} {{TIME(" + s + ")}}"
}

// prefixed is prefix+s, or "" for an empty s.
func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

// AdaptiveThread is a reply in a card's thread (a phase change from PhaseLine, or the watcher's dependency
// changes): the changes, one per line (an icon and the bold colored text), then their time in a small line under them (not beside: a column squeezed the text in the narrow thread pane).
// No link back to the card: Teams handles a message link differently by where the reader is (it scrolls the
// thread pane, or opens the thread full page), and the card is always the thread's first message.
func AdaptiveThread(lines []ThreadLine, at time.Time, notify []Tag) map[string]any {
	var items []any
	var texts []string
	for i, l := range lines {
		row := map[string]any{"type": "ColumnSet", "columns": []any{
			map[string]any{"type": "Column", "width": "auto", "verticalContentAlignment": "Center", "items": []any{
				map[string]any{"type": "Icon", "name": l.Icon, "style": "Filled", "size": "xSmall", "color": l.Color},
			}},
			map[string]any{"type": "Column", "width": "stretch", "verticalContentAlignment": "Center", "items": []any{
				map[string]any{"type": "TextBlock", "text": l.Text, "weight": "Bolder", "wrap": true, "color": l.Color},
			}},
		}}
		if i > 0 {
			row["spacing"] = "Small"
		}
		items = append(items, row)
		texts = append(texts, l.Text)
	}
	items = append(items, map[string]any{"type": "TextBlock", "text": teamsTime(at), "isSubtle": true, "size": "Small", "wrap": true, "spacing": "Small"})
	msteams := map[string]any{"width": "Full"}
	if mention, entities := mentionParts(notify); mention != nil {
		items = append([]any{mention}, items...)
		msteams["entities"] = entities
	}
	box := map[string]any{"type": "Container", "items": items}
	summary := strings.Join(texts, ". ")
	return map[string]any{
		"type":    "message",
		"summary": ThreadSummary(lines),
		"attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive",
			"content": map[string]any{
				"$schema":      "http://adaptivecards.io/schemas/adaptive-card.json",
				"type":         "AdaptiveCard",
				"version":      "1.5",
				"msteams":      msteams,
				"speak":        summary,
				"fallbackText": summary,
				"body":         []any{box},
			},
		}},
	}
}

// modelLine is the small "Model: …" fact among the card's details (hidden while the card is collapsed); nil for an alert
// without a model (the errors rule).
func (s cardState) modelLine() map[string]any {
	model := s.alert.Labels["model"]
	if model == "" {
		return nil
	}
	return map[string]any{"type": "TextBlock", "text": "Model: " + healthmodels.EscapeMarkdown(model), "wrap": true,
		"isSubtle": true, "size": "Small", "spacing": "None"}
}
