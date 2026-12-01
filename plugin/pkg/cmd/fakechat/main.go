// Command fakechat serves the fake chat channel (pkg/engine/channels/teams/teamsfake) for a local Grafana: docker-compose's
// fakechat service. Not part of the plugin: it is not built into dist/ and not in the Magefile.
//
//	fakechat [-addr :9199]    (FAKECHAT_ADDR sets the default)
//
// The Bot Connector calls are answered under any path prefix (the plugin uses http://fakechat:9199/teams/); the record
// of what was received is at GET /_fake/activities (DELETE resets it); POST /_fake/channels and /_fake/removed set the
// roster of channels the bot is in (the header of pkg/engine/channels/teams/teamsfake). The fake Slack API
// (pkg/engine/channels/slack/slackfake) is served under /slack/ (the plugin uses http://fakechat:9199/slack/api/), its
// records at GET /_fake/slack/messages (DELETE resets), the user groups at /_fake/slack/groups and the channels the bot
// is in at POST /_fake/slack/channels. The fake Microsoft Graph (pkg/engine/directory/graphfake) is served under /graph/
// (the plugin uses http://fakechat:9199/graph/v1.0), the groups are set with PUT /_fake/graph/groups and the mode with
// POST /_fake/graph/mode.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/slack/slackfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory/graphfake"
)

func main() {
	def := os.Getenv("FAKECHAT_ADDR")
	if def == "" {
		def = ":9199"
	}
	addr := flag.String("addr", def, "address to listen on")
	flag.Parse()
	log.Printf("fake chat channel on %s (records at /_fake/activities)", *addr)
	slack := slackfake.New()
	slack.Prefix = "/slack"
	mux := http.NewServeMux()
	// The fake Slack API is under /slack/ (api/<method>, upload/<id>); its records and settings are at /_fake/slack/…
	mux.Handle("/slack/", http.StripPrefix("/slack", slack))
	mux.Handle("/_fake/slack/", http.StripPrefix("/_fake/slack", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/_fake" + r.URL.Path
		slack.ServeHTTP(w, r)
	})))
	// The fake Graph keeps the whole path (its paging links point back at it)
	graph := graphfake.New()
	mux.Handle("/graph/", graph)
	mux.Handle("/_fake/graph/", graph)
	mux.Handle("/", teamsfake.New())
	log.Fatal(http.ListenAndServe(*addr, mux))
}
