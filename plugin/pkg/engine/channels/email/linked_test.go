package email

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// With the Email images setting Linked, emails get messages with the link in the HTML and no image part, the first email and the
// reply after an update; Embedded, and a notice without links, keep the inline PNG.
func TestLinkedImagesAreInTheHTMLAndNotAttached(t *testing.T) {
	const link = "https://acct.blob.example/c/a-dark.png?sig=s"
	c, out := capture(settings)
	c.LinkedImages = true
	n := notice()
	n.Image.Dark = link
	ref, err := c.Post(context.Background(), "a@x.com", n)
	if err != nil {
		t.Fatal(err)
	}
	_, parts := parse(t, (*out)[0].raw)
	if parts["cid"] != "" || !strings.Contains(parts["text/html"], `<img src="`+link+`"`) {
		t.Errorf("linked first email: cid %q, html lacks the link", parts["cid"])
	}
	if err := c.Update(context.Background(), ref, n); err != nil {
		t.Fatal(err)
	}
	if err := c.Reply(context.Background(), ref, []card.ThreadLine{{Text: "Checkout is degraded"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, parts = parse(t, (*out)[1].raw)
	if parts["cid"] != "" || !strings.Contains(parts["text/html"], link) {
		t.Errorf("linked reply: cid %q", parts["cid"])
	}

	// Embedded, the default: the PNG is attached, the link not used
	c.LinkedImages = false
	if _, err := c.Post(context.Background(), "a@x.com", n); err != nil {
		t.Fatal(err)
	}
	_, parts = parse(t, (*out)[2].raw)
	if parts["cid"] == "" || strings.Contains(parts["text/html"], link) {
		t.Error("an embedding setting got the link")
	}

	// Linked, but the notice has no link (the upload failed): the PNG is attached
	c.LinkedImages, n.Image.Dark = true, ""
	if _, err := c.Post(context.Background(), "a@x.com", n); err != nil {
		t.Fatal(err)
	}
	_, parts = parse(t, (*out)[3].raw)
	if parts["cid"] == "" || !strings.Contains(parts["text/html"], "cid:"+card.EmailImageCID) {
		t.Error("the fallback didn't attach the PNG")
	}
}
