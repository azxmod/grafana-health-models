package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

const signedLink = "https://acct.blob.core.windows.net/alert-images/2026-11-01/shop-checkout-101500.000-dark.png?se=2027-11-01T10%3A15%3A00Z&sig=SECRET&sp=r"

func TestImagesAreKeptAsBlobNamesAndSignedAgain(t *testing.T) {
	stored := images.Store(card.GraphImage{Dark: signedLink, Problem: "x"}, false, nil)
	b, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "sig=") || !strings.Contains(string(b), `"blob":"2026-11-01/shop-checkout-101500.000-dark.png"`) {
		t.Fatalf("stored = %s, want the blob name and no signature", b)
	}
	var back records.Images
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2027, 11, 1, 10, 15, 0, 0, time.UTC)
	if back.Dark == nil || back.Dark.Blob != "2026-11-01/shop-checkout-101500.000-dark.png" || !back.Dark.Expires.Equal(want) || back.Problem != "x" {
		t.Errorf("round trip = %+v", back.Dark)
	}
	n := &Notifier{pics: images.Renderer{Images: fakeUploads{}}}
	img := n.pics.Restore(&back)
	if img.Dark != "https://img/c/2026-11-01/shop-checkout-101500.000-dark.png" {
		t.Errorf("restored %+v", img)
	}
}

func TestAnExpiredImageHasNoLink(t *testing.T) {
	n := &Notifier{pics: images.Renderer{Images: fakeUploads{}}}
	img := n.pics.Restore(&records.Images{Dark: &records.BlobRef{Blob: "a.png", Expires: time.Now().Add(-time.Hour)}, Light: &records.BlobRef{Blob: "b.png"}})
	if img.Dark != "" || img.Light == "" || img.Problem != "" {
		t.Errorf("restored %+v, want the expired one without a link", img)
	}
	img = n.pics.Restore(&records.Images{Dark: &records.BlobRef{Blob: "a.png", Expires: time.Now().Add(-time.Hour)}})
	if img.Dark != "" || img.Problem != "image expired" {
		t.Errorf("restored %+v, want the card to say the image expired", img)
	}
}

// The state holds blob names, never a signature.
func TestTheStateFileHasNoSignatureAfterAPost(t *testing.T) {
	f := &fakeBot{}
	n, file := testNotifier(t, f)
	n.pics.Images = fakeUploads{}
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.send(context.Background(), p, card.GraphImage{Dark: signedLink, Light: signedLink, Stable: signedLink}, nil); err != nil {
		t.Fatal(err)
	}
	if s := stateText(t, file); strings.Contains(s, "sig=") || !strings.Contains(s, "shop-checkout-101500.000-dark.png") {
		t.Errorf("state after a post:\n%s", s)
	}
}
