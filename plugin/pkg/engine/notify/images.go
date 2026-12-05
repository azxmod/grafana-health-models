package notify

import (
	"context"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// imagesOf renders the card's images (images.Renderer.Of), reusing those of an open card of its group drawn from
// the same graph.
func (n *Notifier) imagesOf(ctx context.Context, p card.Payload, draw bool) (card.GraphImage, *card.Path) {
	stable := n.stableImage(p)
	return n.pics.Of(ctx, p, draw, stable, func(key string) (card.GraphImage, bool) {
		return n.reusableImages(p, key, stable)
	})
}

// reusableImages are the images of an open card of the notification's group drawn from the same graph (key): the
// repeat of a notification, a flapping alert whose model didn't change. A card whose render failed, whose links
// expired, or that lacks the enriched alert's stable image the notification needs isn't reused.
func (n *Notifier) reusableImages(p card.Payload, key string, stable images.Stable) (card.GraphImage, bool) {
	embeds := n.pics.Embeding()
	for _, d := range n.destinations(p, nil) {
		c, ok := n.messages.Get(records.CardKeyOf(d.kind, d.group(p)))
		if !ok || c.Images == nil || c.Images.Key != key || c.Images.Problem != "" {
			continue
		}
		if stable.Name != "" && c.Images.Stable == nil {
			continue
		}
		img := n.pics.Restore(c.Images)
		if (img.Dark == "" && img.Light == "" && img.DarkPNG == "" && img.LightPNG == "") || (stable.Name != "" && img.Stable == "") {
			continue
		}
		if embeds && img.DarkPNG == "" && img.LightPNG == "" {
			continue // drawn before a team embedded: the embedded copy is drawn now
		}
		return img, true
	}
	return card.GraphImage{}, false
}

// embedsFor is whether the cards of a channel kind carry the image (card.Notice.EmbedImages): the Teams bot's as a
// data URI, unless the Teams images setting is Linked; Slack's as an uploaded file, unless the Slack images setting is
// Linked. A Workflow link's can't (Teams Workflows take messages of 28 KB at most): its cards show the storage link.
func (n *Notifier) embedsFor(kind string) bool {
	return (kind == card.KindTeams && !n.teamsLinked) || (kind == card.KindSlack && !n.slackLinked)
}

// embedsImages is whether any team's bot cards embed the image, so the drawn PNG is kept in the card's record,
// and a image is drawn even without the images storage.
func (n *Notifier) embedsImages() bool {
	return slices.ContainsFunc(n.operations().Teams, func(t Team) bool {
		return (t.Targets[card.KindTeams] != "" && n.embedsFor(card.KindTeams)) || (t.Targets[card.KindSlack] != "" && n.embedsFor(card.KindSlack))
	})
}

// linkOnly sets what a Workflow link's card needs of its image (card.Notice.LinkOnlyImages): with no images storage
// nothing is drawn for it, and the card says it can't carry the image and the storage is missing.
func (n *Notifier) linkOnly(msg *card.Notice, kind string) {
	msg.LinkOnlyImages = kind == card.KindWorkflow
	img := msg.Image
	if msg.LinkOnlyImages && !n.pics.NoImages && n.pics.Graphs != nil && n.pics.Images == nil &&
		img.Dark == "" && img.Light == "" && img.Problem == "" && img.LinkProblem == "" {
		msg.Image.LinkProblem = card.NoStorage
	}
}

// hasTarget is whether any team posts through a channel kind.
func (n *Notifier) hasTarget(kind string) bool {
	if _, ok := n.channels[kind]; !ok {
		return false
	}
	return slices.ContainsFunc(n.operations().Teams, func(t Team) bool { return t.Targets[kind] != "" })
}

// needsLinks is whether a destination shows the storage link, so the images are uploaded: the bot's cards with the
// Teams images setting Linked, the emails with Email images Linked, any Workflow link.
func (n *Notifier) needsLinks() bool { return n.linkedSettings() > 0 }

// linkedSettings is how many destinations need the images storage: the Teams bot with Teams images Linked, the email
// with Email images Linked (each only when the channel is set up), and the Workflow links, which always link.
func (n *Notifier) linkedSettings() int {
	count := 0
	for _, needs := range []bool{n.teamsLinked && n.hasTarget(card.KindTeams), n.emailLinked && n.hasTarget(card.KindEmail), n.slackLinked && n.hasTarget(card.KindSlack), n.hasTarget(card.KindWorkflow)} {
		if needs {
			count++
		}
	}
	return count
}

// attachesImages is whether a team has an email address: the channel attaches the image from memory, so a
// storage account isn't needed to draw it.
func (n *Notifier) attachesImages() bool {
	if _, ok := n.channels[card.KindEmail]; !ok {
		return false
	}
	return slices.ContainsFunc(n.operations().Teams, func(t Team) bool { return t.Targets[card.KindEmail] != "" })
}
