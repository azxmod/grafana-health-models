package notify

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// failingPoster is a channel that can't post, with the reason in words.
type failingPoster struct{ err error }

func (failingPoster) Name() string { return "failing" }
func (f failingPoster) Post(context.Context, string, card.Notice) (card.Ref, error) {
	return card.Ref{}, f.err
}

func TestDeliveryResultSurvivesARestart(t *testing.T) {
	n, file := testNotifier(t, &fakeBot{})
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:app-a@thread.tacv2"}})
	n.channels[card.KindTeams] = failingPoster{&card.Failure{Reason: "The bot can't sign in (see Configuration > Connections)", Err: errors.New("AADSTS")}}
	_ = n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil)

	again := newRecords(file)
	d := again.Deliveries("7")[card.KindTeams]
	if d.OK || d.Error != "The bot can't sign in (see Configuration > Connections)" || d.At.IsZero() {
		t.Errorf("after the restart: %+v", d)
	}
}

func TestDeliveryChangesAreWrittenAndForgettingSticks(t *testing.T) {
	n, file := testNotifier(t, &fakeBot{})
	r := n.Records()
	t100 := time.Now().Add(-time.Hour).UTC().Truncate(time.Millisecond)
	if err := r.SetDelivery("7", card.KindTeams, records.Delivery{At: t100, OK: true}); err != nil {
		t.Fatal(err)
	}
	// The same result again keeps the time it started
	_ = r.SetDelivery("7", card.KindTeams, records.Delivery{At: t100.Add(time.Minute), OK: true})
	if d := r.Deliveries("7")[card.KindTeams]; !d.At.Equal(t100) {
		t.Errorf("same result moved At: %+v", d)
	}
	_ = r.SetDelivery("7", card.KindWorkflow, records.Delivery{At: t100.Add(2 * time.Minute), OK: false, Error: "no"})
	_ = r.SetDelivery("8", card.KindTeams, records.Delivery{At: t100.Add(2 * time.Minute), OK: true})
	// A contact point's destination records nothing
	n.noteDelivery(dest{team: "7", kind: card.KindEnriched}, errors.New("x"))
	if _, ok := r.Deliveries("7")[card.KindEnriched]; ok {
		t.Error("a contact point has a result")
	}
	// A target that changed forgets its result, and that is what a restart reads
	if err := r.DropDelivery("7", card.KindWorkflow); err != nil {
		t.Fatal(err)
	}
	if err := r.ForgetTeams("8"); err != nil {
		t.Fatal(err)
	}
	again := newRecords(file)
	if got := again.AllDeliveries(); len(got) != 1 || got["7"][card.KindTeams].At.Equal(t100) == false || len(got["7"]) != 1 {
		t.Errorf("after the restart: %+v", got)
	}
}

func TestLastDeliveryPerTeamAndDestination(t *testing.T) {
	n, _ := testNotifier(t, &fakeBot{})
	bad := &card.Failure{Reason: "The channel wasn't found: check the channel ID", Err: errors.New("404")}
	n.channels[card.KindWorkflow] = failingPoster{bad}
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{
		card.KindTeams: "19:app-a@thread.tacv2", card.KindWorkflow: "https://example.invalid/hook"}})
	_ = n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil)

	got := n.Records().Deliveries("7")
	if d := got[card.KindTeams]; !d.OK || d.At.IsZero() || d.Error != "" {
		t.Errorf("bot: %+v", d)
	}
	if d := got[card.KindWorkflow]; d.OK || d.Error != bad.Reason {
		t.Errorf("workflow: %+v, want the reason in words", d)
	}
	if len(n.Records().Deliveries("8")) != 0 {
		t.Error("another team has a result")
	}
	// A later success replaces the failure; forgetting the team drops its results
	n.channels[card.KindWorkflow] = &fakeChannel{}
	_ = n.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}, card.GraphImage{}, nil)
	if d := n.Records().Deliveries("7")[card.KindWorkflow]; !d.OK {
		t.Errorf("after a good post: %+v", d)
	}
	if err := n.Records().ForgetTeams("7"); err != nil || len(n.Records().Deliveries("7")) != 0 {
		t.Errorf("forget: %v, %v", err, n.Records().Deliveries("7"))
	}
}
