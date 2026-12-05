package notify

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
)

// The bot's cards embed the image unless the Teams images setting is Linked; a Workflow link's never do (Teams
// Workflows take 28 KB at most), nor do emails and enriched alerts. A destination that links needs the images storage:
// the bot with Linked, the email with Linked, any Workflow link, each only when set up.
func TestEmbedsForTheTeamsImagesSetting(t *testing.T) {
	ops := Operations{Notifications: true, Teams: []Team{{ID: "1", Targets: map[string]string{card.KindTeams: "c"}}}}
	n := &Notifier{ops: func() Operations { return ops }, channels: map[string]card.Poster{card.KindTeams: nil, card.KindEmail: nil, card.KindWorkflow: nil}}
	for kind, want := range map[string]bool{card.KindTeams: true, card.KindWorkflow: false, card.KindEmail: false, card.KindEnriched: false} {
		if got := n.embedsFor(kind); got != want {
			t.Errorf("%s embedded: %v, want %v", kind, got, want)
		}
	}
	if !n.embedsImages() || n.linkedSettings() != 0 || n.needsLinks() {
		t.Error("Embedded: the PNG is kept, nothing needs storage")
	}
	n.teamsLinked, n.emailLinked = true, true
	if n.embedsFor(card.KindTeams) || n.embedsImages() {
		t.Error("Linked: no embedded copy")
	}
	if got := n.linkedSettings(); got != 1 {
		t.Errorf("%d destinations need storage, want 1 (the email has no address)", got)
	}
	ops.Teams = []Team{{ID: "1", Targets: map[string]string{card.KindTeams: "c", card.KindEmail: "a@x.com"}}, {ID: "2", Targets: map[string]string{card.KindWorkflow: "w"}}}
	if got := n.linkedSettings(); got != 3 || !n.needsLinks() {
		t.Errorf("%d destinations need storage, want 3 (bot, email, Workflow)", got)
	}
}

type failingUploads struct{ fakeUploads }

func (failingUploads) Upload(context.Context, string, []byte, time.Time) (string, error) {
	return "", errors.New("storage down")
}

// A card that embeds keeps the drawn PNGs and no Problem, also when nothing is uploaded or the upload fails; the
// link-showing cards are told why they have none. Nothing is uploaded while no destination shows a link.
func TestEmbeddedImagesNeedNoUpload(t *testing.T) {
	limits(t, 5*time.Second, time.Minute, 10*time.Second)
	n, ch := renderingNotifier(t, png)
	n.pics.Embeds = func() bool { return true }
	n.pics.Images = failingUploads{}
	if code, _ := untilPosted(t, n, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	posts, _ := ch.seen()
	img := posts[0].Image
	if img.DarkPNG != "png" || img.LightPNG != "png" || img.Problem != "" || img.LinkProblem != "the upload to storage failed" {
		t.Errorf("upload failed: %+v", img)
	}

	uploaded := 0
	n, ch = renderingNotifier(t, png)
	n.pics.Embeds = func() bool { return true }
	n.pics.Uploads = func() bool { return false }
	n.pics.Images = countingUploads{&uploaded}
	if code, _ := untilPosted(t, n, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	posts, _ = ch.seen()
	if img := posts[0].Image; uploaded != 0 || img.DarkPNG != "png" || img.Dark != "" || img.Problem != "" || img.LinkProblem != "" {
		t.Errorf("no destination links: %d uploads, %+v", uploaded, img)
	}
}

type countingUploads struct{ n *int }

func (c countingUploads) Upload(context.Context, string, []byte, time.Time) (string, error) {
	*c.n++
	return "https://img/x", nil
}
func (countingUploads) Link(string, time.Time) (string, error) { return "", nil }

// Only a card that embeds keeps the PNGs in its record.
func TestStoreKeepsThePNGsOnlyForCardsThatEmbed(t *testing.T) {
	blobs := &alertevents.Memory{}
	img := card.GraphImage{DarkPNG: "dark", LightPNG: "light", MomentPNG: "dark"}
	if p := images.Store(img, false, blobs); p.DarkPic != "" || p.LightPic != "" {
		t.Errorf("kept %+v", p)
	}
}

// The drawn PNGs are kept in the card's record and come back with it.
func TestStoredImagesKeepTheEmbeddedCopies(t *testing.T) {
	blobs := &alertevents.Memory{}
	r := images.Renderer{Blobs: blobs}
	got := r.Restore(images.Store(card.GraphImage{DarkPNG: "dark", LightPNG: "light", Key: "k"}, true, blobs))
	if got.DarkPNG != "dark" || got.LightPNG != "light" || got.Key != "k" || got.Problem != "" {
		t.Errorf("restored %+v", got)
	}
}
