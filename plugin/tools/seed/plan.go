package main

import (
	"fmt"
	"time"
)

// Step kinds.
const (
	kSet        = "set"         // a demo service to a state
	kWaitCard   = "wait-card"   // until the entity's card is open
	kWaitClosed = "wait-closed" // until the entity's card is closed
	kMute       = "mute"        // the alert, through the Mute resource
	kResolve    = "resolve"     // the alert, through the Handle resource
	kPause      = "pause"
	kWindow     = "window" // a short maintenance window, made now
	kReset      = "reset"
)

// step is one thing an incident does. A pause has Weight (its share of -duration) until buildPlan sets Pause.
type step struct {
	Kind    string
	Name    string // the scenario
	Service string
	State   string
	// Entity is the commitment whose card the step waits for or handles: its ID and the title its alert shows
	Entity, Title string
	For, Reason   string
	Window        windowSpec
	Weight        float64
	Pause         time.Duration
	// Min is the shortest a pause lasts: a signal needs a scrape and an evaluation to change
	Min time.Duration
}

type scenario struct {
	Name  string
	Steps []step
}

const (
	checkout = "checkout"
	search   = "search"
)

var titles = map[string]string{checkout: "Checkout", search: "Product search"}

func set(service, state string) step { return step{Kind: kSet, Service: service, State: state} }
func window(w windowSpec) step       { return step{Kind: kWindow, Window: w} }
func pause(w float64) step           { return step{Kind: kPause, Weight: w, Min: 20 * time.Second} }
func waitCard(e string) step         { return step{Kind: kWaitCard, Entity: e, Title: titles[e]} }
func waitClosed(e string) step       { return step{Kind: kWaitClosed, Entity: e, Title: titles[e]} }

// flap is n cycles of a service degraded and healthy again, long enough apart for each change to be seen.
func flap(service string, n int) []step {
	var s []step
	for range n {
		s = append(s, set(service, "degraded"), step{Kind: kPause, Weight: 1, Min: 45 * time.Second},
			set(service, "healthy"), step{Kind: kPause, Weight: 1, Min: 45 * time.Second})
	}
	return s
}

// The incidents: alerts come from the commitments, so each scenario makes one fail through the service under it. The two
// with a window start it first: the alert of an entity under maintenance is held back, and its card comes when the window ends.
var scenarios = []scenario{
	{"Checkout degrades, fails and recovers", []step{
		set("checkout", "degraded"), waitCard(checkout), pause(3),
		set("checkout", "unhealthy"), pause(3),
		set("checkout", "healthy"), waitClosed(checkout)}},
	{"Product search degrades and recovers", []step{
		window(searchWindow), set("search", "degraded"), waitCard(search), pause(4),
		set("search", "healthy"), waitClosed(search)}},
	{"Payment gateway down, muted until it recovers", []step{
		set("payment-gateway", "unhealthy"), waitCard(checkout),
		{Kind: kMute, Entity: checkout, Title: titles[checkout], For: "recovered", Reason: "Known provider outage, waiting for their fix"}, pause(4),
		set("payment-gateway", "healthy"), waitClosed(checkout)}},
	{"Orders API down, resolved manually", []step{
		window(ordersWindow), set("orders-api", "unhealthy"), waitCard(checkout), pause(2),
		{Kind: kResolve, Entity: checkout, Title: titles[checkout], Reason: "Resolved manually: the rollback is done, the card is no longer needed"},
		set("orders-api", "healthy"), pause(1)}},
	{"Order queue flaps", flap("queue", 3)},
}

// buildPlan is the scenarios' steps in order with a pause between scenarios; the pauses share total by their weights
// (none is shorter than its Min), and the plan ends with a reset of the demo.
func buildPlan(list []scenario, total time.Duration) []step {
	const between = 2.0
	var steps []step
	var weight float64
	for i, sc := range list {
		if i > 0 {
			steps = append(steps, step{Kind: kPause, Name: "between scenarios", Weight: between, Min: 20 * time.Second})
		}
		for _, s := range sc.Steps {
			s.Name = sc.Name
			steps = append(steps, s)
		}
	}
	for _, s := range steps {
		weight += s.Weight
	}
	for i, s := range steps {
		if s.Kind == kPause {
			steps[i].Pause = max(time.Duration(float64(total)*s.Weight/weight), s.Min)
		}
	}
	return append(steps, step{Kind: kReset, Name: "the end"})
}

// describe is a step in words.
func (s step) describe() string {
	switch s.Kind {
	case kSet:
		return fmt.Sprintf("%s to %s", s.Service, s.State)
	case kWaitCard:
		return fmt.Sprintf("until %s has an open card", s.Title)
	case kWaitClosed:
		return fmt.Sprintf("until %s's card is closed", s.Title)
	case kMute:
		return fmt.Sprintf("%s's alert until it recovers: %s", s.Title, s.Reason)
	case kResolve:
		return fmt.Sprintf("%s's alert: %s", s.Title, s.Reason)
	case kWindow:
		return fmt.Sprintf("%s on %s for %s: %s", s.Window.Name, s.Window.Targets[0].Entities[0], s.Window.Duration, s.Window.Reason)
	case kPause:
		return s.Pause.Round(time.Second).String()
	}
	return "every service healthy"
}

// printPlan prints the plan with the times each step would start at when nothing waits longer than planned.
func printPlan(out *printer, plan []step) {
	var at time.Duration
	last := ""
	for _, s := range plan {
		if s.Name != last && s.Kind != kPause && s.Kind != kReset {
			last = s.Name
			out.say("scenario", s.Name, "scenario", s.Name)
		}
		out.say(s.Kind, fmt.Sprintf("+%-8s %s", at.Round(time.Second), s.describe()), "at", at.Seconds(), "step", s.describe())
		at += s.Pause
	}
}
