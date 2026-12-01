package graphdraw

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

//go:embed fonts/*.otf
var fontFS embed.FS

// The weights of Inter the panel uses: 400, 500 and, for the "?" of an Unknown state, 700, which the browser
// takes from the 600 file Grafana ships.
type weight int

const (
	regular weight = iota
	medium
	semiBold
)

type textAlign int

const (
	alignLeft textAlign = iota
	alignCenter
)

var (
	fontsOnce sync.Once
	fonts     [3]*opentype.Font
	fontsErr  error

	facesMu sync.Mutex
	faces   = map[faceKey]font.Face{}
)

type faceKey struct {
	w    weight
	size float64
}

func loadFonts() error {
	fontsOnce.Do(func() {
		for w, file := range map[weight]string{regular: "Inter-Regular.otf", medium: "Inter-Medium.otf", semiBold: "Inter-SemiBold.otf"} {
			b, err := fontFS.ReadFile("fonts/" + file)
			if err != nil {
				fontsErr = err
				return
			}
			f, err := opentype.Parse(b)
			if err != nil {
				fontsErr = fmt.Errorf("font %s: %w", file, err)
				return
			}
			fonts[w] = f
		}
	})
	return fontsErr
}

// faceOf is the font at a size in pixels, kept for the next text of that size.
func faceOf(w weight, px float64) font.Face {
	facesMu.Lock()
	defer facesMu.Unlock()
	key := faceKey{w, math.Round(px*64) / 64}
	if f, ok := faces[key]; ok {
		return f
	}
	f, err := opentype.NewFace(fonts[w], &opentype.FaceOptions{Size: key.size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err) // the sizes are positive numbers
	}
	faces[key] = f
	return f
}

// painter draws in graph units: k pixels to the unit, the graph's origin at (ox, oy) pixels, on img. The fill or stroke
// call sets what the next shapes are painted with.
type painter struct {
	img    *image.RGBA
	k      float64
	ox, oy float64

	filling   bool
	color     color.NRGBA
	lineWidth float64   // pixels
	dashes    []float64 // graph units
	roundCaps bool
	fromEnd   bool // dashes start at the end of each line, not at its start
}

func (p *painter) fill(c color.NRGBA) { p.filling, p.color = true, c }

func (p *painter) stroke(c color.NRGBA, w float64) {
	p.filling, p.color, p.lineWidth = false, c, w*p.k
}

// dash sets the dashes of the strokes (on and off lengths in graph units); none: solid lines.
func (p *painter) dash(lengths ...float64) { p.dashes = lengths }

// dashFromEnd sets whether the dashes of a line start at its end: the links that end in one card then draw their
// dashes in step on the stretch they share (as the panel's anchorDashAtEnd), so a merged link stays dashed.
func (p *painter) dashFromEnd(on bool) { p.fromEnd = on }

// caps sets whether strokes end in round caps (else butt ends).
func (p *painter) caps(round bool) { p.roundCaps = round }

func (p *painter) pos(x, y float64) (float64, float64) { return p.ox + x*p.k, p.oy + y*p.k }

func (p *painter) builder(x, y, s float64) *builder {
	return &builder{tf: func(tx, ty float64) pt {
		px, py := p.pos(x+tx*s, y+ty*s)
		return pt{px, py}
	}}
}

// paint fills the shape, or strokes its lines, in the current color.
func (p *painter) paint(sh shape) {
	if !p.filling {
		var dashes []float64
		for _, d := range p.dashes {
			dashes = append(dashes, d*p.k)
		}
		if p.fromEnd && len(dashes) > 0 {
			sh = reversed(sh)
		}
		sh = stroke(sh, p.lineWidth, dashes, p.roundCaps)
	}
	p.cover(sh, p.color)
}

