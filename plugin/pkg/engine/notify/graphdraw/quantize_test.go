package graphdraw

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"
)

// The image is a PNG with a palette of at most 256 colors, and the same graph gives the same bytes.
func TestImagesHaveAPaletteOf256Colors(t *testing.T) {
	nodes, edges := shop()
	a, err := Draw(context.Background(), nodes, edges, Options{Theme: "light"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(a))
	if err != nil {
		t.Fatal(err)
	}
	pi, ok := img.(*image.Paletted)
	if !ok || len(pi.Palette) > 256 {
		t.Fatalf("image is %T with %d colors; want a palette of at most 256", img, len(pi.Palette))
	}
	if len(a) > 120<<10 {
		t.Errorf("image is %d bytes", len(a))
	}
	b, _ := Draw(context.Background(), nodes, edges, Options{Theme: "light"})
	if !bytes.Equal(a, b) {
		t.Error("the same graph gave different bytes")
	}
}

// The badge is in the top right corner, in both themes: pixels there are not the background.
func TestBadgeIsInTheTopRightCorner(t *testing.T) {
	nodes, edges := shop()
	for _, theme := range []string{"dark", "light"} {
		b, err := Draw(context.Background(), nodes, edges, Options{Theme: theme})
		if err != nil {
			t.Fatal(err)
		}
		img, _ := png.Decode(bytes.NewReader(b))
		bg := img.At(5, 5)
		differs := 0
		for y := 20; y < 64; y++ {
			for x := 1700; x < 1980; x++ {
				if img.At(x, y) != bg {
					differs++
				}
			}
		}
		if differs < 500 {
			t.Errorf("%s: only %d pixels in the corner differ from the background", theme, differs)
		}
	}
}

// An image of few colors keeps them exactly.
func TestQuantizeKeepsFewColors(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for x, c := range []uint8{10, 10, 200, 90} {
		img.Pix[4*x], img.Pix[4*x+1], img.Pix[4*x+2], img.Pix[4*x+3] = c, c, c, 255
	}
	pal, index := quantize(img)
	if len(pal) != 3 {
		t.Fatalf("%d colors, want 3", len(pal))
	}
	for _, c := range []uint8{10, 200, 90} {
		r, _, _, _ := pal[index[pack(c, c, c)]].RGBA()
		if uint8(r>>8) != c {
			t.Errorf("color %d came out as %d", c, r>>8)
		}
	}
}
