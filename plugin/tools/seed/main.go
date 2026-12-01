// Command seed fills a Grafana with realistic activity on the custom models, so the pages that show history have
// something to show: maintenance windows (past, running, upcoming and repeating) and incidents played on the custom
// demo (stack/models/demo/), which raise real alerts, so Alerts History, the timelines, the cards and the daily strips fill.
//
//	go run ./tools/seed [-only maintenance|incidents] [-duration 60m] [-dry-run] [-json]
//	    [-fast [-days 7] [-tag fast] [-clear]]
//	    [-grafana http://localhost:3001] [-demo http://localhost:9188]
//
// Maintenance goes through the Maintenance resource the page uses, each window with a reason; a window is matched by its
// name, so a second run adds nothing. A running one, two upcoming ones and a weekly one are made at once; two short ones
// (3 minutes) are made by the incidents, before the alert they hold back, so they begin and end during the run and the Past
// tab gets real times. The run waits for the last one to end.
//
// Incidents change the custom demo's services (the control API scripts/test/custom-demo.sh calls), one scenario at a
// time, each waiting for its card before the next step, and mute (until it recovers) or resolve the alert through the Handle and Mute
// resources, as a person on the Alerts page does. The pauses are scaled to fill -duration; a step that waits for a
// signal never takes less than its own minimum, so a short -duration runs longer. The demo is reset at the end and on Ctrl-C.
//
// -fast writes past data instead, in seconds (fastplan.go plans it, fast.go sends it): incidents of every kind the above
// shows, dated over the last -days, with their timelines and numbers, the health and signal history they made and past
// maintenance windows. It goes through the app's seed/fast resource (pkg/features/devseed), which stores it with the plugin's
// own packages, so it works on any database the app uses. Nothing is posted to a chat. Only a Grafana whose app has
// dev_seed = true in its ini serves it (stack/grafana/grafana.ini, so the local stack and the worktrees; never the examples).
// An incident or a history span where real rows already are is left out and said so. A run again with the same -tag replaces its data; -clear takes back every
// fast run, or the one -tag names.
//
// The cards post where the Grafana's alerts post: on a worktree's Grafana the fake chat channel, on the main one (:3000)
// the real Teams channels of the teams that own or follow the model. Azure is never touched: the custom models only.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

type options struct {
	grafana, demo string
	only          string
	duration      time.Duration
	dryRun, json  bool
	fast          fastOptions
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var o options
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, "usage: seed [flags]\n\nFills a Grafana with maintenance windows and incidents on the custom models (never Azure).\n"+
			"The incidents raise real alerts: their cards post to the Grafana's channels. On a worktree's Grafana that is the fake\n"+
			"chat channel; on the main one (:3000) the real Teams channels of the teams that own or follow online-shop.\n\n")
		fs.PrintDefaults()
	}
	fs.StringVar(&o.grafana, "grafana", "", "the Grafana's URL (default: GRAFANA_URL, else http://localhost:$GRAFANA_PORT from the environment or .env, else :3000)")
	fs.StringVar(&o.demo, "demo", "", "the custom demo's URL (default: http://localhost:$CUSTOM_DEMO_PORT, else :9188)")
	fs.StringVar(&o.only, "only", "", "maintenance or incidents (default: both)")
	fs.DurationVar(&o.duration, "duration", time.Hour, "how long the incidents are spread over")
	fs.BoolVar(&o.fast.on, "fast", false, "write past data straight into the plugin's database instead of playing incidents (seconds, no Teams post): -days, -tag, -clear")
	fs.IntVar(&o.fast.days, "days", 7, "with -fast: how many days back the data is dated")
	fs.StringVar(&o.fast.tag, "tag", "fast", "with -fast: the run's tag; a run again with the same tag replaces its data (with -clear and no -tag: every run)")
	fs.BoolVar(&o.fast.clear, "clear", false, "with -fast: take back what fast runs wrote (-tag names one run, default every run)")
	fs.BoolVar(&o.dryRun, "dry-run", false, "print the plan, change nothing")
	fs.BoolVar(&o.json, "json", false, "print one JSON object per action instead of text")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errors.New("see -h")
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if o.only != "" && o.only != "maintenance" && o.only != "incidents" {
		return fmt.Errorf("-only is maintenance or incidents, not %q", o.only)
	}
	if o.duration <= 0 {
		return errors.New("-duration must be positive")
	}
	if o.fast.on {
		if o.fast.days < 1 || o.fast.days > 60 {
			return errors.New("-days is 1 to 60")
		}
		if o.fast.clear && !tagSet(fs) {
			o.fast.tag = ""
		}
	} else if o.fast.clear {
		return errors.New("-clear goes with -fast")
	}
	o.grafana, o.demo = grafanaURL(o.grafana), demoURL(o.demo)
	out := &printer{w: stdout, json: o.json}
	c := &client{grafana: o.grafana, auth: basicAuth("admin", "admin"), demo: o.demo, http: &http.Client{Timeout: 60 * time.Second}}

	if o.fast.on {
		return runFast(ctx, c, out, o.fast, o.dryRun, time.Now())
	}
	if o.only != "incidents" {
		if err := seedMaintenance(ctx, c, out, o.dryRun, time.Now()); err != nil {
			return err
		}
	}
	if o.only != "maintenance" {
		plan := buildPlan(scenarios, o.duration)
		if o.dryRun {
			printPlan(out, plan)
			return nil
		}
		return playIncidents(ctx, c, out, plan)
	}
	return nil
}

// tagSet says whether -tag was given.
func tagSet(fs *flag.FlagSet) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "tag" })
	return set
}

// printer writes what the tool does: a line of text, or with -json one object per action.
type printer struct {
	w    io.Writer
	json bool
}

func (p *printer) say(kind, text string, fields ...any) {
	if p.json {
		m := map[string]any{"action": kind, "text": text}
		for i := 0; i+1 < len(fields); i += 2 {
			m[fields[i].(string)] = fields[i+1]
		}
		writeJSON(p.w, m)
		return
	}
	fmt.Fprintf(p.w, "%s  %-11s %s\n", time.Now().Format("15:04:05"), kind, strings.TrimSpace(text))
}
