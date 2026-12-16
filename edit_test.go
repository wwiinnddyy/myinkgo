package myinkgo

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"
)

func editIDs(start StrokeID) func() (StrokeID, error) {
	return func() (StrokeID, error) {
		start++
		return start, nil
	}
}

func editClose(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9*max(1, math.Abs(want)) {
		t.Fatalf("got %.15g, want %.15g", got, want)
	}
}

func TestEraseCrossingSweepAndCutAttributes(t *testing.T) {
	a, b := testPoint(-10, 0, 1, 0), testPoint(10, 0, 1, 100)
	a.Pressure, b.Pressure = 0, 1
	a.TiltX, b.TiltX = -30, 30
	a.TiltY, b.TiltY = 10, 20
	a.Twist, b.Twist = 359, 1
	brush := DefaultHighlighter()
	s, err := NewStroke(1, 1, brush, []Point{a, b}, []Sample{a.Sample, b.Sample})
	if err != nil {
		t.Fatal(err)
	}
	e := Eraser{From: Vec{0, -20}, To: Vec{0, 20}, Radius: 1, Mode: ErasePartial}
	out, err := EraseStroke(s, e, editIDs(10))
	if err != nil || len(out) != 2 {
		t.Fatalf("crossing endpoints outside: %v, %v", out, err)
	}
	left, right := out[0].PointAt(1), out[1].PointAt(0)
	editClose(t, left.Position.X, -2)
	editClose(t, right.Position.X, 2)
	editClose(t, left.Time, 40)
	editClose(t, right.Time, 60)
	editClose(t, left.Pressure, .4)
	editClose(t, right.Pressure, .6)
	editClose(t, left.TiltX, -6)
	editClose(t, right.TiltY, 16)
	editClose(t, left.Twist, 359.8)
	editClose(t, right.Twist, .2)
	for _, f := range out {
		if f.PaintGroup() != s.PaintGroup() || f.Brush() != brush || f.RawCount() != 0 || f.ID() == s.ID() {
			t.Fatal("fragment lost coat/style identity or fabricated provenance")
		}
		editClose(t, f.PointAt(0).Radius, 1)
		again, err := EraseStroke(f, e, nil)
		if err != nil || len(again) != 1 || again[0] != f {
			t.Fatalf("repeated sweep changed retained fragment: %v", err)
		}
	}
	if s.PointAt(0) != a || s.PointAt(1) != b || s.RawCount() != 2 {
		t.Fatal("erase mutated original")
	}
	// One fast drag must hit every crossed stroke, not only its endpoints.
	for i := range 5 {
		line := testStroke(t, StrokeID(20+i), testPoint(float64(i*10), -3, .5, 0), testPoint(float64(i*10), 3, .5, 1))
		whole, err := EraseStroke(line, Eraser{From: Vec{-5, 0}, To: Vec{45, 0}, Radius: .25}, nil)
		if err != nil || len(whole) != 0 {
			t.Fatalf("fast sweep missed stroke %d: %v", i, err)
		}
	}
}

