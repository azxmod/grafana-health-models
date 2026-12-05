package card

import (
	"strings"
	"testing"
	"time"
)

var widths = []string{"VeryNarrow", "Narrow", "Standard", "Wide"}

// shownAt is whether Teams shows an element with this targetWidth at the width.
func shownAt(target, width string) bool {
	order := map[string]int{"verynarrow": 0, "narrow": 1, "standard": 2, "wide": 3}
	w := order[strings.ToLower(width)]
	t := strings.ToLower(target)
	switch {
	case t == "":
		return true
	case strings.HasPrefix(t, "atleast:"):
		return w >= order[strings.TrimPrefix(t, "atleast:")]
	case strings.HasPrefix(t, "atmost:"):
		return w <= order[strings.TrimPrefix(t, "atmost:")]
	}
	return w == order[t]
}

// shownBody is the card's body as one width shows it: the elements whose targetWidth fits, in order, flattened to
// the leaves that matter here (badges, texts) with their text.
func shownBody(el any, width string, out *[]string) {
	switch v := el.(type) {
	case []any:
		for _, e := range v {
			shownBody(e, width, out)
		}
	case map[string]any:
		if tw, _ := v["targetWidth"].(string); !shownAt(tw, width) {
			return
		}
		switch v["type"] {
		case "Badge":
			*out = append(*out, "badge:"+v["text"].(string))
			return
		case "TextBlock":
			*out = append(*out, "text:"+v["text"].(string))
			return
		case "Icon":
			*out = append(*out, "icon:"+v["name"].(string))
			return
		}
		for _, k := range []string{"columns", "items"} {
			shownBody(v[k], width, out)
		}
	}
}

