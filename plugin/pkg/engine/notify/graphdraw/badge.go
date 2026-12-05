package graphdraw

import (
	"image"
	"image/color"
	"math"
)

// The "Powered by AzX" badge in the image's top right corner: the app's logo (src/img/logo.svg: AzX over a pulse
// line from red through amber to green) and the words, in pixels, small and quiet.
const (
	badgeLogo   = 34.0 // the logo's side
	badgeText   = 17.0 // the words' size
	badgeMargin = 26.0 // from the image's top and right edges
	badgeGap    = 10.0 // between the words and the logo
	badgeWords  = "Powered by AzX"
)

// pulse is the logo's line on its 24 x 24 grid, and the gradient it runs through.
var (
	pulse        = [][2]float64{{4.6, 17.2}, {8.8, 17.2}, {10, 15.3}, {11.6, 18.9}, {13, 16.3}, {13.8, 17.2}, {19.4, 17.2}}
	pulseColors  = [3]color.NRGBA{rgb(0xC5, 0x0F, 0x1F), rgb(0xFF, 0xB9, 0x00), rgb(0x13, 0xA1, 0x0E)}
	logoBlack    = rgb(0, 0, 0)
	logoText     = rgb(0xF8, 0xF6, 0xF0)
	badgeOpacity = 0.7
)

// pulseColor is the gradient at x on the logo's grid (4.6 to 19.4).
func pulseColor(x float64) color.NRGBA {
	t := math.Min(math.Max((x-4.6)/(19.4-4.6), 0), 1) * 2
	i := min(int(t), 1)
	f := t - float64(i)
	a, b := pulseColors[i], pulseColors[i+1]
	m := func(u, v uint8) uint8 { return uint8(math.Round(float64(u)*(1-f) + float64(v)*f)) }
	return rgb(m(a.R, b.R), m(a.G, b.G), m(a.B, b.B))
}

// badge draws "Powered by AzX" at the top right of img, in the theme's colors.
func badge(img *image.RGBA, pal Palette) {
	p := &painter{img: img, k: 1}
	words := badgeWords
	w := width(words, badgeText, medium)
	right := float64(img.Bounds().Dx()) - badgeMargin
	lx := right - badgeLogo
	ly := badgeMargin
	s := badgeLogo / 24

	// the words, in the text color toned down toward the background, centered on the logo
	p.text(words, lx-badgeGap-w, ly+badgeLogo/2+badgeText*0.36, badgeText, medium, over(pal.Text, pal.Background, badgeOpacity), alignLeft)

	// the logo's tile, with a hairline so the black shows on the dark background
	p.fill(pal.Divider)
	p.roundRect(lx-1, ly-1, badgeLogo+2, badgeLogo+2, 7)
	p.fill(logoBlack)
	p.roundRect(lx, ly, badgeLogo, badgeLogo, 6)
	p.text("AzX", lx+12*s, ly+13.4*s, 7.6*s, semiBold, logoText, alignCenter)

	p.caps(true)
	for i := 1; i < len(pulse); i++ {
		a, b := pulse[i-1], pulse[i]
		steps := max(1, int(math.Ceil(math.Hypot(b[0]-a[0], b[1]-a[1])/0.25)))
		for j := 0; j < steps; j++ {
			t0, t1 := float64(j)/float64(steps), float64(j+1)/float64(steps)
			x0, y0 := a[0]+(b[0]-a[0])*t0, a[1]+(b[1]-a[1])*t0
			x1, y1 := a[0]+(b[0]-a[0])*t1, a[1]+(b[1]-a[1])*t1
			p.stroke(pulseColor((x0+x1)/2), 1.1*s)
			p.line(lx+x0*s, ly+y0*s, lx+x1*s, ly+y1*s)
		}
	}
	p.caps(false)
}