func TestEraseDotsTangenciesAndRemnants(t *testing.T) {
	line := testStroke(t, 1, testPoint(-10, 0, 1, 0), testPoint(0, 0, 1, 1), testPoint(10, 0, 1, 2))
	cases := []struct {
		name           string
		e              Eraser
		whole, partial int
		unchanged      bool
	}{
		{"miss", Eraser{From: Vec{0, 4}, To: Vec{0, 4}, Radius: 1}, 1, 1, true},
		{"click", Eraser{From: Vec{0, 0}, To: Vec{0, 0}, Radius: 1}, 0, 2, false},
		{"tangent", Eraser{From: Vec{0, 2}, To: Vec{0, 2}, Radius: 1}, 0, 1, true},
		{"full", Eraser{From: Vec{-20, 0}, To: Vec{20, 0}, Radius: 1}, 0, 0, false},
		{"end tangent", Eraser{From: Vec{12, 0}, To: Vec{12, 0}, Radius: 1}, 0, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []EraseMode{EraseWhole, ErasePartial} {
				e := tc.e
				e.Mode = mode
				got, err := EraseStroke(line, e, editIDs(100))
				want := tc.whole
				if mode == ErasePartial {
					want = tc.partial
				}
				if err != nil || len(got) != want {
					t.Fatalf("mode %d: got %d fragments, want %d: %v", mode, len(got), want, err)
				}
				if tc.unchanged && len(got) == 1 && got[0] != line {
					t.Fatal("no-op allocated replacement")
				}
			}
		})
	}
	for _, radius := range []float64{0, 2} {
		dot := testStroke(t, 2, testPoint(0, 0, radius, 0))
		for _, mode := range []EraseMode{EraseWhole, ErasePartial} {
			got, err := EraseStroke(dot, Eraser{From: Vec{radius + 1, 0}, To: Vec{radius + 1, 0}, Radius: 1, Mode: mode}, nil)
			if err != nil || len(got) != 0 {
				t.Fatalf("dot tangency mode %d: %v", mode, err)
			}
		}
	}
	// Keep a genuine two-point remnant and do not retip its cut.
	out, err := EraseStroke(line, Eraser{From: Vec{-10, 0}, To: Vec{0, 0}, Radius: 1, Mode: ErasePartial}, editIDs(100))
	if err != nil || len(out) != 1 || out[0].PointCount() != 2 {
		t.Fatalf("two-point remnant: %v", err)
	}
	editClose(t, out[0].PointAt(0).Position.X, 2)
	editClose(t, out[0].PointAt(0).Radius, 1)
}

func TestEraseVariableRadiusAndContainedDiscs(t *testing.T) {
	s := testStroke(t, 1, testPoint(0, 0, 0, 0), testPoint(10, 0, 5, 10))
	out, err := EraseStroke(s, Eraser{From: Vec{5, 0}, To: Vec{5, 0}, Mode: ErasePartial}, editIDs(10))
	if err != nil || len(out) != 1 {
		t.Fatalf("variable radius cut: %v", err)
	}
	// |10t-5| <= 5t starts at t=1/3 and reaches the last disc.
	p := out[0].PointAt(out[0].PointCount() - 1)
	editClose(t, p.Position.X, 10.0/3)
	editClose(t, p.Radius, 5.0/3)
	editClose(t, p.Time, 10.0/3)
	contained := testStroke(t, 2, testPoint(0, 0, 5, 0), testPoint(1, 0, 1, 1))
	coincident := testStroke(t, 3, testPoint(0, 0, 1, 0), testPoint(0, 0, 5, 1))
	for _, stroke := range []*Stroke{contained, coincident} {
		hit, err := HitStroke(stroke, Vec{-4.5, 0}, 0)
		if err != nil || !hit {
			t.Fatalf("containing/coincident disc lost: %v", err)
		}
	}
	// The closest centerline parameter is not the closest ink parameter.
	hit, err := HitStroke(s, Vec{5, 2.8}, 0)
	if err != nil || !hit {
		t.Fatalf("tapered flank missed: %v", err)
	}
}

