package graphdraw

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
)

// encode is the image as a PNG with a palette of at most 256 colors, taken from the image's own colors (median
// cut, weighted by how many pixels have each), without dithering: the image is flat fills and anti-aliased edges, and
// a palette of 256 keeps it sharp at about a third of the bytes of a true-color PNG.
func encode(img *image.RGBA) ([]byte, error) {
	pal, index := quantize(img)
	out := image.NewPaletted(img.Bounds(), pal)
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[(y-b.Min.Y)*img.Stride:]
		dst := out.Pix[(y-b.Min.Y)*out.Stride:]
		for x := 0; x < b.Dx(); x++ {
			dst[x] = index[pack(row[4*x], row[4*x+1], row[4*x+2])]
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func pack(r, g, b uint8) uint32 { return uint32(r)<<16 | uint32(g)<<8 | uint32(b) }

// weighted is a color and the number of pixels that have it.
type weighted struct {
	c [3]uint8
	n int
}

// quantize is the palette of an opaque image and, for each color in it, the index of the palette entry nearest to it.
func quantize(img *image.RGBA) (color.Palette, map[uint32]uint8) {
	counts := map[uint32]int{}
	for i := 0; i < len(img.Pix); i += 4 {
		counts[pack(img.Pix[i], img.Pix[i+1], img.Pix[i+2])]++
	}
	all := make([]weighted, 0, len(counts))
	for k, n := range counts {
		all = append(all, weighted{[3]uint8{uint8(k >> 16), uint8(k >> 8), uint8(k)}, n})
	}
	// map order is random: sort, so the same image gives the same bytes
	slices.SortFunc(all, func(a, b weighted) int { return int(pack(a.c[0], a.c[1], a.c[2])) - int(pack(b.c[0], b.c[1], b.c[2])) })

	boxes := [][]weighted{all}
	for len(boxes) < 256 {
		// split the box whose colors spread the most
		best, bestRange, bestCh := -1, 0, 0
		for i, bx := range boxes {
			if len(bx) < 2 {
				continue
			}
			if r, ch := spread(bx); r > bestRange {
				best, bestRange, bestCh = i, r, ch
			}
		}
		if best < 0 {
			break
		}
		bx := boxes[best]
		slices.SortStableFunc(bx, func(a, b weighted) int { return int(a.c[bestCh]) - int(b.c[bestCh]) })
		total := 0
		for _, w := range bx {
			total += w.n
		}
		cut, run := len(bx)-1, 0
		for i, w := range bx {
			if run += w.n; run*2 >= total {
				cut = min(max(i+1, 1), len(bx)-1)
				break
			}
		}
		boxes[best] = bx[:cut]
		boxes = append(boxes, bx[cut:])
	}

	pal := make(color.Palette, len(boxes))
	for i, bx := range boxes {
		var sum [3]int
		total := 0
		for _, w := range bx {
			for c := range sum {
				sum[c] += int(w.c[c]) * w.n
			}
			total += w.n
		}
		pal[i] = color.RGBA{uint8((sum[0] + total/2) / total), uint8((sum[1] + total/2) / total), uint8((sum[2] + total/2) / total), 255}
	}
	index := make(map[uint32]uint8, len(all))
	for _, w := range all {
		bestI, bestD := 0, int(^uint(0)>>1)
		for i, p := range pal {
			c := p.(color.RGBA)
			dr, dg, db := int(c.R)-int(w.c[0]), int(c.G)-int(w.c[1]), int(c.B)-int(w.c[2])
			if d := dr*dr + dg*dg + db*db; d < bestD {
				bestI, bestD = i, d
			}
		}
		index[pack(w.c[0], w.c[1], w.c[2])] = uint8(bestI)
	}
	return pal, index
}

// spread is the widest range of a channel in a box, and the channel.
func spread(bx []weighted) (width, channel int) {
	lo, hi := [3]uint8{255, 255, 255}, [3]uint8{}
	for _, w := range bx {
		for c := range lo {
			lo[c], hi[c] = min(lo[c], w.c[c]), max(hi[c], w.c[c])
		}
	}
	width = -1
	for c := range lo {
		if r := int(hi[c]) - int(lo[c]); r > width {
			width, channel = r, c
		}
	}
	return width, channel
}
