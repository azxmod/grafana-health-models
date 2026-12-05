// Command card posts a test alert card through the app's notify endpoint, without waiting for Azure.
//
//	go run ./tools/card firing|degraded|resolved|error|error-resolved [-entity checkout] [-ack] [-long] [-grafana-alert]
//	    [-follow "Platform team" [-follow-filter unhealthy]] [-real]
//	go run ./tools/card -unfollow "Platform team"
//	go run ./tools/card demo
//	go run ./tools/card thread [-entity checkout]
//
// It sends the body Grafana's webhook contact point sends (cardtest builds it), for the test model (stack/models/azure/, its
// real model ID, so the graph is rendered for real). The card goes where real ones go (the Grafana teams subscribed (Assigned) to
// the entity, else the model's owner: the Teams bot, a team's Workflow
// link or the fake chat channel), titled "TEST · …" and kept apart from real alerts' cards (label test=true):
// firing, then resolved, updates the same test card. Real alerts stay the end-to-end test (stack/models/azure/README.md).
//
// A test card held back by a mute or a maintenance window is never posted when it ends: the app then posts what of the
// group still fires in Grafana's Alertmanager, and a test card is no Grafana alert.
//
// demo posts a set of cards for screenshots, titled like real ones (no "TEST ·") but kept apart from real alerts'
// cards and from earlier demo runs (label demo=<run>): five resolved (collapsed), one degraded (acknowledged) and
// one unhealthy, oldest first, with Since times spread over the last hours.
//
// thread posts one new card (like demo) and takes it through Degraded, Unhealthy, Acknowledged and Recovered, so each
// change shows in the card's thread (the Teams bot or the fake chat channel). It changes nothing in Azure: for a real
// end-to-end run, make the test model fail (`stack/models/azure/signals.sh report web Unhealthy`), so Azure fires its alert
// and the real rule posts a real card.
//
// Locally (GRAFANA_URL, else GRAFANA_PORT, else :3000) the cards are for the custom demo model (custom/online-shop,
// the test model's shape, no Azure), as alerts Grafana raised from its health states. -azure posts to the Grafana in
// Azure (examples/azure-container-apps; AZURE_TF_DIR, AZURE_GRAFANA_URL and AZURE_GRAFANA_PASSWORD) for the
// test model example-shop, found by name in that Grafana's model list, as Azure alerts (-grafana-alert: as Grafana's).
// -json prints one JSON object per posted notification instead of a line of text.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card/cardtest"
)

const (
	notifyPath = "/api/plugins/azxmod-healthmodels-app/resources/notify"
	// The app answers 503 when the card's images aren't ready within its wait (docs/notifications/graph-images.md); Grafana sends
	// the notification again on its next flush, a check interval (30 s) later: so does this, for up to 3 minutes.
	retryEvery = 30 * time.Second
	retryFor   = 180 * time.Second
)

type options struct {
	entity       string
	model        string
	ack, long    bool
	grafanaAlert bool
	azure        bool
	json         bool
	// follow is a Grafana team (name or ID) made to follow the model first, so its channel gets a copy
	follow, followFilter string
	// unfollow ends a team's follow of the model; real lets -follow and -unfollow change a Grafana that posts to real Teams
	unfollow string
	real     bool
}

// poster posts notifications to one Grafana.
type poster struct {
	url, auth    string
	json         bool
	grafanaAlert bool
	modelID      string
	entityOf     string // with -model: the entity the cards are for
	fake         bool   // the Grafana posts to the fake chat channel (GRAFANA_TEAMS_FAKE), so -follow is safe
	client       *http.Client
	sleep        func(time.Duration)
	out, log     io.Writer
}

