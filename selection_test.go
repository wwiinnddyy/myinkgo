package myinkgo

import (
	"math"
	"slices"
	"testing"
)

func selectionIDs(t *testing.T, got []StrokeID, err error, want ...StrokeID) {
	t.Helper()
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("selection got %v (%v), want %v", got, err, want)
	}
}

func TestRectangleCrossingRejectsBoundingBoxFalsePositive(t *testing.T) {
	diagonal := testStroke(t, 3, testPoint(-10, -10, .2, 0), testPoint(10, 10, .2, 1))
	crossing := testStroke(t, 1, testPoint(-20, 6, .2, 0), testPoint(20, 6, .2, 1))
	contained := testStroke(t, 2, testPoint(-6, 6, .3, 0))
	touch := testStroke(t, 4, testPoint(-4, 6, 1, 0))
	outside := testStroke(t, 5, testPoint(-3.9, 6, 1, 0))
	region := Rectangle(Vec{-8, 5}, Vec{-5, 8})
	got, err := SelectRectangle([]*Stroke{diagonal, crossing, contained, touch, outside}, region)
	selectionIDs(t, got, err, 1, 2, 4)
	// A region completely enclosed by a wide disc still crosses visible ink.
	wide := testStroke(t, 6, testPoint(0, 0, 20, 0))
	got, err = SelectRectangle([]*Stroke{wide}, Rectangle(Vec{4, 4}, Vec{5, 5}))
	selectionIDs(t, got, err, 6)
	// Paint order is input order, not ID order.
	got, err = SelectRectangle([]*Stroke{touch, contained, crossing}, region)
	selectionIDs(t, got, err, 4, 2, 1)
}

func TestLassoCrossingContainmentEdgesAndEvenOdd(t *testing.T) {
	triangle := []Vec{{0, 0}, {10, 0}, {0, 10}}
	inside := testStroke(t, 1, testPoint(2, 2, .1, 0))
	bboxOnly := testStroke(t, 2, testPoint(8, 8, .1, 0))
	crossing := testStroke(t, 3, testPoint(-5, 5, .1, 0), testPoint(15, 5, .1, 1))
	edge := testStroke(t, 4, testPoint(5, -1, 1, 0))
	got, err := SelectLasso([]*Stroke{inside, bboxOnly, crossing, edge}, triangle)
	selectionIDs(t, got, err, 1, 3, 4)
	bowtie := []Vec{{-4, -4}, {4, 4}, {-4, 4}, {4, -4}}
	top := testStroke(t, 5, testPoint(0, 3, .1, 0))
	bottom := testStroke(t, 6, testPoint(0, -3, .1, 0))
	side := testStroke(t, 7, testPoint(3, 0, .1, 0))
	center := testStroke(t, 8, testPoint(0, 0, 0, 0))
	got, err = SelectLasso([]*Stroke{top, bottom, side, center}, bowtie)
	selectionIDs(t, got, err, 5, 6, 8)
	// Traversing the same loop twice cancels its interior under even-odd fill;
	// nonzero winding would incorrectly select the central dot.
	doubleLoop := []Vec{{-4, -4}, {4, -4}, {4, 4}, {-4, 4}, {-4, -4}, {4, -4}, {4, 4}, {-4, 4}}
	got, err = SelectLasso([]*Stroke{center}, doubleLoop)
	selectionIDs(t, got, err)
	// An explicitly repeated closing vertex is harmless.
	triangle = append(triangle, triangle[0])
	got, err = SelectLasso([]*Stroke{inside, bboxOnly}, triangle)
	selectionIDs(t, got, err, 1)
}

