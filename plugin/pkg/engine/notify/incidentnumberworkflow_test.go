package notify

import (
	"regexp"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// A team that has the alert through a Workflow link only (every post is new; the channel can't update a card) is told of
// Degraded and then of Unhealthy, raised again with its own fired time: one incident, one number, and a later incident
// of the entity has the next one.
func TestWorkflowOnlyEscalationIsOneNumber(t *testing.T) {
	post := &notifytest.PostOnly{}
	n, _ := eventsNotifier(t, &fakeBot{})
	n.channels = map[string]card.Poster{card.KindWorkflow: post}
	base := followOps(ownership.FilterAll)
	n.ops = func() Operations {
		o := base()
		o.Teams = nil
		o.Route = func(string, string) []string { return nil }
		o.Copies = func(string, string) []ownership.Copy {
			return []ownership.Copy{{Team: "1", Targets: map[string]string{card.KindWorkflow: "https://example.invalid/w"}, Filter: ownership.FilterAll}}
		}
		return o
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	unhealthy := inState("checkout", "firing", "Unhealthy")
	unhealthy.Alerts[0].Labels["fired"] = "2026-10-22T09:15:00Z"
	sendAll(t, n, unhealthy)
	if len(post.Posts) != 2 {
		t.Fatalf("posts %d, want 2", len(post.Posts))
	}
	number := regexp.MustCompile(`"text":"#(\d+)"`)
	a, b := number.FindStringSubmatch(post.Posts[0]), number.FindStringSubmatch(post.Posts[1])
	if a == nil || b == nil || a[1] != b[1] {
		t.Errorf("the escalation's numbers: %v, %v", a, b)
	}
}
