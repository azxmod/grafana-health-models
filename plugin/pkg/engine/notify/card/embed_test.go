package card

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func embedCardJSON(t *testing.T, n Notice) string {
	t.Helper()
	b, err := json.Marshal(AdaptiveMessage(n))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func firingPayload() Payload {
	return Payload{ExternalURL: "http://grafana/", Alerts: []Alert{alert("firing", "Unhealthy")}}
}

// An embedding team's card carries the data URI of the dark image as its url and only the light one as themedUrls
// (the dark one isn't repeated); a linking team's card the storage links.
func TestEmbeddedImagesAreDataURIs(t *testing.T) {
	img := GraphImage{Dark: "https://images/dark.png", Light: "https://images/light.png", DarkPNG: "dark-bytes", LightPNG: "light-bytes"}
	dark := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("dark-bytes"))
	light := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("light-bytes"))

	s := embedCardJSON(t, Notice{Payload: firingPayload(), Image: img, EmbedImages: true})
	if !strings.Contains(s, `"url":"`+dark+`"`) || strings.Count(s, dark) != 1 || !strings.Contains(s, `"themedUrls":[{"theme":"Light","url":"`+light+`"}]`) || strings.Contains(s, "https://images/") {
		t.Errorf("embedded:\n%s", s)
	}
	s = embedCardJSON(t, Notice{Payload: firingPayload(), Image: img})
	if !strings.Contains(s, `"url":"https://images/dark.png"`) || !strings.Contains(s, `"themedUrls":[{"theme":"Light","url":"https://images/light.png"}]`) || strings.Contains(s, "data:image") {
		t.Errorf("linked:\n%s", s)
	}
	// A card kept from before the setting changed has no copy: its links stay
	s = embedCardJSON(t, Notice{Payload: firingPayload(), Image: GraphImage{Dark: "https://images/dark.png"}, EmbedImages: true})
	if !strings.Contains(s, "https://images/dark.png") {
		t.Errorf("no copy:\n%s", s)
	}
}

// Together the data URIs stay under 1 MB: the light image is left out first, then the image, and the card says why.
func TestEmbeddedImagesStayUnderTheLimit(t *testing.T) {
	half := strings.Repeat("x", 400000) // base64 makes it 533 KB: two are over the limit, one is under
	n := Notice{Payload: firingPayload(), EmbedImages: true, Image: GraphImage{DarkPNG: half, LightPNG: half}}
	s := embedCardJSON(t, n)
	if strings.Count(s, "data:image") != 1 || strings.Contains(s, "themedUrls") || EmbeddedTooLarge(n) || MissingImage(n) != "" {
		t.Errorf("two copies over the limit keep the dark one:\n%.300s", s)
	}
	n.Image = GraphImage{DarkPNG: strings.Repeat("x", MaxEmbeddedURI)}
	s = embedCardJSON(t, n)
	if !EmbeddedTooLarge(n) || strings.Contains(s, "data:image") || !strings.Contains(s, "over Teams' 1 MB limit for embedded images") {
		t.Errorf("one copy over the limit:\n%.300s", s)
	}
	if MissingImage(n) == "" {
		t.Error("the delivery isn't told")
	}
	n.EmbedImages = false
	if EmbeddedTooLarge(n) {
		t.Error("a linking card is not limited")
	}
}

// A Workflow link's card never embeds (its messages are 28 KB at most): it shows the link, or says it has none and why.
func TestWorkflowCardShowsTheLinkOrSaysWhy(t *testing.T) {
	n := Notice{Payload: firingPayload(), LinkOnlyImages: true, Image: GraphImage{Dark: "https://images/dark.png", DarkPNG: "png"}}
	if s := embedCardJSON(t, n); !strings.Contains(s, "https://images/dark.png") || strings.Contains(s, "data:image") {
		t.Errorf("with a link:\n%s", s)
	}
	n.Image = GraphImage{LinkProblem: NoStorage}
	s := embedCardJSON(t, n)
	if !strings.Contains(s, "a Workflow link can't carry the image; set up the image storage") || !strings.Contains(MissingImage(n), "set up the image storage") {
		t.Errorf("without storage:\n%s", s)
	}
	n.Image = GraphImage{LinkProblem: "the upload to storage failed"}
	if got := MissingImage(n); !strings.Contains(got, "can't carry the image, and the upload to storage failed") {
		t.Errorf("upload failed: %q", got)
	}
	// A bot card with the Linked setting and no storage says so; an embedding one shows its image and says nothing
	n = Notice{Payload: firingPayload(), Image: GraphImage{LinkProblem: NoStorage}}
	if got := MissingImage(n); got != NoStorage {
		t.Errorf("linked without storage: %q", got)
	}
	n.EmbedImages, n.Image.DarkPNG = true, "png"
	if got := MissingImage(n); got != "" {
		t.Errorf("embedded: %q", got)
	}
}
