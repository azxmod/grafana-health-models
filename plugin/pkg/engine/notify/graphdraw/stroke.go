package graphdraw

import "math"

// stroke turns the lines of a shape into the polygons that cover them: a rectangle for each segment, a round join where
// the line turns, a round cap on each end when roundCaps (else a butt end). dashes are the lengths of the dashes and gaps
// in pixels (none: a solid line). The polygons all run the same way round, so where they overlap they fill the same area
// once.
func stroke(sh shape, width float64, dashes []float64, roundCaps bool) shape {
	var out shape
	if !validDashes(dashes) {
		dashes = nil
	}
	for _, p := range sh {
		pts := dedupe(p.pts)
		if p.closed && len(pts) > 2 && dist(pts[0], pts[len(pts)-1]) <= 1e-6 {
			pts = pts[:len(pts)-1] // the closing segment would have no length
		}
		if p.closed && len(pts) > 1 {
			pts = append(pts, pts[0])
		}
		if len(pts) < 2 {
			continue
		}
		if len(dashes) > 0 {
			for _, line := range dash(pts, dashes) {
				out = append(out, strokeLine(line, width, false, roundCaps)...)
			}
			continue
		}
		out = append(out, strokeLine(pts, width, p.closed, roundCaps)...)
	}
	return out
}

// validDashes is whether a pattern can be walked: lengths that are not negative or NaN and add up to something.
func validDashes(pattern []float64) bool {
	sum := 0.0
	for _, d := range pattern {
		if d < 0 || math.IsNaN(d) || math.IsInf(d, 0) {
			return false
		}
		sum += d
	}
	return sum > 0
}

func dedupe(pts []pt) []pt {
	var out []pt
	for _, p := range pts {
		if len(out) == 0 || dist(out[len(out)-1], p) > 1e-6 {
			out = append(out, p)
		}
	}
	return out
}

// dash cuts a polyline into the dashes of the pattern (on, off, on, off, ...), starting with a dash.
func dash(pts []pt, pattern []float64) [][]pt {
	var out [][]pt
	i, left, on := 0, pattern[0], true
	var cur []pt
	if on {
		cur = []pt{pts[0]}
	}
	for s := 0; s+1 < len(pts); s++ {
		a, b := pts[s], pts[s+1]
		length := dist(a, b)
		pos := 0.0
		for length-pos > left {
			pos += left
			t := pos / length
			p := pt{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t}
			if on {
				cur = append(cur, p)
				out = append(out, cur)
				cur = nil
			} else {
				cur = []pt{p}
			}
			on = !on
			i = (i + 1) % len(pattern)
			left = pattern[i]
		}
		left -= length - pos
		if on {
			cur = append(cur, b)
		}
	}
	if on && len(cur) > 1 {
		out = append(out, cur)
	}
	return out
}

// strokeLine strokes one polyline; closed: the last point is where the first one is, and it gets a join too.
func strokeLine(pts []pt, width float64, closed, roundCaps bool) shape {
	var out shape
	h := width / 2
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		l := dist(a, b)
		if l == 0 {
			continue
		}
		nx, ny := -(b.y-a.y)/l*h, (b.x-a.x)/l*h
		out = append(out, ccw(poly{pts: []pt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}}, closed: true}))
	}
	for i := 1; i+1 < len(pts); i++ {
		if turns(pts[i-1], pts[i], pts[i+1]) {
			out = append(out, disc(pts[i], h))
		}
	}
	if closed && len(pts) > 2 && turns(pts[len(pts)-2], pts[0], pts[1]) {
		out = append(out, disc(pts[0], h))
	}
	if roundCaps && !closed {
		out = append(out, disc(pts[0], h), disc(pts[len(pts)-1], h))
	}
	return out
}

// turns is whether the line bends at b by more than a small angle (a rectangle's corner gap would show).
func turns(a, b, c pt) bool {
	d1x, d1y := b.x-a.x, b.y-a.y
	d2x, d2y := c.x-b.x, c.y-b.y
	cross := d1x*d2y - d1y*d2x
	dot := d1x*d2x + d1y*d2y
	return math.Abs(math.Atan2(cross, dot)) > 0.14
}

// disc is a circle as a polygon, with sides short enough for a tenth of a pixel.
func disc(c pt, r float64) poly {
	n := 12
	if r > 0.2 {
		n = int(math.Ceil(math.Pi / math.Acos(1-0.1/r)))
	}
	n = min(max(n, 8), 48)
	p := poly{closed: true}
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		p.pts = append(p.pts, pt{c.x + r*math.Cos(a), c.y + r*math.Sin(a)})
	}
	return p
}

// ccw is the polygon turned to run the positive way round (the signed area positive).
func ccw(p poly) poly {
	area := 0.0
	for i, a := range p.pts {
		b := p.pts[(i+1)%len(p.pts)]
		area += a.x*b.y - b.x*a.y
	}
	if area < 0 {
		for i, j := 0, len(p.pts)-1; i < j; i, j = i+1, j-1 {
			p.pts[i], p.pts[j] = p.pts[j], p.pts[i]
		}
	}
	return p
}
