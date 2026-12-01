package graphdraw

import (
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/draw"
)

// drawn paints the dashed lines on a white image of 120 x 20 pixels, as the links are (stroke 2, dashes 6 and 4).
func drawn(fromEnd bool, paths ...string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 120, 20))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	p := &painter{img: img, k: 1}
	p.dash(6, 4)
	p.dashFromEnd(fromEnd)
	p.stroke(color.NRGBA{A: 255}, 2)
	for _, d := range paths {
		p.svg(d, 0, 0, 1)
	}
	return img
}

// Links that end in one card share their last stretch (a merged link): drawn from the end, their dashes fall in step
// there, so the stretch looks like one dashed link; from their starts, the gaps of one fill with the dashes of the other.
func TestMergedLinksKeepTheirDashes(t *testing.T) {
	const long, short = "M-7 10L110 10", "M0 10L110 10" // 7 units apart in length: not a multiple of the 10 of a dash and its gap
	lo, hi := 20, 100                                    // the stretch they share, away from both starts
	same := func(a, b *image.RGBA) bool {
		for y := 0; y < 20; y++ {
			for x := lo; x < hi; x++ {
				if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
					return false
				}
			}
		}
		return true
	}
	if !same(drawn(true, long, short), drawn(true, short)) {
		t.Error("from the end, the two links' shared stretch differs from one link's")
	}
	if same(drawn(false, long, short), drawn(false, short)) {
		t.Error("from the start, the two links' dashes fell in step by chance: the test shows nothing")
	}
	// and the stretch is dashed: some pixels along it stay white
	img := drawn(true, long, short)
	gaps := 0
	for x := lo; x < hi; x++ {
		if img.RGBAAt(x, 10) == (color.RGBA{255, 255, 255, 255}) {
			gaps++
		}
	}
	if gaps == 0 {
		t.Error("the merged stretch has no gap")
	}
}