func TestEraseCoincidentPressureAndLargeFiniteGeometry(t *testing.T) {
	// A stationary pressure change still has a path-parameter interval. Its
	// surviving fragment retains interpolated radius rather than a retipped nib.
	s := testStroke(t, 1, testPoint(0, 0, 1, 0), testPoint(0, 0, 5, 10))
	e := Eraser{From: Vec{4, 0}, To: Vec{4, 0}, Mode: ErasePartial}
	out, err := EraseStroke(s, e, editIDs(10))
	if err != nil || len(out) != 1 {
		t.Fatalf("coincident varying-radius fragment: %v", err)
	}
	last := out[0].PointAt(out[0].PointCount() - 1)
	editClose(t, last.Radius, 4)
	editClose(t, last.Time, 7.5)
	again, err := EraseStroke(out[0], e, nil)
	if err != nil || len(again) != 1 || again[0] != out[0] {
		t.Fatal("repeated coincident-disc erase changed survivor")
	}
	// Both position subtraction and the unnormalized sum of radii overflow,
	// but their normalized geometric inequality is exactly a tangent.
	huge := testStroke(t, 2, testPoint(math.MaxFloat64, 0, math.MaxFloat64, 0))
	hit, err := StrokeIntersectsEraser(huge, Eraser{From: Vec{-math.MaxFloat64, 0}, To: Vec{-math.MaxFloat64, 0}, Radius: math.MaxFloat64})
	if err != nil || !hit {
		t.Fatalf("large finite tangent lost: %v", err)
	}
	line := testStroke(t, 3, testPoint(-1e200, -1e200, 1e190, 0), testPoint(1e200, 1e200, 1e190, 1))
	hit, err = StrokeIntersectsEraser(line, Eraser{From: Vec{-1e200, 1e200}, To: Vec{1e200, -1e200}, Radius: 1e190})
	if err != nil || !hit {
		t.Fatalf("squared-overflow crossing lost: %v", err)
	}
	zeroWidth := testStroke(t, 4, testPoint(1, 2, 0, 0), testPoint(4, 6, 0, 1))
	hit, err = StrokeIntersectsEraser(zeroWidth, Eraser{From: Vec{1, 2}, To: Vec{4, 6}})
	if err != nil || !hit {
		t.Fatalf("collinear zero-width crossing lost: %v", err)
	}
}

func TestEraseAgainstIndependentSampleOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(9417, 6021))
	for trial := range 80 {
		vec := func() Vec { return Vec{rng.Float64()*20 - 10, rng.Float64()*20 - 10} }
		a, b := testPoint(0, 0, rng.Float64()*3, 0), testPoint(0, 0, rng.Float64()*3, 1)
		a.Position, b.Position = vec(), vec()
		e := Eraser{From: vec(), To: vec(), Radius: rng.Float64() * 2, Mode: ErasePartial}
		if trial%5 == 0 {
			e.To = e.From
		}
		s := testStroke(t, 1, a, b)
		out, err := EraseStroke(s, e, editIDs(20))
		if err != nil {
			t.Fatal(err)
		}
		for j := range 257 {
			u := float64(j) / 256
			p := a.Position.Mul(1 - u).Add(b.Position.Mul(u))
			// Independent closest-point distance, not the analytic solver.
			q := e.To.Sub(e.From)
			v := 0.0
			if q.Dot(q) != 0 {
				v = math.Max(0, math.Min(1, p.Sub(e.From).Dot(q)/q.Dot(q)))
			}
			distance := p.Sub(e.From.Add(q.Mul(v))).Length()
			radius := a.Radius*(1-u) + b.Radius*u + e.Radius
			if math.Abs(distance-radius) < 1e-7 {
				continue // Closed cut endpoints deliberately survive as fragment caps.
			}
			kept := false
			for _, f := range out {
				kept = kept || (u >= f.PointAt(0).Time && u <= f.PointAt(f.PointCount()-1).Time)
			}
			if kept != (distance > radius) {
				t.Fatalf("trial %d parameter %g: kept=%v distance=%g radius=%g", trial, u, kept, distance, radius)
			}
		}
	}
}