// cover paints the area of the shapes, over what is there. The coverage is computed over the shapes' own pixels only.
func (p *painter) cover(sh shape, c color.NRGBA) {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, pl := range sh {
		for _, q := range pl.pts {
			minX, maxX = math.Min(minX, q.x), math.Max(maxX, q.x)
			minY, maxY = math.Min(minY, q.y), math.Max(maxY, q.y)
		}
	}
	area := image.Rect(int(math.Floor(minX))-1, int(math.Floor(minY))-1, int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1).Intersect(p.img.Bounds())
	if len(sh) == 0 || area.Empty() {
		return
	}
	ras := vector.NewRasterizer(area.Dx(), area.Dy())
	ras.DrawOp = draw.Over
	ox, oy := float64(area.Min.X), float64(area.Min.Y)
	for _, pl := range sh {
		for i, q := range pl.pts {
			if i == 0 {
				ras.MoveTo(float32(q.x-ox), float32(q.y-oy))
			} else {
				ras.LineTo(float32(q.x-ox), float32(q.y-oy))
			}
		}
		ras.ClosePath()
	}
	ras.Draw(p.img, area, image.NewUniform(c), image.Point{})
}

// svg paints SVG path data in graph units (scaled by s: an icon's 24 grid to its size) at (x, y).
func (p *painter) svg(d string, x, y, s float64) {
	b := p.builder(x, y, s)
	if b.svgPath(d) {
		p.paint(b.shape)
	}
}

// icon fills one of Grafana's icons of size px with its top left corner at (x, y).
func (p *painter) icon(name string, x, y, size float64, c color.NRGBA) {
	d := resourcetypes.IconPaths[name]
	if d == "" {
		return
	}
	p.dash()
	p.fill(c)
	p.svg(d, x, y, size/24)
}

func (p *painter) roundRect(x, y, w, h, r float64) {
	b := p.builder(x, y, 1)
	b.roundedRect(0, 0, w, h, r)
	p.paint(b.shape)
}

func (p *painter) circle(cx, cy, r float64) {
	b := p.builder(cx, cy, 1)
	b.circle(0, 0, r)
	p.paint(b.shape)
}

func (p *painter) line(x1, y1, x2, y2 float64) {
	b := p.builder(x1, y1, 1)
	b.moveTo(0, 0)
	b.lineTo(x2-x1, y2-y1)
	p.paint(b.shape)
}

// text draws s with its baseline at y, from x (left) or around x (center), in a size in graph units.
func (p *painter) text(s string, x, baseline, size float64, w weight, c color.NRGBA, align textAlign) {
	s = drawable(s, w)
	face := faceOf(w, size*p.k)
	px, py := p.pos(x, baseline)
	if align == alignCenter {
		px -= float64(font.MeasureString(face, s)) / 64 / 2
	}
	d := &font.Drawer{Dst: p.img, Src: image.NewUniform(c), Face: face,
		Dot: fixed.Point26_6{X: fixed.Int26_6(math.Round(px * 64)), Y: fixed.Int26_6(math.Round(py * 64))}}
	d.DrawString(s)
}

// width is the width of s in graph units at a size in graph units.
func width(s string, size float64, w weight) float64 {
	s = drawable(s, w)
	const scale = 8 // measured at a larger size, so the pixel grid doesn't round the widths
	return float64(font.MeasureString(faceOf(w, size*scale), s)) / 64 / scale
}

var glyphBuf sfnt.Buffer // guarded by facesMu

// drawable is s with each character the font has no glyph for (Chinese, emoji: Inter covers Latin, Greek and
// Cyrillic) replaced by "?", so a name is never drawn with letters missing and the widths follow what is drawn.
func drawable(s string, w weight) string {
	facesMu.Lock()
	defer facesMu.Unlock()
	var b strings.Builder
	for _, r := range s {
		if i, err := fonts[w].GlyphIndex(&glyphBuf, r); err != nil || (i == 0 && r != 0) {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// reversed is the shape with each line walked the other way.
func reversed(sh shape) shape {
	out := make(shape, len(sh))
	for i, pl := range sh {
		pl.pts = slices.Clone(pl.pts)
		slices.Reverse(pl.pts)
		out[i] = pl
	}
	return out
}
