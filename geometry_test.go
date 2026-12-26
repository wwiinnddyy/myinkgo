package myinkgo

import (
	"math"
	"testing"
)

func testPoint(x, y, r, t float64) Point {
	return Point{Sample: Sample{Position: Vec{x, y}, Time: t, Pressure: .5, PressureKnown: true}, Radius: r}
}
func testStroke(t *testing.T, id StrokeID, pts ...Point) *Stroke {
	t.Helper()
	s, e := NewStroke(id, PaintGroupID(id), DefaultPen(), pts, nil)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func polygonContains(v []Vec, p Vec) bool {
	inside := false
	j := len(v) - 1
	for i := range v {
		a, b := v[i], v[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
		j = i
	}
	return inside
}
func TestGeometryUnionAndClipping(t *testing.T) {
	cases := []struct {
		name            string
		pts             []Point
		inside, outside []Vec
	}{
		{"dot", []Point{testPoint(0, 0, 3, 0)}, []Vec{{0, 0}, {2, 0}}, []Vec{{4, 0}}},
		{"taper", []Point{testPoint(0, 0, 1, 0), testPoint(10, 0, 3, 1)}, []Vec{{5, 0}, {10, 2.5}, {4, 1.5}}, []Vec{{0, 2}, {5, 4}}},
		{"contained", []Point{testPoint(0, 0, 5, 0), testPoint(1, 0, 1, 1)}, []Vec{{-4, 0}, {4, 0}}, []Vec{{6, 0}}},
		{"coincident", []Point{testPoint(0, 0, 1, 0), testPoint(0, 0, 4, 1)}, []Vec{{3, 0}}, []Vec{{5, 0}}},
		{"crossing", []Point{testPoint(-8, -8, 1, 0), testPoint(8, 8, 1, 1), testPoint(-8, 8, 1, 2), testPoint(8, -8, 1, 3)}, []Vec{{0, 0}, {0, 8}}, []Vec{{0, -7}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var g Geometry
			clip := Rectangle(Vec{-20, -20}, Vec{20, 20})
			covered := func(p Vec) bool {
				yes := false
				g.Contours(tc.pts, clip, .005, func(poly []Vec) {
					area := 0.0
					for i, a := range poly {
						b := poly[(i+1)%len(poly)]
						area += a.X*b.Y - a.Y*b.X
						if !clip.Expand(1e-8).Contains(a) {
							t.Fatalf("not clipped: %v", a)
						}
					}
					if area <= 0 {
						t.Fatal("inconsistent winding")
					}
					yes = yes || polygonContains(poly, p)
				})
				return yes
			}
			for _, p := range tc.inside {
				if !covered(p) {
					t.Errorf("missing %v", p)
				}
			}
			for _, p := range tc.outside {
				if covered(p) {
					t.Errorf("extra %v", p)
				}
			}
		})
	}
	// Huge offscreen circles must compile only their visible intersection.
	var g Geometry
	clip := Rectangle(Vec{-2, -2}, Vec{2, 2})
	count := 0
	g.Contours([]Point{testPoint(100, 100, 1000, 0)}, clip, .01, func(v []Vec) {
		count += len(v)
		if !polygonContains(v, Vec{0, 0}) {
			t.Fatal("lost enclosing disc")
		}
	})
	if count != 4 {
		t.Fatalf("enclosing circle compiled %d vertices", count)
	}
}
func TestOwnershipSpansAndPaintGroups(t *testing.T) {
	pts := []Point{testPoint(-3, 2, 1, 0)}
	s, e := NewStroke(1, 1, DefaultPen(), pts, nil)
	if e != nil {
		t.Fatal(e)
	}
	pts[0].Radius = 99
	if s.PointAt(0).Radius != 1 {
		t.Fatal("caller mutated stroke")
	}
	arr := []*Stroke{s}
	snapshot, e := NewSnapshot(arr)
	if e != nil {
		t.Fatal(e)
	}
	arr[0] = nil
	if snapshot.StrokeAt(0) != s {
		t.Fatal("caller mutated snapshot")
	}
	many := make([]Point, 131)
	for i := range many {
		many[i] = testPoint(float64(i), 0, 2, float64(i))
	}
	long := testStroke(t, 2, many...)
	n := 0
	last := 0
	for span := range long.Spans() {
		if span.Last-span.First > 64 || span.First != last {
			t.Fatal(span)
		}
		last = span.Last
		n++
	}
	if n != 3 || last != 130 {
		t.Fatal(n, last)
	}
	b := DefaultHighlighter()
	a, _ := NewStroke(3, 7, b, []Point{testPoint(0, 0, 2, 0)}, nil)
	c, _ := NewStroke(4, 7, b, []Point{testPoint(10, 0, 2, 0)}, nil)
	if _, e := NewSnapshot([]*Stroke{a, c}); e != nil {
		t.Fatal(e)
	}
	if _, e := NewSnapshot([]*Stroke{a, s, c}); e == nil {
		t.Fatal("accepted interleaved paint group")
	}
	for _, p := range []Point{testPoint(math.NaN(), 0, 1, 0), testPoint(0, 0, -1, 0), testPoint(0, 0, 1, -1)} {
		if _, e := NewStroke(5, 5, DefaultPen(), []Point{p}, nil); e == nil {
			t.Fatal("invalid point accepted")
		}
	}
}
func TestSparseDiagonalCells(t *testing.T) {
	seen := map[Cell]bool{}
	if !VisitSegmentCells(testPoint(-1000, -1000, 2, 0), testPoint(1000, 1000, 2, 1), 16, func(c Cell) { seen[c] = true }) {
		t.Fatal("unexpected overflow")
	}
	if len(seen) > 1500 {
		t.Fatalf("diagonal expanded to rectangle: %d", len(seen))
	}
	for i := -1000; i <= 1000; i += 7 {
		if !seen[CellAt(Vec{float64(i), float64(i)}, 16)] {
			t.Fatal("missing diagonal")
		}
	}
	if CellAt(Vec{-1, -1}, 16) != (Cell{-1, -1}) {
		t.Fatal("negative coordinates truncated")
	}
}

func TestGeometryInteriorDiscFastPath(t *testing.T) {
	var g Geometry
	clip := Rectangle(Vec{-100, -100}, Vec{100, 100})
	// Check both small discs and large fine-tolerance discs (>64 vertices, hitting Sincos resync).
	for _, tc := range []struct {
		r, tol float64
	}{
		{3, 0.2},
		{20, 0.05},
		{50, 0.001},
	} {
		polys := 0
		g.Contours([]Point{testPoint(5, -7, tc.r, 0)}, clip, tc.tol, func(poly []Vec) {
			polys++
			if len(poly) < 4 {
				t.Fatalf("r=%g tol=%g: too few vertices %d", tc.r, tc.tol, len(poly))
			}
			area := 0.0
			for i, a := range poly {
				b := poly[(i+1)%len(poly)]
				area += a.X*b.Y - a.Y*b.X
				dist := a.Sub(Vec{5, -7}).Length()
				if math.Abs(dist-tc.r) > 1e-9 {
					t.Fatalf("r=%g tol=%g: vertex %d drift %.3e", tc.r, tc.tol, i, dist-tc.r)
				}
			}
			if area <= 0 {
				t.Fatalf("r=%g tol=%g: non-positive winding area %g", tc.r, tc.tol, area)
			}
		})
		if polys != 1 {
			t.Fatalf("r=%g tol=%g: got %d polygons, want 1", tc.r, tc.tol, polys)
		}
	}
}
