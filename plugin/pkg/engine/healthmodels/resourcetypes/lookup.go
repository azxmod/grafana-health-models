package resourcetypes

import "strings"

// Lookup is a resource type's name and icon. armType is the type as its provider names it, namespace/type[/child
// type] for Azure ("Microsoft.Sql/servers/databases"), Service::Resource for AWS or service.googleapis.com/Type for
// GCP. The name and icon are the effective catalogs' (set; nil: the shipped ones); a hidden or unlisted type gets
// its last segment split into words and singular ("…/frontDoors" → "Front door") and no icon. Both "" without a type.
func Lookup(armType string, set Set) (name, icon string) {
	if strings.TrimSpace(armType) == "" {
		return "", ""
	}
	if set == nil {
		set = defaults
	}
	if t, ok := set[strings.ToLower(strings.TrimSpace(armType))]; ok && !t.Hidden {
		return t.Name, t.Icon
	}
	segments := split(armType)
	if len(segments) < 2 {
		return "", ""
	}
	return words(segments[len(segments)-1]), ""
}

func split(armType string) []string {
	if strings.Contains(armType, "::") {
		return strings.Split(armType, "::")
	}
	return strings.Split(armType, "/")
}

// words splits a type name at its capitals, keeping an acronym whole, and makes the last word singular.
func words(t string) string {
	if t == "" {
		return ""
	}
	upper := func(i int) bool { return t[i] >= 'A' && t[i] <= 'Z' }
	var ws []string
	start := 0
	for i := 1; i < len(t); i++ {
		if upper(i) && (!upper(i-1) || (i+1 < len(t) && !upper(i+1))) {
			ws, start = append(ws, t[start:i]), i
		}
	}
	ws = append(ws, t[start:])
	last := ws[len(ws)-1]
	switch {
	case strings.HasSuffix(last, "ies"):
		last = last[:len(last)-3] + "y"
	case strings.HasSuffix(last, "sses"), strings.HasSuffix(last, "xes"):
		last = last[:len(last)-2]
	case strings.HasSuffix(last, "s") && !strings.HasSuffix(last, "ss") && !strings.HasSuffix(last, "is"):
		last = last[:len(last)-1]
	}
	ws[len(ws)-1] = last
	for i, w := range ws {
		if len(w) > 1 && strings.ToUpper(w) == w {
			continue // an acronym
		}
		ws[i] = strings.ToLower(w)
	}
	name := strings.Join(ws, " ")
	return strings.ToUpper(name[:1]) + name[1:]
}
