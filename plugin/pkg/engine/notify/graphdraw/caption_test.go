package graphdraw

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"strings"
	"testing"
)

// far is whether the pixel differs by more than the 256-color palette's rounding.
func far(a, b image.Image, x, y int) bool {
	ar, ag, ab, _ := a.At(x, y).RGBA()
	br, bg, bb, _ := b.At(x, y).RGBA()
	return absDiff(ar, br) > 40<<8 || absDiff(ag, bg) > 40<<8 || absDiff(ab, bb) > 40<<8
}

func TestCaptionText(t *testing.T) {
	for _, tc := range []struct{ model, tenant, want string }{
		{"Online shop", "", "Online shop"},
		{"Online shop", "aws-prod", "Online shop · aws-prod"},
		{"", "aws-prod", "aws-prod"},
		{"", "", ""},
	} {
		if got := Caption(tc.model, tc.tenant); got != tc.want {
			t.Errorf("Caption(%q, %q) = %q, want %q", tc.model, tc.tenant, got, tc.want)
		}
	}
}

// A long caption is cut with an ellipsis and ends before the badge's words.
func TestFitWidthTruncates(t *testing.T) {
	if err := loadFonts(); err != nil {
		t.Fatal(err)
	}
	if got := fitWidth("Short", 500, captionText, medium); got != "Short" {
		t.Errorf("a short caption changed: %q", got)
	}
	long := strings.Repeat("Online shop ", 40)
	got := fitWidth(long, 500, captionText, medium)
	if !strings.HasSuffix(got, "…") || width(got, captionText, medium) > 500 {
		t.Errorf("not cut to fit: %q (%.0f px)", got, width(got, captionText, medium))
	}
}

// The caption changes the top left corner only, in both themes, and a long one stops before the badge.
func TestCaptionDrawsInTheTopLeft(t *testing.T) {
	nodes, edges := shop()
	for _, theme := range []string{"dark", "light"} {
		decode := func(o Options) image.Image {
			data, err := Draw(context.Background(), nodes, edges, o)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			return img
		}
		plain := decode(Options{Theme: theme})
		with := decode(Options{Theme: theme, Caption: Caption("Online shop", "aws-prod")})
		long := decode(Options{Theme: theme, Caption: strings.Repeat("Online shop · ", 60)})
		changed := func(a, c image.Image, x0, x1 int) int {
			n := 0
			for y := 0; y < 80; y++ {
				for x := x0; x < x1; x++ {
					if far(a, c, x, y) {
						n++
					}
				}
			}
			return n
		}
		if changed(plain, with, 0, 600) == 0 {
			t.Errorf("%s: the caption isn't drawn", theme)
		}
		if n := changed(plain, with, 600, plain.Bounds().Dx()); n != 0 {
			t.Errorf("%s: the caption touched %d pixels beyond its corner", theme, n)
		}
		words := int(float64(plain.Bounds().Dx()) - badgeMargin - badgeLogo - badgeGap - width(badgeWords, badgeText, medium))
		if n := changed(plain, long, words, plain.Bounds().Dx()); n != 0 {
			t.Errorf("%s: a long caption reaches the badge (%d pixels)", theme, n)
		}
	}
}
