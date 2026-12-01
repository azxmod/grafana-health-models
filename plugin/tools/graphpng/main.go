// Command graphpng writes the graph image of a model as a card shows it, drawn by the app's own drawer
// (pkg/engine/notify/graphdraw), without Grafana's image renderer. It reads the model's graph through a Grafana's datasource
// query (the nested models opened along the failing path, over the last 24 hours, as the cards' images do) and draws
// it.
//
//	go run ./tools/graphpng -url http://localhost:3001 -model custom/online-shop -o graph.png \
//	    [-theme dark|light] [-entity <id>] [-caption text]|light] [-entity <id>] [-user admin:admin] [-v]
//
// -entity focuses the image on an entity (the rest is dimmed), as the image of an alert card is.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graphdraw"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// basicAuth makes the client call Grafana as a user (the tool has no service account token).
type basicAuth struct{ user, password string }

func (b basicAuth) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Del("Authorization")
	r.SetBasicAuth(b.user, b.password)
	return http.DefaultTransport.RoundTrip(r)
}

func main() {
	url := flag.String("url", "http://localhost:3000", "Grafana URL")
	user := flag.String("user", "admin:admin", "user:password of a Grafana user that may query the datasource")
	model := flag.String("model", "", "model ID, as the datasource lists it (required)")
	entity := flag.String("entity", "", "entity to focus on: the rest is dimmed")
	caption := flag.String("caption", "", "caption at the top left, as a card's image has it: \"<model> · <tenant>\"")
	theme := flag.String("theme", "dark", "dark or light")
	out := flag.String("o", "graph.png", "output PNG")
	plain := flag.Bool("plain", false, "the whole expanded graph, not the entity's view (graph.EntityView: what an alert on an entity that is not a commitment shows)")
	verbose := flag.Bool("v", false, "print timings")
	flag.Parse()
	if *model == "" {
		fmt.Fprintln(os.Stderr, "-model is required")
		flag.Usage()
		os.Exit(2)
	}
	name, password, _ := strings.Cut(*user, ":")
	c := grafana.NewClient(*url, "", &http.Client{Transport: basicAuth{name, password}, Timeout: time.Minute})

	view := false
	t0 := time.Now()
	nodes, edges, err := graph.ReadImage(context.Background(), c, *model, *entity, false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !*plain {
		nodes, edges, view = graph.EntityView(nodes, edges, *entity)
	}
	t1 := time.Now()
	png, err := graphdraw.Draw(context.Background(), nodes, edges, graphdraw.Options{Theme: *theme, Focus: *entity, View: view, Caption: *caption})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, png, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *verbose {
		fmt.Fprintf(os.Stderr, "%d entities, query %v, draw %v, %d bytes\n", len(nodes), t1.Sub(t0).Round(time.Millisecond),
			time.Since(t1).Round(time.Millisecond), len(png))
	}
}
