package graphdraw

import (
	"math"
	"testing"
)

func ident(x, y float64) pt { return pt{x, y} }

func TestALineAfterCloseStartsWhereTheClosedPathStarted(t *testing.T) {
	b := &builder{tf: ident}
	if !b.svgPath("M10 10 L20 10 L20 20 Z L5 5") {
		t.Fatal("path not parsed")
	}
	if len(b.shape) != 2 || b.shape[1].pts[0] != (pt{10, 10}) || b.shape[1].pts[1] != (pt{5, 5}) {
		t.Fatalf("shape %+v; want the second subpath from (10, 10) to (5, 5)", b.shape)
	}
}

func TestAnArcWithoutSweepEndsAtItsEndpoint(t *testing.T) {
	b := &builder{tf: ident}
	b.moveTo(10, 10)
	b.arcTo(5, 5, 0, false, true, 10+1e-14, 10)
	last := b.cur.pts[len(b.cur.pts)-1]
	if math.IsNaN(last.x) || math.IsNaN(last.y) || math.Abs(last.x-10) > 1e-6 {
		t.Errorf("the arc ends at %+v", last)
	}
	if b.last.x != 10+1e-14 {
		t.Errorf("the current point is %+v, not the arc's end", b.last)
	}
}

func TestStrokeSurvivesBadDashesAndAClosingDuplicate(t *testing.T) {
	square := shape{{pts: []pt{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}}, closed: true}}
	for _, dashes := range [][]float64{{0, 0}, {math.NaN(), 3}, {-1, 2}, {}} {
		out := stroke(square, 2, dashes, false)
		if len(out) == 0 {
			t.Errorf("dashes %v: nothing drawn", dashes)
		}
		for _, p := range out {
			for _, q := range p.pts {
				if math.IsNaN(q.x) || math.IsNaN(q.y) {
					t.Fatalf("dashes %v: a NaN point", dashes)
				}
			}
		}
	}
	// the duplicate last point of a closed polygon is not a zero-length closing segment: 4 sides, 4 joins at most
	if n := len(stroke(square, 2, nil, false)); n > 8 {
		t.Errorf("%d polygons for a square", n)
	}
}

func TestDashesCutALineIntoPieces(t *testing.T) {
	line := shape{{pts: []pt{{0, 0}, {30, 0}}}}
	if n := len(stroke(line, 2, []float64{6, 4}, false)); n != 3 {
		t.Errorf("%d dashes in 30 px of a 6 on, 4 off pattern, want 3", n)
	}
}