func TestDegenerateSelectionUsesTopmostHit(t *testing.T) {
	bottom := testStroke(t, 9, testPoint(-3, 0, 1, 0), testPoint(3, 0, 1, 1))
	top := testStroke(t, 2, testPoint(0, 0, 2, 0))
	strokes := []*Stroke{bottom, top}
	for _, region := range []Rect{
		Rectangle(Vec{}, Vec{}), Rectangle(Vec{-2, 0}, Vec{2, 0}), Rectangle(Vec{0, -1}, Vec{0, 1}),
	} {
		got, err := SelectRectangle(strokes, region)
		selectionIDs(t, got, err, 2)
	}
	for _, polygon := range [][]Vec{
		{{0, 0}}, {{-2, 0}, {2, 0}}, {{-2, 0}, {0, 0}, {2, 0}, {0, 0}}, {{0, 0}, {0, 0}, {0, 0}},
	} {
		got, err := SelectLasso(strokes, polygon)
		selectionIDs(t, got, err, 2)
	}
	got, err := SelectLasso(strokes, nil)
	selectionIDs(t, got, err)
	got, err = SelectRectangle(strokes, Rectangle(Vec{30, 30}, Vec{30, 30}))
	selectionIDs(t, got, err)
}

func TestSelectionAfterMoveScaleRotate(t *testing.T) {
	s := testStroke(t, 1, testPoint(0, 0, .5, 0), testPoint(10, 0, .5, 1))
	transformed, err := TransformStroke(s, Transform{Translation: Vec{20, 30}, Scale: 2, Rotation: math.Pi / 2})
	if err != nil {
		t.Fatal(err)
	}
	region := Rectangle(Vec{19.5, 39}, Vec{20.5, 41})
	got, err := SelectRectangle([]*Stroke{transformed}, region)
	selectionIDs(t, got, err, 1)
	got, err = SelectLasso([]*Stroke{transformed}, []Vec{{19, 39}, {21, 39}, {21, 41}, {19, 41}})
	selectionIDs(t, got, err, 1)
	got, err = SelectRectangle([]*Stroke{s}, region)
	selectionIDs(t, got, err)
	hit, err := HitStroke(transformed, Vec{21.5, 40}, .5)
	if err != nil || !hit {
		t.Fatal("hit tolerance or scaled radius lost")
	}
	hit, err = HitStroke(transformed, Vec{21.6, 40}, .5)
	if err != nil || hit {
		t.Fatal("hit extended outside scaled ink and tolerance")
	}
}

func TestSelectionValidatesAllPublicInput(t *testing.T) {
	s := testStroke(t, 1, testPoint(0, 0, 1, 0))
	for _, region := range []Rect{
		EmptyRect(), {Min: Vec{math.NaN(), 0}, Max: Vec{1, 1}}, {Min: Vec{}, Max: Vec{math.Inf(1), 1}},
	} {
		if got, err := SelectRectangle([]*Stroke{s}, region); err == nil || got != nil {
			t.Fatal("invalid rectangle exposed selection")
		}
	}
	for _, polygon := range [][]Vec{
		{{0, 0}, {1, 0}, {math.NaN(), 1}}, {{math.Inf(1), 0}},
	} {
		if got, err := SelectLasso([]*Stroke{s}, polygon); err == nil || got != nil {
			t.Fatal("invalid lasso exposed selection")
		}
	}
	if got, err := SelectRectangle([]*Stroke{s, nil}, Rectangle(Vec{-1, -1}, Vec{1, 1})); err == nil || got != nil {
		t.Fatal("partially selected invalid stroke list")
	}
	if got, err := SelectLasso([]*Stroke{nil}, nil); err == nil || got != nil {
		t.Fatal("accepted nil stroke in empty lasso")
	}
	for _, input := range []struct {
		stroke    *Stroke
		p         Vec
		tolerance float64
	}{
		{nil, Vec{}, 0}, {s, Vec{math.NaN(), 0}, 0}, {s, Vec{}, -1}, {s, Vec{}, math.Inf(1)},
	} {
		if hit, err := HitStroke(input.stroke, input.p, input.tolerance); err == nil || hit {
			t.Fatal("accepted invalid hit test")
		}
	}
}
