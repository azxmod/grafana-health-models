package notify

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// TestModel is the model a team's test card shows: its ID and name as the sources list them. Zero: the team has none.
type TestModel struct{ ID, Name string }

// noTestModel is the line a test card without a model shows where its image would be.
const noTestModel = "the graph image needs a model the team owns, acts on or follows"

// TestCard posts a test card to each destination the team has (its bot channel and Workflow link; with kinds the
// email or Slack) and records the results like any card's, which it returns: the team drawer's check after a fix. The
// card is what the team really gets: an open alert on one commitment of the model (the first, else the model's root),
// drawn like a real one, with its graph image, marked "TEST ·" and with the label card.LabelTestCard, which takes off
// the buttons that would act on an alert. It is a message and nothing else: no card record, no incident number, no
// timeline event, nothing the watcher, the open cards or a recovery could pick up. Also with Notifications off:
// someone asked for it.
func (n *Notifier) TestCard(ctx context.Context, teamID string, m TestModel, kinds ...string) map[string]records.Delivery {
	if len(kinds) == 0 {
		kinds = []string{card.KindTeams, card.KindWorkflow}
	}
	var targets map[string]string
	for _, t := range n.operations().Teams {
		if t.ID == teamID {
			targets = t.Targets
		}
	}
	p, img := n.testNotification(ctx, m)
	for _, kind := range kinds {
		ch, ok := n.channels[kind]
		if !ok || targets[kind] == "" {
			continue
		}
		msg := card.Notice{Team: teamID, Payload: p, Image: img, EmbedImages: n.embedsFor(kind)}
		n.linkOnly(&msg, kind)
		_, err := ch.Post(ctx, targets[kind], msg)
		if errors.Is(err, card.ErrNothingToSend) {
			continue
		}
		if err != nil {
			slog.Warn("Posting the test card failed", "channel", kind, "team", teamID, "error", err)
		}
		d := dest{team: teamID, kind: kind, target: targets[kind]}
		n.noteDelivery(d, err)
		if err == nil {
			n.noteImage(d, msg)
		}
	}
	return n.messages.Deliveries(teamID)
}

// testNotification is the open alert of a test card and its image, for the model (zero: none, and the line that says
// why there is no image). The entity is the model's first commitment, else its root.
func (n *Notifier) testNotification(ctx context.Context, m TestModel) (card.Payload, card.GraphImage) {
	now := time.Now().UTC().Truncate(time.Second)
	labels := map[string]string{"alertname": "Health model alert", "test": "true", card.LabelTestCard: "true", "state": "Unhealthy",
		"commitment": "Test card", "source": "grafana", "fired": now.Format(time.RFC3339),
		"description": "This is a test: no alert was raised."}
	var img card.GraphImage
	if m.ID == "" || n.pics.Graphs == nil {
		img.Problem = noTestModel
	} else {
		labels["model_id"], labels["model"] = m.ID, m.Name
		nodes, edges, err := graph.ReadModel(ctx, n.pics.Graphs, m.ID)
		if e, ok := graph.TestEntity(nodes, edges); err == nil && ok {
			labels["entity"], labels["commitment"] = e.ID, e.Title
		} else {
			slog.Warn("Reading the model for the test card failed", "model", m.ID, "error", err)
			img.Problem = "the model's graph can't be read"
		}
	}
	p := card.Payload{Status: "firing", Alerts: []card.Alert{{Status: "firing", StartsAt: now, Labels: labels, Annotations: map[string]string{}}}}
	sanitize(ctx, &p)
	if img.Problem == "" {
		img, _ = n.pics.Of(ctx, p, true, images.Stable{}, func(string) (card.GraphImage, bool) { return card.GraphImage{}, false })
	}
	return p, img
}
