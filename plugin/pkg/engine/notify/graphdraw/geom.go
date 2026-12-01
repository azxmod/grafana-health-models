package graphdraw

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// pt is a point in pixels.
type pt struct{ x, y float64 }

// poly is one subpath as a polyline: curves are flattened as they are added.
type poly struct {
	pts    []pt
	closed bool
}

// shape is a set of subpaths in pixels.
type shape []poly

// builder collects a shape. Coordinates go through tf, which maps the drawing's units to pixels (a scale and an offset).
type builder struct {
	tf    func(x, y float64) pt
	shape shape
	cur   *poly
	last  pt // the current point, in the drawing's units
	start pt // where the subpath began, in the drawing's units
}

func (b *builder) moveTo(x, y float64) {
	b.shape = append(b.shape, poly{pts: []pt{b.tf(x, y)}})
	b.cur = &b.shape[len(b.shape)-1]
	b.last, b.start = pt{x, y}, pt{x, y}
}

func (b *builder) lineTo(x, y float64) {
	if b.cur == nil { // after a close the next subpath starts where the closed one did
		b.moveTo(b.last.x, b.last.y)
	}
	b.cur.pts = append(b.cur.pts, b.tf(x, y))
	b.last = pt{x, y}
}

func (b *builder) closePath() {
	if b.cur != nil {
		b.cur.closed = true
		b.last = b.start
		b.cur = nil
	}
}

// cubicTo adds a cubic Bézier from the current point, flattened to segments about two pixels long.
func (b *builder) cubicTo(x1, y1, x2, y2, x, y float64) {
	if b.cur == nil {
		b.moveTo(b.last.x, b.last.y)
	}
	p0 := b.cur.pts[len(b.cur.pts)-1]
	p1, p2, p3 := b.tf(x1, y1), b.tf(x2, y2), b.tf(x, y)
	n := int(math.Ceil((dist(p0, p1) + dist(p1, p2) + dist(p2, p3)) / 2))
	n = min(max(n, 3), 64)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		b.cur.pts = append(b.cur.pts, pt{
			u*u*u*p0.x + 3*u*u*t*p1.x + 3*u*t*t*p2.x + t*t*t*p3.x,
			u*u*u*p0.y + 3*u*u*t*p1.y + 3*u*t*t*p2.y + t*t*t*p3.y,
		})
	}
	b.last = pt{x, y}
}

func (b *builder) quadTo(x1, y1, x, y float64) {
	p0 := b.last
	b.cubicTo(p0.x+2.0/3*(x1-p0.x), p0.y+2.0/3*(y1-p0.y), x+2.0/3*(x1-x), y+2.0/3*(y1-y), x, y)
}

// arcTo adds an SVG elliptical arc (endpoint form) from the current point, as cubics.
func (b *builder) arcTo(rx, ry, phiDeg float64, large, sweep bool, x, y float64) {
	x0, y0 := b.last.x, b.last.y
	if rx == 0 || ry == 0 || (x0 == x && y0 == y) {
		b.lineTo(x, y)
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	phi := phiDeg * math.Pi / 180
	cos, sin := math.Cos(phi), math.Sin(phi)
	dx, dy := (x0-x)/2, (y0-y)/2
	x1, y1 := cos*dx+sin*dy, -sin*dx+cos*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		s := math.Sqrt(l)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	coef := 0.0
	if den != 0 && num > 0 {
		coef = math.Sqrt(num / den)
	}
	if large == sweep {
		coef = -coef
	}
	cx1, cy1 := coef*rx*y1/ry, -coef*ry*x1/rx
	cx, cy := cos*cx1-sin*cy1+(x0+x)/2, sin*cx1+cos*cy1+(y0+y)/2
	angle := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	th1 := angle(1, 0, (x1-cx1)/rx, (y1-cy1)/ry)
	dth := angle((x1-cx1)/rx, (y1-cy1)/ry, (-x1-cx1)/rx, (-y1-cy1)/ry)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dth) / (math.Pi / 2)))
	if n == 0 || math.IsNaN(dth) {
		b.lineTo(x, y)
		return
	}
	step := dth / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	pointAt := func(t float64) (float64, float64, float64, float64) {
		ct, st := math.Cos(t), math.Sin(t)
		px, py := rx*ct, ry*st
		dxp, dyp := -rx*st, ry*ct
		return cos*px - sin*py + cx, sin*px + cos*py + cy, cos*dxp - sin*dyp, sin*dxp + cos*dyp
	}
	t := th1
	for i := 0; i < n; i++ {
		ax, ay, adx, ady := pointAt(t)
		ex, ey, edx, edy := pointAt(t + step)
		if i == n-1 {
			ex, ey = x, y
		}
		b.cubicTo(ax+k*adx, ay+k*ady, ex-k*edx, ey-k*edy, ex, ey)
		t += step
	}
}

func dist(a, b pt) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

// kappa is the control distance of a cubic quarter circle.
const kappa = 0.5522847498307936

// roundedRect adds a rectangle with rounded corners, from its top left corner, in the drawing's units.
func (b *builder) roundedRect(x, y, w, h, r float64) {
	r = math.Min(r, math.Min(w, h)/2)
	c := r * kappa
	b.moveTo(x+r, y)
	b.lineTo(x+w-r, y)
	b.cubicTo(x+w-r+c, y, x+w, y+r-c, x+w, y+r)
	b.lineTo(x+w, y+h-r)
	b.cubicTo(x+w, y+h-r+c, x+w-r+c, y+h, x+w-r, y+h)
	b.lineTo(x+r, y+h)
	b.cubicTo(x+r-c, y+h, x, y+h-r+c, x, y+h-r)
	b.lineTo(x, y+r)
	b.cubicTo(x, y+r-c, x+r-c, y, x+r, y)
	b.closePath()
}

