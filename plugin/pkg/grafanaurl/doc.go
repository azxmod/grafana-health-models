// Package grafanaurl checks the address the plugins call Grafana at (the grafanaUrl setting of the app and of the
// datasource).
//
// Start here: Parse.
//
// Must not import: any other package of this module.
//
// Invariants: the plugins send Grafana's service account token to this address, so it is only an http or https URL
// with a host, without user info, query or fragment. Empty is allowed and means Grafana's own address (root_url).
package grafanaurl

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Parse returns the address without a trailing slash, "" when the setting is empty, or an error saying what is wrong.
func Parse(setting string) (string, error) {
	s := strings.TrimSpace(setting)
	if s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	switch {
	case err != nil:
		return "", fmt.Errorf("Grafana's internal address %q is not a URL", s)
	case u.Scheme != "http" && u.Scheme != "https":
		return "", errors.New("Grafana's internal address must start with http:// or https://")
	case u.Hostname() == "":
		return "", errors.New("Grafana's internal address needs a host, such as http://localhost:3000/")
	case u.User != nil:
		return "", errors.New("Grafana's internal address must not contain a user name or password")
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(s, "#"):
		return "", errors.New("Grafana's internal address must not contain a query or a fragment")
	}
	return strings.TrimRight(s, "/"), nil
}
