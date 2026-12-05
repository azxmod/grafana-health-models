package settingsfile

import "strings"

// env reads an environment reference, a value that is not blank.
func (r *resolver) env(name string) (string, bool) {
	if r.in.Env == nil {
		return "", false
	}
	v, ok := r.in.Env(name)
	return v, ok && strings.TrimSpace(v) != ""
}