// circle adds a circle.
func (b *builder) circle(cx, cy, r float64) {
	c := r * kappa
	b.moveTo(cx+r, cy)
	b.cubicTo(cx+r, cy+c, cx+c, cy+r, cx, cy+r)
	b.cubicTo(cx-c, cy+r, cx-r, cy+c, cx-r, cy)
	b.cubicTo(cx-r, cy-c, cx-c, cy-r, cx, cy-r)
	b.cubicTo(cx+c, cy-r, cx+r, cy-c, cx+r, cy)
	b.closePath()
}

// svgPath adds SVG path data (all its commands; numbers in the drawing's units).
func (b *builder) svgPath(d string) bool {
	t := &pathTokens{s: d}
	var cmd byte
	var cp pt // the last control point, for S and T
	prev := byte(0)
	for {
		t.skip()
		if t.i >= len(t.s) {
			return true
		}
		if c := t.s[t.i]; unicode.IsLetter(rune(c)) {
			cmd = c
			t.i++
		} else if cmd == 0 {
			return false
		}
		rel := cmd >= 'a' && cmd <= 'z'
		up := byte(unicode.ToUpper(rune(cmd)))
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = b.last.x, b.last.y
		}
		num := func(n int) []float64 {
			out := make([]float64, n)
			for i := range out {
				v, ok := t.number()
				if !ok {
					t.bad = true
					return out
				}
				out[i] = v
			}
			return out
		}
		switch up {
		case 'Z':
			b.closePath()
			cmd = 0
		case 'M':
			v := num(2)
			b.moveTo(ox+v[0], oy+v[1])
			cmd = map[bool]byte{true: 'l', false: 'L'}[rel] // further pairs are lines
		case 'L':
			v := num(2)
			b.lineTo(ox+v[0], oy+v[1])
		case 'H':
			v := num(1)
			b.lineTo(ox+v[0], b.last.y)
		case 'V':
			v := num(1)
			b.lineTo(b.last.x, oy+v[0])
		case 'C':
			v := num(6)
			b.cubicTo(ox+v[0], oy+v[1], ox+v[2], oy+v[3], ox+v[4], oy+v[5])
			cp = pt{ox + v[2], oy + v[3]}
		case 'S':
			v := num(4)
			c1 := b.last
			if prev == 'C' || prev == 'S' {
				c1 = pt{2*b.last.x - cp.x, 2*b.last.y - cp.y}
			}
			b.cubicTo(c1.x, c1.y, ox+v[0], oy+v[1], ox+v[2], oy+v[3])
			cp = pt{ox + v[0], oy + v[1]}
		case 'Q':
			v := num(4)
			b.quadTo(ox+v[0], oy+v[1], ox+v[2], oy+v[3])
			cp = pt{ox + v[0], oy + v[1]}
		case 'T':
			v := num(2)
			c1 := b.last
			if prev == 'Q' || prev == 'T' {
				c1 = pt{2*b.last.x - cp.x, 2*b.last.y - cp.y}
			}
			b.quadTo(c1.x, c1.y, ox+v[0], oy+v[1])
			cp = c1
		case 'A':
			v := num(3)
			large, sweep := t.flag(), t.flag()
			e := num(2)
			b.arcTo(v[0], v[1], v[2], large, sweep, ox+e[0], oy+e[1])
		default:
			return false
		}
		if t.bad {
			return false
		}
		prev = up
	}
}

// pathTokens reads SVG path data.
type pathTokens struct {
	s   string
	i   int
	bad bool
}

func (t *pathTokens) skip() {
	for t.i < len(t.s) && (t.s[t.i] == ' ' || t.s[t.i] == ',' || t.s[t.i] == '\n' || t.s[t.i] == '\t' || t.s[t.i] == '\r') {
		t.i++
	}
}

func (t *pathTokens) number() (float64, bool) {
	t.skip()
	j := t.i
	if j < len(t.s) && (t.s[j] == '-' || t.s[j] == '+') {
		j++
	}
	digits, dot := false, false
	for j < len(t.s) {
		c := t.s[j]
		switch {
		case c >= '0' && c <= '9':
			digits = true
		case c == '.' && !dot:
			dot = true
		case (c == 'e' || c == 'E') && digits:
			j++
			if j < len(t.s) && (t.s[j] == '-' || t.s[j] == '+') {
				j++
			}
			for j < len(t.s) && t.s[j] >= '0' && t.s[j] <= '9' {
				j++
			}
			v, err := strconv.ParseFloat(t.s[t.i:j], 64)
			t.i = j
			return v, err == nil
		default:
			goto done
		}
		j++
	}
done:
	if !digits {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimPrefix(t.s[t.i:j], "+"), 64)
	t.i = j
	return v, err == nil
}

// flag reads an arc's 0 or 1 flag, which may have no separator after it.
func (t *pathTokens) flag() bool {
	t.skip()
	if t.i < len(t.s) && (t.s[t.i] == '0' || t.s[t.i] == '1') {
		t.i++
		return t.s[t.i-1] == '1'
	}
	t.bad = true
	return false
}