// The same rules in every state and kind of card: the header has the title (and the chevron of a resolved card); the
// mode and the badges follow it in the header from the standard width and are one row directly under it at narrow and
// very narrow, above the cause; the mentions are one line at narrow and one line per tag at very narrow.
func TestNarrowRulesInEveryState(t *testing.T) {
	tags := []Tag{{ID: "a", Name: "oncall"}, {ID: "b", Name: "app-team"}, {ID: "c", Name: "platform"}}
	firing := func(state string, mod func(*Alert)) Payload {
		a := alert("firing", state)
		if mod != nil {
			mod(&a)
		}
		return Payload{ExternalURL: "https://g/", Alerts: []Alert{a}}
	}
	ack := func(a *Alert) { a.Labels["azure_state"] = "Acknowledged" }
	muted := &Muted{Until: time.Date(2026, 10, 22, 14, 0, 0, 0, time.UTC), By: "admin", Reason: "fix"}
	errAlert := Alert{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"}, Annotations: map[string]string{"Error": "expired"}}
	cases := map[string]Notice{
		"unhealthy":               {Payload: firing("Unhealthy", nil), Mode: ModeAssigned},
		"degraded owner":          {Payload: firing("Degraded", nil), Mode: ModeOwner},
		"acknowledged":            {Payload: firing("Unhealthy", ack), Mode: ModeAssigned},
		"muted":                   {Payload: firing("Unhealthy", nil), Mode: ModeAssigned, Mute: muted},
		"following":               {Payload: firing("Unhealthy", nil), Follow: &Following{}},
		"1 mention":               {Payload: firing("Unhealthy", nil), Mode: ModeAssigned, Notify: tags[:1]},
		"2 mentions":              {Payload: firing("Unhealthy", nil), Mode: ModeAssigned, Notify: tags[:2]},
		"3 mentions":              {Payload: firing("Unhealthy", nil), Mode: ModeAssigned, Notify: tags},
		"3 mentions acknowledged": {Payload: firing("Unhealthy", ack), Mode: ModeOwner, Notify: tags},
		"long cause, 1 mention": {Payload: firing("Unhealthy", func(a *Alert) { a.Labels["description"] = strings.Repeat("slow ", 40) }),
			Mode: ModeAssigned, Notify: tags[:1]},
		"resolved":                   {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeAssigned},
		"resolved mention":           {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeFollowing, Notify: tags},
		"resolved cause, 1 mention":  {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeAssigned, Notify: tags[:1], Cause: "Cause: Web frontend"},
		"resolved cause, 3 mentions": {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeFollowing, Notify: tags, Cause: "Cause: Web frontend"},
		"owner resolved":             {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeOwner},
		"owner resolved mention":     {Payload: Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, Mode: ModeOwner, Notify: tags},
		"owner muted":                {Payload: firing("Unhealthy", nil), Mode: ModeOwner, Mute: muted},
		"datasource error":           {Payload: Payload{Alerts: []Alert{errAlert}}},
	}
	for name, n := range cases {
		t.Run(name, func(t *testing.T) {
			content := AdaptiveMessage(n)["attachments"].([]any)[0].(map[string]any)["content"].(map[string]any)
			if columnInColumn(content["body"]) {
				t.Errorf("a Column sits inside a Column")
			}
			resolved := n.Payload.Alerts[0].Status == "resolved"
			shown := map[string][]string{}
			for _, w := range widths {
				var out []string
				shownBody(content["body"], w, &out)
				var kept []string
				for _, e := range out {
					switch {
					case strings.HasPrefix(e, "icon:Chevron"):
					case wordless(w, resolved) && isModeWord(e):
						t.Errorf("the mode word %q is shown at %s", e, w) // its icon only
					default:
						kept = append(kept, e)
					}
				}
				shown[w] = kept
			}
			// Title, then the mode, then the badges, then the cause: the same order at every width (the word only
			// below very narrow)
			wideHead := shown["Wide"][:headLen(shown["Wide"])]
			for _, w := range widths {
				var want []string
				for _, e := range wideHead {
					if !wordless(w, resolved) || !isModeWord(e) {
						want = append(want, e)
					}
				}
				if len(shown[w]) < len(want) || strings.Join(shown[w][:len(want)], "|") != strings.Join(want, "|") {
					t.Errorf("at %s the title, mode and badges are %v, want %v first", w, shown[w], want)
				}
			}
			hasBadge, hasMode := false, false
			for _, e := range shown["Wide"] {
				hasBadge = hasBadge || strings.HasPrefix(e, "badge:")
				hasMode = hasMode || strings.HasPrefix(e, "icon:Person") || e == "icon:Eye"
			}
			if hasMode != (n.Follow != nil) {
				t.Errorf("mode shown %v for mode %q", hasMode, n.Mode)
			}
			var mentionTexts func(w string) []string
			mentionTexts = func(w string) []string {
				var m []string
				for _, e := range shown[w] {
					if strings.Contains(e, "<at>") {
						m = append(m, e)
					}
				}
				return m
			}
			if len(n.Notify) > 0 && n.Payload.Alerts[0].Status == "firing" {
				if m := mentionTexts("Narrow"); len(m) != 1 || strings.Count(m[0], "<at>") != len(n.Notify) {
					t.Errorf("at narrow the mentions are %v, want one line with all %d tags", m, len(n.Notify))
				}
				want := 1
				if len(n.Notify) > 1 {
					want = len(n.Notify)
				}
				if m := mentionTexts("VeryNarrow"); len(m) != want {
					t.Errorf("at very narrow the mentions are %v, want %d", m, want)
				}
			}
		})
	}
}

// headLen is how many leading entries of a card's shown body are the title, the mode and the badges.
func headLen(wide []string) int {
	n := 0
	for i, e := range wide {
		if i < 2 || strings.HasPrefix(e, "badge:") || strings.HasPrefix(e, "icon:Person") || e == "icon:Eye" ||
			(i > 0 && strings.HasPrefix(wide[i-1], "icon:Person") || i > 0 && wide[i-1] == "icon:Eye") {
			n = i + 1
			continue
		}
		break
	}
	return n
}

// columnInColumn finds a Column that sits directly in another Column's items, which Adaptive Cards doesn't render.
func columnInColumn(el any) bool {
	switch v := el.(type) {
	case []any:
		for _, e := range v {
			if columnInColumn(e) {
				return true
			}
		}
	case map[string]any:
		if v["type"] == "Column" {
			for _, it := range v["items"].([]any) {
				if m, ok := it.(map[string]any); ok && m["type"] == "Column" {
					return true
				}
			}
		}
		return columnInColumn(v["columns"]) || columnInColumn(v["items"]) || columnInColumn(v["body"])
	}
	return false
}

func isModeWord(e string) bool {
	return e == "text:"+CopyLabel
}

// wordless is whether the mode shows as its icon only at the width: at very narrow, and at narrow on a resolved card.
func wordless(width string, resolved bool) bool {
	return width == "VeryNarrow" || (width == "Narrow" && resolved)
}
