package card

import "encoding/base64"

// MaxEmbeddedURI is the most data a Teams card embeds in its image urls together: Microsoft documents 1 MB for an
// inline image of a bot's message (learn.microsoft.com/microsoftteams/platform/bots/how-to/agents-inline-images), and
// the card is measured by what it carries, the base64 text. Over it the light image is left out, then the image.
const MaxEmbeddedURI = 1 << 20

// NoStorage is GraphImage.LinkProblem when the images were drawn but there is no images storage to link them from.
const NoStorage = "no image storage is set"

// embeddedURIs are the data URIs a Teams card embeds for the notice's image: dark and light, the light one left out
// when both together are over MaxEmbeddedURI; both empty when even one alone is.
func embeddedURIs(img GraphImage) (dark, light string) {
	dark, light = dataURI(img.DarkPNG), dataURI(img.LightPNG)
	if len(dark)+len(light) > MaxEmbeddedURI && dark != "" && light != "" {
		light = ""
	}
	if len(dark)+len(light) > MaxEmbeddedURI {
		return "", ""
	}
	return dark, light
}

// EmbeddedTooLarge is whether the notice would embed its image (Notice.EmbedImages) but even one copy is over
// MaxEmbeddedURI, so the card goes without it (the notifier warns on the team's delivery).
func EmbeddedTooLarge(n Notice) bool {
	if !n.EmbedImages || (n.Image.DarkPNG == "" && n.Image.LightPNG == "") {
		return false
	}
	dark, light := embeddedURIs(n.Image)
	return dark == "" && light == ""
}

// embeddedImage is the image a Teams card shows for a team that embeds: the data URIs, the card's own links when it
// has no copy (a card posted before the setting changed), and no image, with the problem said, when it is too large.
func embeddedImage(n Notice) GraphImage {
	img := n.Image
	if !n.EmbedImages || (img.DarkPNG == "" && img.LightPNG == "") {
		return img
	}
	if EmbeddedTooLarge(n) {
		return GraphImage{Cause: img.Cause, Stable: img.Stable, Key: img.Key, Problem: "the image is over Teams' 1 MB limit for embedded images"}
	}
	img.Dark, img.Light = embeddedURIs(img)
	img.Problem = ""
	return img
}

// MissingImage is why a notice's card shows no image although it was drawn (too large to embed, a Workflow link that
// can't carry it, no images storage, or the drawing's problem); "" when the card shows it or has none to show.
func MissingImage(n Notice) string {
	img := embeddedImage(n)
	if img.Dark != "" || img.Light != "" {
		return ""
	}
	return imageProblem(n, img)
}

// imageProblem is the line under a card that shows no image: the drawing's problem, else why the link is missing
// for a card that shows links (a Linked bot card, a Workflow link's, which can't carry the image: Teams Workflows take
// messages of 28 KB at most).
func imageProblem(n Notice, img GraphImage) string {
	if img.Problem != "" || img.Dark != "" || img.Light != "" || img.LinkProblem == "" {
		return img.Problem
	}
	switch {
	case n.LinkOnlyImages && img.LinkProblem == NoStorage:
		return "a Workflow link can't carry the image; set up the image storage"
	case n.LinkOnlyImages:
		return "a Workflow link can't carry the image, and " + img.LinkProblem
	case !n.EmbedImages:
		return img.LinkProblem
	}
	return ""
}

func dataURI(png string) string {
	if png == "" {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(png))
}