func TestEraseValidationAndIDFailureAtomicity(t *testing.T) {
	s := testStroke(t, 1, testPoint(-10, 0, 1, 0), testPoint(10, 0, 1, 1))
	valid := Eraser{From: Vec{}, To: Vec{}, Radius: 1, Mode: ErasePartial}
	calls := 0
	failure := errors.New("allocator exhausted")
	next := func() (StrokeID, error) {
		calls++
		if calls == 2 {
			return 0, failure
		}
		return 20, nil
	}
	out, err := EraseStroke(s, valid, next)
	if !errors.Is(err, failure) || out != nil || s.PointCount() != 2 {
		t.Fatal("allocator failure exposed partial result or mutated original")
	}
	for _, e := range []Eraser{
		{From: Vec{math.NaN(), 0}}, {To: Vec{0, math.Inf(1)}}, {Radius: -1}, {Radius: math.Inf(1)}, {Mode: 9},
	} {
		calls = 0
		out, err := EraseStroke(s, e, next)
		if err == nil || out != nil || calls != 0 {
			t.Fatal("invalid eraser consumed IDs or exposed a result")
		}
		if _, err := StrokeIntersectsEraser(s, e); err == nil {
			t.Fatal("intersection accepted invalid eraser")
		}
	}
	for _, id := range []StrokeID{0, 1, StrokeID(math.MaxUint64), 20} {
		out, err := EraseStroke(s, valid, func() (StrokeID, error) { return id, nil })
		if err == nil || out != nil {
			t.Fatalf("accepted invalid/duplicate allocator ID %d", id)
		}
	}
	if _, err := EraseStroke(nil, valid, next); err == nil {
		t.Fatal("accepted nil stroke")
	}
	if _, err := EraseStroke(s, valid, nil); err == nil {
		t.Fatal("accepted missing allocator for surviving fragments")
	}
}

func TestTransformStrokeGeometryAndProvenance(t *testing.T) {
	a, b := testPoint(2, 1, 1, 0), testPoint(4, 1, 2, 10)
	a.TiltX, a.TiltY, a.Twist, a.Pressure = 20, -10, 359, .3
	s, err := NewStroke(7, 3, DefaultPen(), []Point{a, b}, []Sample{a.Sample, b.Sample})
	if err != nil {
		t.Fatal(err)
	}
	x := Transform{Pivot: Vec{1, 1}, Translation: Vec{5, -2}, Scale: 2, Rotation: math.Pi / 2}
	got, err := TransformStroke(s, x)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID() != 7 || got.PaintGroup() != 3 || got.Revision() == s.Revision() || got.Brush().Width != s.Brush().Width*2 {
		t.Fatal("transform lost identity/style or reused geometry revision")
	}
	p := got.PointAt(0)
	editClose(t, p.Position.X, 6)
	editClose(t, p.Position.Y, 1)
	editClose(t, got.PointAt(1).Position.Y, 5)
	editClose(t, p.Radius, 2)
	want := a.Sample
	want.Position = p.Position
	if p.Sample != want || got.raw[0] != want || got.RawCount() != 2 {
		t.Fatal("transform changed device attributes or lost raw correspondence")
	}
	if s.PointAt(0) != a {
		t.Fatal("transform mutated original")
	}
	noop, err := TransformStroke(s, IdentityTransform())
	if err != nil || noop != s {
		t.Fatal("identity transform replaced stroke")
	}
	// Erasing and hit testing consume transformed radii and positions.
	hit, err := HitStroke(got, Vec{6, 3}, 0)
	if err != nil || !hit {
		t.Fatal("transformed geometry was not hittable")
	}
	removed, err := EraseStroke(got, Eraser{From: Vec{6, -20}, To: Vec{6, 20}}, nil)
	if err != nil || len(removed) != 0 {
		t.Fatal("transformed stroke was not erasable")
	}
	for _, transform := range []Transform{
		{}, {Scale: -1}, {Scale: math.NaN()}, {Scale: 1, Rotation: math.Inf(1)},
		{Scale: 1, Pivot: Vec{math.NaN(), 0}}, {Scale: 1, Translation: Vec{0, math.Inf(1)}},
		{Scale: math.MaxFloat64},
	} {
		if result, err := TransformStroke(s, transform); err == nil || result != nil {
			t.Fatal("invalid or overflowing transform exposed output")
		}
	}
}
