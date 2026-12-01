package app

import (
	"mime"
	"net/http"
	"strings"
)

// formResources take a form (the Resolve, Mute pages' and the Alerts page's drawer's posts) and check the header of Grafana's frontend themselves
// (reply.FromFrontend).
var formResources = map[string]bool{"resolve": true, "mute": true, "handle": true}

// jsonOnly refuses a POST whose body a form on another site could have sent. A page on another site can post
// application/x-www-form-urlencoded, multipart/form-data and text/plain (or nothing) to Grafana with the visitor's
// cookies, and on an anonymous Grafana with its role; any other content type needs a CORS preflight, which Grafana
// refuses. So the JSON resources (and the catalog upload, YAML) accept only those types, and answer 415 otherwise.
func jsonOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !formResources[strings.Trim(r.URL.Path, "/")] {
			switch t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t {
			case "application/json", "application/yaml":
			default:
				http.Error(w, "send Content-Type: application/json", http.StatusUnsupportedMediaType)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
