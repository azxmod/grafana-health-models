package card

import (
	"strings"
	"testing"
)

const (
	darkLink  = "https://acct.blob.example/c/a-dark.png?sig=d"
	lightLink = "https://acct.blob.example/c/a-light.png?sig=l"
)

// A team whose emails link the image gets the storage link in the body and nothing attached; Light first, as the
// attached PNG is the light one; the replies the same.
func TestEmailLinkedImageIsTheStorageLinkWithNothingAttached(t *testing.T) {
	n := emailNotice()
	n.LinkedImages = true
	n.Image = GraphImage{Dark: darkLink, Light: lightLink, PNG: "png"}
	e := EmailMessage(n)
	if !strings.Contains(e.HTML, `<img src="`+lightLink+`"`) || strings.Contains(e.HTML, "cid:") || len(e.Image) != 0 {
		t.Errorf("linked: attached %d bytes, html:\n%s", len(e.Image), e.HTML)
	}
	n.Image = GraphImage{Dark: darkLink}
	if e := EmailMessage(n); !strings.Contains(e.HTML, `<img src="`+darkLink+`"`) || len(e.Image) != 0 {
		t.Errorf("only the dark image: attached %d bytes", len(e.Image))
	}
	r := EmailReply(nil, &n)
	if !strings.Contains(r.HTML, `<img src="`+darkLink+`"`) || len(r.Image) != 0 {
		t.Errorf("reply: attached %d bytes", len(r.Image))
	}
	// The dark-mode CSS is the same for both
	if !strings.Contains(EmailMessage(n).HTML, "prefers-color-scheme: dark") || !strings.Contains(EmailMessage(n).HTML, `class="hm-img"`) {
		t.Error("the dark version's markup is gone")
	}
}

// Without a link (the upload failed, or the image was kept without one) the email attaches the PNG, as an embedded one.
func TestEmailLinkedWithoutALinkEmbedsThePNG(t *testing.T) {
	n := emailNotice()
	n.LinkedImages = true
	n.Image = GraphImage{PNG: "png"}
	e := EmailMessage(n)
	if !strings.Contains(e.HTML, `src="cid:`+EmailImageCID+`"`) || string(e.Image) != "png" {
		t.Errorf("fallback: attached %q", e.Image)
	}
	if r := EmailReply(nil, &n); !strings.Contains(r.HTML, "cid:"+EmailImageCID) || string(r.Image) != "png" {
		t.Errorf("reply fallback: attached %q", r.Image)
	}
	// Nothing at all: no image element, no problem line unless there is one
	n.Image = GraphImage{}
	if e := EmailMessage(n); strings.Contains(e.HTML, "<img") || len(e.Image) != 0 {
		t.Error("a image from nothing")
	}
}

// Embedded ignores the links the notice carries.
func TestEmailEmbeddedAttachesEvenWithLinks(t *testing.T) {
	n := emailNotice()
	n.Image = GraphImage{Dark: darkLink, Light: lightLink, PNG: "png"}
	e := EmailMessage(n)
	if !strings.Contains(e.HTML, "cid:"+EmailImageCID) || strings.Contains(e.HTML, "blob.example") || string(e.Image) != "png" {
		t.Errorf("embedded: attached %q", e.Image)
	}
}
