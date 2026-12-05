package images

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// refOfLink is the blob a image link (https://<account>.blob.core.windows.net/<container>/<name>?<SAS>) points at,
// with the expiry in its signature; nil for no link.
func refOfLink(link string) *records.BlobRef {
	if link == "" {
		return nil
	}
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	_, name, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	if name == "" {
		return nil
	}
	ref := &records.BlobRef{Blob: name}
	if se := u.Query().Get("se"); se != "" {
		if t, err := time.Parse(time.RFC3339, se); err == nil {
			ref.Expires = t.UTC()
		}
	}
	return ref
}

// Blobs keeps the drawn PNGs by the hash of their bytes (alertevents.Recorder: the table hm_images): the card's record
// refers to a image by id, and the timeline shows the same copy.
type Blobs interface {
	PutImage(ctx context.Context, theme string, png []byte) (id string, err error)
	Image(ctx context.Context, id string) (png []byte, ok bool, err error)
}

// blobTimeout is how long a image takes to store or read: a card waits for it.
const blobTimeout = 5 * time.Second

// Store is never nil: nil marks a card stored before the images were kept.
// The drawn PNGs are kept (in blobs, the record has their ids) only for a card that embeds them (keepPNG: the Teams bot's
// with the Teams images setting Embedded), since it is redrawn from the record; the timeline's image of the moment
// (GraphImage.MomentPNG) is kept for every card. Without blobs, or when one can't be stored, the record has no id.
func Store(img card.GraphImage, keepPNG bool, blobs Blobs) *records.Images {
	p := &records.Images{Dark: refOfLink(img.Dark), Light: refOfLink(img.Light), Stable: refOfLink(img.Stable), Problem: img.Problem, Key: img.Key, Cause: img.Cause,
		LinkProblem: img.LinkProblem, Moment: img.MomentID}
	if blobs == nil {
		return p
	}
	put := func(theme, png string) string {
		if png == "" {
			return ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), blobTimeout)
		defer cancel()
		id, err := blobs.PutImage(ctx, theme, []byte(png))
		if err != nil {
			slog.Warn("Keeping a drawn image failed", "theme", theme, "error", err)
		}
		return id
	}
	if keepPNG {
		p.DarkPic, p.LightPic = put("dark", img.DarkPNG), put("light", img.LightPNG)
	}
	if img.MomentPNG != "" {
		p.Moment = put("", img.MomentPNG)
	}
	return p
}

// pngOf reads a stored image's bytes; "" when it is gone.
func (r *Renderer) pngOf(id string) string {
	if id == "" || r.Blobs == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), blobTimeout)
	defer cancel()
	png, ok, err := r.Blobs.Image(ctx, id)
	if err != nil {
		slog.Warn("Reading a stored image failed", "error", err)
	}
	if !ok {
		return ""
	}
	return string(png)
}

// Restore is the images as the card draws them, their links signed now (until the expiry kept with each);
// none for a card stored without. Without the images storage there are no links. A graph whose images have all
// expired says so on the card ("image expired"), as a failed render does. The links belong to the images account
// and container of the settings now: change either and the images of the cards already posted are gone.
func (r *Renderer) Restore(p *records.Images) card.GraphImage {
	if p == nil {
		return card.GraphImage{}
	}
	expired := func(refs ...*records.BlobRef) bool {
		for _, r := range refs {
			if r != nil && !r.Expires.IsZero() && !r.Expires.After(time.Now()) {
				return true
			}
		}
		return false
	}
	problem := func(existing, dark, light string, refs ...*records.BlobRef) string {
		if existing == "" && dark == "" && light == "" && expired(refs...) {
			return "image expired"
		}
		return existing
	}
	link := func(ref *records.BlobRef) string {
		if ref == nil || r.Images == nil {
			return ""
		}
		exp := ref.Expires
		if exp.IsZero() {
			exp = time.Now().AddDate(0, 0, LinkDays)
		} else if !exp.After(time.Now()) {
			return "" // the blob is deleted by now
		}
		u, err := r.Images.Link(ref.Blob, exp)
		if err != nil {
			slog.Warn("Signing a image's link failed", "blob", ref.Blob, "error", err)
			return ""
		}
		return u
	}
	d, l := link(p.Dark), link(p.Light)
	darkPNG, lightPNG := r.pngOf(p.DarkPic), r.pngOf(p.LightPic)
	return card.GraphImage{Dark: d, Light: l, Stable: link(p.Stable), Problem: problem(p.Problem, d+darkPNG, l+lightPNG, p.Dark, p.Light), Key: p.Key, Cause: p.Cause, LinkProblem: p.LinkProblem,
		DarkPNG: darkPNG, LightPNG: lightPNG, MomentID: p.Moment}
}
