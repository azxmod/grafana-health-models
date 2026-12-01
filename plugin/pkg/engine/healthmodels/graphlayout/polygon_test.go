package graphlayout

import (
	"slices"
	"testing"
)

func TestUnion(t *testing.T) {
	r := func(x, y, w, h float64) Rect { return Rect{x, y, w, h} }
	tests := []struct {
		name  string
		rects []Rect
		want  [][]Point
	}{
		{"none", nil, nil},
		{"empty rectangle dropped", []Rect{r(0, 0, 0, 5)}, nil},
		{"one rectangle", []Rect{r(0, 0, 10, 5)}, [][]Point{{{0, 0}, {10, 0}, {10, 5}, {0, 5}}}},
		{"L shape", []Rect{r(0, 0, 4, 10), r(0, 10, 12, 8)},
			[][]Point{{{0, 0}, {4, 0}, {4, 10}, {12, 10}, {12, 18}, {0, 18}}}},
		{"T shape", []Rect{r(4, 0, 4, 10), r(0, 10, 12, 4)},
			[][]Point{{{4, 0}, {8, 0}, {8, 10}, {12, 10}, {12, 14}, {0, 14}, {0, 10}, {4, 10}}}},
		{"notch", []Rect{r(0, 0, 4, 10), r(8, 0, 4, 10), r(0, 10, 12, 4)},
			[][]Point{{{0, 0}, {4, 0}, {4, 10}, {8, 10}, {8, 0}, {12, 0}, {12, 14}, {0, 14}}}},
		{"touching rectangles have no seam", []Rect{r(0, 0, 5, 5), r(5, 0, 5, 5)}, [][]Point{{{0, 0}, {10, 0}, {10, 5}, {0, 5}}}},
		{"float error between rows closes", []Rect{r(0, 0, 10, 5), r(0, 5.0000001, 10, 5)}, [][]Point{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}},
		{"a rectangle inside another", []Rect{r(0, 0, 20, 20), r(5, 5, 4, 4)}, [][]Point{{{0, 0}, {20, 0}, {20, 20}, {0, 20}}}},
		{"two pieces", []Rect{r(0, 0, 5, 5), r(20, 0, 5, 5)}, [][]Point{{{0, 0}, {5, 0}, {5, 5}, {0, 5}}, {{20, 0}, {25, 0}, {25, 5}, {20, 5}}}},
		{"a hole is its own counterclockwise loop", []Rect{r(0, 0, 10, 3), r(0, 7, 10, 3), r(0, 3, 3, 4), r(7, 3, 3, 4)},
			[][]Point{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}, {{3, 3}, {3, 7}, {7, 7}, {7, 3}}}},
		{"pieces that touch at a corner stay apart", []Rect{r(0, 0, 5, 5), r(5, 5, 5, 5)},
			[][]Point{{{0, 0}, {5, 0}, {5, 5}, {0, 5}}, {{5, 5}, {10, 5}, {10, 10}, {5, 10}}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Union(tc.rects)
			slices.SortFunc(got, func(a, b []Point) int { return comparePoints(a[0], b[0]) })
			if len(got) != len(tc.want) {
				t.Fatalf("loops = %v, want %v", got, tc.want)
			}
			for i := range got {
				if !slices.Equal(got[i], tc.want[i]) {
					t.Errorf("loop %d = %v, want %v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// The rects of an outline with groups in its last row: three rows, the gaps between them and the wide last row, in one piece.
func TestUnionRowsCrossedByInnerGroups(t *testing.T) {
	rows := []Rect{{-24, 272, 1204, 112}, {104, 384, 1076, 24}, {104, 408, 1204, 112}, {104, 520, 1204, 48}, {24, 568, 1364, 112}}
	loops := Union(rows)
	if len(loops) != 1 {
		t.Fatalf("loops = %v", loops)
	}
	lowest, left := 0.0, 0.0
	for _, p := range loops[0] {
		lowest, left = max(lowest, p[1]), min(left, p[0])
	}
	if lowest != 680 || left != -24 {
		t.Errorf("bottom %v left %v, want 680 and -24", lowest, left)
	}
	if PolygonArea(loops[0]) <= 0 {
		t.Errorf("not clockwise")
	}
}

// The same string src/panel/outlinePath.test.ts expects: the panel and the image round a polygon alike.
func TestRoundedPath(t *testing.T) {
	box := []Point{{0, 0}, {100, 0}, {100, 50}, {0, 50}}
	want := "M0 10A10 10 0 0 1 10 0L90 0A10 10 0 0 1 100 10L100 40A10 10 0 0 1 90 50L10 50A10 10 0 0 1 0 40Z"
	if got := RoundedPath(box, CornerRadius); got != want {
		t.Errorf("path = %s, want %s", got, want)
	}
	if got := RoundedPath([]Point{{0, 0}, {6, 0}, {6, 100}, {0, 100}}, CornerRadius); got[:14] != "M0 3A3 3 0 0 1" {
		t.Errorf("a short side rounds by half: %s", got)
	}
	if RoundedPath(nil, CornerRadius) != "" {
		t.Error("no polygon, no path")
	}
}

func TestPolygonIsTheLargestPiece(t *testing.T) {
	got := Polygon([]Rect{{0, 0, 5, 5}, {20, 0, 10, 10}})
	if want := []Point{{20, 0}, {30, 0}, {30, 10}, {20, 10}}; !slices.Equal(got, want) {
		t.Errorf("polygon = %v, want %v", got, want)
	}
}
