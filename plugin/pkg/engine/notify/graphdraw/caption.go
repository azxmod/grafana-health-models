package graphdraw

import (
	"image"
	"strings"
)

// The caption in the image's top left corner, mirroring the badge: what the image shows, "<model> · <tenant>", small
// and muted.
const (
	captionText = 17.0 // the words' size, as the badge's
	captionGap  = 24.0 // kept free between the caption's end and the badge's words
)

// caption draws s at the top left of img, in the badge's tone, cut with an ellipsis before it reaches the badge.
func caption(img *image.RGBA, pal Palette, s string) {
	if strings.TrimSpace(s) == "" {
		return
	}
	p := &painter{img: img, k: 1}
	room := float64(img.Bounds().Dx()) - badgeMargin - badgeLogo - badgeGap - width(badgeWords, badgeText, medium) - captionGap - badgeMargin
	s = fitWidth(s, room, captionText, medium)
	p.text(s, badgeMargin, badgeMargin+badgeLogo/2+captionText*0.36, captionText, medium, over(pal.Text, pal.Background, badgeOpacity), alignLeft)
}

// fitWidth is s, shortened with an ellipsis until it is at most room pixels wide.
func fitWidth(s string, room, size float64, w weight) string {
	if width(s, size, w) <= room {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if t := strings.TrimRight(string(r), " ") + "…"; width(t, size, w) <= room {
			return t
		}
	}
	return ""
}

// Caption is the text of an image's caption: the model's name, then the tenant's after a dot when there is one.
func Caption(model, tenant string) string {
	switch {
	case model == "":
		return tenant
	case tenant == "":
		return model
	}
	return model + " · " + tenant
}
