package myinkgo

import (
	"math"
	"slices"
	"testing"
)

// Independent Liang-Barsky intersection against a radius-expanded rectangle
// supplies conservative constant-radius segment candidates for these fixtures.
func independentSegmentBox(a, b Vec, r Rect) bool {
	lo, hi := 0.0, 1.0
	delta := b.Sub(a)
	for _, axis := range [][4]float64{{a.X, delta.X, r.Min.X, r.Max.X}, {a.Y, delta.Y, r.Min.Y, r.Max.Y}} {
		origin, direction, lower, upper := axis[0], axis[1], axis[2], axis[3]
		if direction == 0 {
			if origin < lower || origin > upper {
				return false
			}
			continue
		}
		p, q := (lower-origin)/direction, (upper-origin)/direction
		if p > q {
			p, q = q, p
		}
		lo, hi = math.Max(lo, p), math.Min(hi, q)
		if lo > hi {
			return false
		}
	}
	return true
}
func independentInkCandidate(s *Stroke, r Rect) bool {
	for i, p := range s.points {
		previous := p
		if i > 0 {
			previous = s.points[i-1]
		}
		if independentSegmentBox(previous.Position, p.Position, r.Expand(max(previous.Radius, p.Radius))) {
			return true
		}
	}
	return false
}

func TestIndexSparseDiagonalAndNegativeCoordinates(t *testing.T) {
	diagonal := testStroke(t, 1, testPoint(-128000, -128000, 2, 0), testPoint(128000, 128000, 2, 1))
	negative := testStroke(t, 2, testPoint(-257, -257, 2, 0))
	d := testDocument(t, diagonal, negative)
	if len(d.index.overflow) != 0 {
		t.Fatal("ordinary diagonal put in overflow")
	}
	footprint := len(d.index.footprints[1])
	if footprint > 20000 || footprint < 1000 {
		t.Fatalf("diagonal did not use sparse segment coverage: %d cells", footprint)
	}
	if CellAt(Vec{-1, -256.1}, 256) != (Cell{-1, -2}) {
		t.Fatal("negative coordinates truncated instead of floored")
	}
	for _, center := range []Vec{{-257, -257}, {-100000, -100000}, {0, 0}, {127999, 127999}} {
		region := Rectangle(center.Sub(Vec{1, 1}), center.Add(Vec{1, 1}))
		got := d.Query(region)
		present := make(map[StrokeID]bool)
		for _, s := range got {
			present[s.id] = true
			if !s.bounds.Intersects(region) {
				t.Fatal("bbox false positive")
			}
		}
		for _, s := range d.strokes {
			if independentInkCandidate(s, region) && !present[s.id] {
				t.Fatalf("missed stroke %d at %v", s.id, center)
			}
		}
	}
	if _, err := d.Remove([]StrokeID{1}); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.index.footprints[1]; ok {
		t.Fatal("removed footprint retained")
	}
	for _, bucket := range d.index.cells {
		if bucket[1] != nil {
			t.Fatal("removed stroke left in cell")
		}
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := documentIDs(d.Query(Rectangle(Vec{-1, -1}, Vec{1, 1}))); !slices.Equal(got, []StrokeID{1}) {
		t.Fatalf("undo index %v", got)
	}
}

func TestIndexDedupOrderFilterAndOverflow(t *testing.T) {
	long := testStroke(t, 30, testPoint(-2e9, -2e9, 2, 0), testPoint(2e9, 2e9, 2, 1))
	ordinary := testStroke(t, 10, testPoint(-20, 0, 3, 0), testPoint(20, 0, 3, 1))
	wide := testStroke(t, 20, testPoint(0, 0, 5000, 0))
	nearby := testStroke(t, 40, testPoint(100, 100, 1, 0))
	d := testDocument(t, long, ordinary, wide, nearby)
	if len(d.index.overflow) != 2 {
		t.Fatalf("overflow count %d", len(d.index.overflow))
	}
	region := Rectangle(Vec{-2, -2}, Vec{2, 2})
	if got := documentIDs(d.Query(region)); !slices.Equal(got, []StrokeID{30, 10, 20}) {
		t.Fatalf("query order/dedup/filter %v", got)
	}
	if got := d.Query(Rectangle(Vec{200, -200}, Vec{210, -190})); len(got) != 2 {
		t.Fatalf("bbox filter did not retain both overflowing candidates: %v", documentIDs(got))
	}
	huge := Rectangle(Vec{-1e30, -1e30}, Vec{1e30, 1e30})
	if got := documentIDs(d.Query(huge)); !slices.Equal(got, []StrokeID{30, 10, 20, 40}) {
		t.Fatalf("safe huge query %v", got)
	}
	if len(d.Query(EmptyRect())) != 0 || len(d.Query(Rect{Min: Vec{math.NaN(), 0}, Max: Vec{1, 1}})) != 0 {
		t.Fatal("invalid query accepted")
	}
	if _, err := d.Remove([]StrokeID{30, 20}); err != nil {
		t.Fatal(err)
	}
	if len(d.index.overflow) != 0 {
		t.Fatal("removed overflow retained")
	}
}

func TestIndexIndependentCandidateSupersetAndEdits(t *testing.T) {
	var strokes []*Stroke
	for i := range 24 {
		x, y := float64((i*177)%2200-1100), float64((i*281)%1800-900)
		strokes = append(strokes, testStroke(t, StrokeID(i+1), testPoint(x, y, float64(i%7+1), 0), testPoint(x+float64(i*31-200), y+float64(i*17-150), float64(i%7+1), 1)))
	}
	d := testDocument(t, strokes...)
	for y := -1000.0; y <= 1000; y += 173 {
		for x := -1200.0; x <= 1200; x += 197 {
			r := Rectangle(Vec{x, y}, Vec{x + 60, y + 40})
			got := d.Query(r)
			present := make(map[StrokeID]bool)
			last := -1
			for _, s := range got {
				if present[s.id] || d.order[s.id] <= last || !s.bounds.Intersects(r) {
					t.Fatal("query duplicate/order/bounds violation")
				}
				present[s.id] = true
				last = d.order[s.id]
			}
			for _, s := range strokes {
				if independentInkCandidate(s, r) && !present[s.id] {
					t.Fatalf("independent candidate %d absent for %v", s.id, r)
				}
			}
		}
	}
	moved := testStroke(t, 1, testPoint(20000, 20000, 4, 0))
	tx, _ := d.Begin()
	if err := tx.Replace(1, []*Stroke{moved}); err != nil {
		t.Fatal(err)
	}
	r := Rectangle(Vec{19999, 19999}, Vec{20001, 20001})
	if got := documentIDs(d.ViewQuery(r)); !slices.Equal(got, []StrokeID{1}) {
		t.Fatal("moved preview not queryable")
	}
	tx.Cancel()
	if len(d.ViewQuery(r)) != 0 {
		t.Fatal("cancelled preview indexed")
	}
	tx, _ = d.Begin()
	if err := tx.Replace(1, []*Stroke{moved}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := documentIDs(d.Query(r)); !slices.Equal(got, []StrokeID{1}) {
		t.Fatal("committed move not indexed")
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if len(d.Query(r)) != 0 {
		t.Fatal("undo left moved geometry indexed")
	}
}
