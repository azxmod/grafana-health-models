package notify

import (
	"slices"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The "can't read" card has no model: its events are the datasource's (card.ReadErrorModel, the card's group as the
// entity), so its drawer has a timeline: fired with the cause, posted, reads again; and a read error that fires again on
// its resolved card starts the next incident the same way (fired, then the team's card updated in place, which the row
// says), with no state change in between.
func TestReadErrorEventsTellTheCardsLife(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	sendAll(t, n, readError("firing"), readError("resolved"), readError("firing"))
	want := []alertevents.Kind{alertevents.Fired, alertevents.Posted, alertevents.Recovered, alertevents.Fired, alertevents.Posted}
	if got := kinds(mem); !slices.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	evs := mem.Events()
	for _, e := range evs {
		if e.Model != card.ReadErrorModel || e.Entity != "DatasourceError" || e.Commitment != "Can't read Azure" {
			t.Errorf("%s event is of %q/%q/%q", e.Kind, e.Model, e.Entity, e.Commitment)
		}
	}
	if got := evs[0].Detail["readError"]; got != "Grafana can't sign in to Azure" {
		t.Errorf("fired cause = %v", got)
	}
	if evs[2].Detail["readsAgain"] != true {
		t.Errorf("recovered %+v", evs[2].Detail)
	}
	if evs[3].Detail["readError"] != "Grafana can't sign in to Azure" || evs[4].Detail["channel"] != "teams" || evs[4].Detail["updated"] != true || evs[1].Detail["updated"] != nil {
		t.Errorf("second incident: %+v %+v", evs[3].Detail, evs[4].Detail)
	}
}

// A read error goes to the teams that own a model: their post says "owner"; when no owner can receive it, every team
// with a chat gets it and the post names no route.
func TestReadErrorPostedRoute(t *testing.T) {
	for name, owners := range map[string][]string{"owner": {""}, "": nil} {
		f := &fakeBot{}
		n, mem := eventsNotifier(t, f)
		ops := shopOps()
		ops.Owners = func() []string { return owners }
		n.ops = func() Operations { return ops }
		sendAll(t, n, readError("firing"))
		posted := of(mem, alertevents.Posted)
		if len(posted) != 1 || posted[0].Detail["route"] != name {
			t.Errorf("owners %v: posted %+v, want route %q", owners, posted, name)
		}
	}
}
