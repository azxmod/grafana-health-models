package notify

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/rendering"
)

// Each image drawn and uploaded is recorded for the Rendering tab and the Diagnostics line, a failed upload as an
// error.
func TestImagesAreRecordedForTheRenderingStats(t *testing.T) {
	n, _ := renderingNotifier(t, func(w http.ResponseWriter, r *http.Request) { png(w, r) })
	before := len(rendering.Stats().Recent)
	n.pics.Image(context.Background(), "shop", "/m", "checkout", "", images.Stable{})
	recent := rendering.Stats().Recent
	if len(recent) != min(before+2, rendering.RingSize) || recent[0].Outcome != rendering.OutcomeOK || recent[0].Bytes == 0 {
		t.Fatalf("%d records after two themes (%d before); newest %+v", len(recent), before, recent[0])
	}
	n.pics.Images = failedUploads{}
	n.pics.Image(context.Background(), "shop", "/m", "checkout", "", images.Stable{})
	if r := rendering.Stats().Recent[0]; r.Outcome != rendering.OutcomeError || !strings.Contains(r.Error, "uploading") {
		t.Errorf("a failed upload is recorded as %+v", r)
	}
}

// With one image theme the graph is rendered once, in that theme, and the enriched alert's stable image is that
// render; with both it is the light one.
func TestImageThemeRendersOnceAndCopiesThatImage(t *testing.T) {
	for _, tc := range []struct {
		theme               string
		renders             int32
		dark, light, stable bool
	}{
		{"dark", 1, true, false, true},
		{"light", 1, false, true, true},
		{"both", 2, true, true, true},
	} {
		var renders atomic.Int32
		n, _ := renderingNotifier(t, func(w http.ResponseWriter, r *http.Request) { renders.Add(1); png(w, r) })
		n.pics.Theme = tc.theme
		n.ops = enrichedOps
		p := card.Payload{ExternalURL: "http://grafana/", Alerts: []card.Alert{alert("firing", "Unhealthy")}}
		img := n.pics.Image(context.Background(), "shop", "/m", "checkout", "", n.stableImage(p))
		if got := renders.Load(); got != tc.renders || (img.Dark != "") != tc.dark || (img.Light != "") != tc.light || (img.Stable != "") != tc.stable {
			t.Errorf("%s: %d renders, images %+v", tc.theme, got, img)
		}
	}
}