// result is what one post did, for -json.
type result struct {
	Kind    string       `json:"kind"`
	Entity  string       `json:"entity,omitempty"`
	Status  int          `json:"http"`
	Seconds float64      `json:"seconds"`
	Retries int          `json:"retries"`
	Group   string       `json:"group"`
	Payload card.Payload `json:"payload"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "card:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	var o options
	fs := flag.NewFlagSet("card", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: card %s|demo|thread [flags]\n\n", strings.Join(cardtest.Kinds, "|"))
		fs.PrintDefaults()
	}
	fs.StringVar(&o.entity, "entity", "checkout", "the commitment: "+strings.Join(cardtest.EntityIDs, ", "))
	fs.StringVar(&o.model, "model", "", "another local custom model (custom/commitments) for the card of its entity -entity; its alert description is the nested signal's name, as an entity that nests a model has")
	fs.BoolVar(&o.ack, "ack", false, "as if acknowledged in Azure")
	fs.BoolVar(&o.long, "long", false, "a long commitment name and description (wrapping)")
	fs.BoolVar(&o.grafanaAlert, "grafana-alert", false, "-azure: as an alert Grafana raised from health states (source grafana), not Azure's")
	fs.BoolVar(&o.azure, "azure", false, "the Grafana in Azure and the test model example-shop, instead of the local Grafana and the custom demo model")
	fs.BoolVar(&o.json, "json", false, "print one JSON object per posted notification")
	fs.StringVar(&o.follow, "follow", "", "a Grafana team (name or ID) made to follow the model first, so its channel gets a Following copy of the card")
	fs.StringVar(&o.followFilter, "follow-filter", "all", "with -follow: which copies start: all, unhealthy or commitments")
	fs.StringVar(&o.unfollow, "unfollow", "", "a Grafana team (name or ID) that stops following the model (cleans up -follow); posts nothing")
	fs.BoolVar(&o.real, "real", false, "let -follow and -unfollow change a Grafana that posts to real Teams (by default only one on the fake chat channel: GRAFANA_TEAMS_FAKE in .env, a worktree's Grafana)")
	// Flags may come before or after the kind
	var kind string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return errors.New("see -h")
		}
		if fs.NArg() == 0 {
			break
		}
		if kind != "" {
			return fmt.Errorf("unexpected argument %q", fs.Arg(0))
		}
		kind, args = fs.Arg(0), fs.Args()[1:]
	}
	if kind == "" && o.unfollow == "" {
		return fmt.Errorf("say what to post: %s, demo or thread (-h lists the options)", strings.Join(cardtest.Kinds, ", "))
	}
	if kind != "" && kind != "demo" && kind != "thread" && !slices.Contains(cardtest.Kinds, kind) {
		return fmt.Errorf("unknown kind %q: %s, demo or thread", kind, strings.Join(cardtest.Kinds, ", "))
	}
	if _, ok := cardtest.Entities[o.entity]; !ok && o.model == "" {
		return fmt.Errorf("unknown entity %q: %s", o.entity, strings.Join(cardtest.EntityIDs, ", "))
	}

	p := &poster{json: o.json, client: &http.Client{Timeout: 120 * time.Second}, sleep: time.Sleep, out: stdout, log: stderr}
	if !o.azure {
		// The custom demo model: its alerts are Grafana's, raised from its health states
		p.url, p.auth = localGrafana()
		p.modelID, p.grafanaAlert = localModel, true
		if o.model != "" {
			p.modelID, p.entityOf = o.model, o.entity
		}
		p.fake = value("GRAFANA_TEAMS_FAKE") != ""
	} else {
		var err error
		if p.url, p.auth, err = azureGrafana(); err != nil {
			return err
		}
		if p.modelID, err = modelID(p.client, p.url, p.auth, azureModel); err != nil {
			return err
		}
		p.grafanaAlert = o.grafanaAlert
	}
	if o.follow != "" || o.unfollow != "" {
		if err := p.mayFollow(o); err != nil {
			return err
		}
	}
	if o.unfollow != "" {
		if err := p.stopFollowing(o.unfollow); err != nil || kind == "" {
			return err
		}
	}
	if o.follow != "" {
		if err := p.follow(o.follow, o.followFilter); err != nil {
			return err
		}
	}
	switch kind {
	case "demo":
		return p.demo()
	case "thread":
		return p.thread(o)
	}
	return p.send(cardtest.Spec{Kind: kind, Entity: o.entity, Ack: o.ack, Long: o.long})
}

func (p *poster) demo() error {
	run := time.Now().UTC().Format("20060102150405")
	for _, d := range cardtest.Demo {
		kind := "firing"
		if d.State == "Degraded" {
			kind = "degraded"
		}
		s := cardtest.Spec{Kind: kind, Entity: d.Entity, Ack: d.Ack, Ago: d.Ago, Demo: run}
		if err := p.send(s); err != nil {
			return err
		}
		if d.Lasted > 0 {
			s.Kind, s.State, s.ResolvedAgo = "resolved", d.State, d.Ago-d.Lasted
			if err := p.send(s); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *poster) thread(o options) error {
	run := time.Now().UTC().Format("20060102150405")
	steps := []cardtest.Spec{
		{Kind: "degraded"},                                // the card is posted
		{Kind: "firing"},                                  // Unhealthy: updated, a reply in its thread
		{Kind: "firing", Ack: true},                       // Acknowledged
		{Kind: "resolved", State: "Unhealthy", Ack: true}, // Recovered
	}
	for _, s := range steps {
		s.Entity, s.Ago, s.Demo = o.entity, 40, run
		if err := p.send(s); err != nil {
			return err
		}
	}
	return nil
}

// send builds and posts the notification of s.
func (p *poster) send(s cardtest.Spec) error {
	s.GrafanaURL, s.ModelID, s.GrafanaAlert = p.url, p.modelID, p.grafanaAlert
	if p.entityOf != "" {
		// Another custom model: its entity nests a model, so the alert's description is the nested signal's name
		s.Commitment, s.Severity, s.Description = strings.ToUpper(p.entityOf[:1])+p.entityOf[1:], "Sev1", "nestedhealthmodel-"+p.entityOf
	}
	payload := cardtest.Build(s)
	body, _ := json.Marshal(payload)
	start := time.Now()
	for retries := 0; ; retries++ {
		req, _ := http.NewRequest(http.MethodPost, p.url+notifyPath, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", p.auth)
		resp, err := p.client.Do(req)
		if err != nil {
			return fmt.Errorf("%s %s: %w", s.Kind, s.Entity, err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			took := time.Since(start).Seconds()
			if p.json {
				return json.NewEncoder(p.out).Encode(result{Kind: s.Kind, Entity: s.Entity, Status: resp.StatusCode,
					Seconds: took, Retries: retries, Group: card.GroupKey(payload), Payload: payload})
			}
			fmt.Fprintf(p.out, "%s %s: posted (HTTP %d) after %.1f s, %d retries\n", s.Kind, s.Entity, resp.StatusCode, took, retries)
			return nil
		}
		if resp.StatusCode != http.StatusServiceUnavailable || time.Since(start) > retryFor {
			return fmt.Errorf("%s %s: HTTP %d: %.300s", s.Kind, s.Entity, resp.StatusCode, b)
		}
		p.sleep(retryEvery)
	}
}
