package myinkgo

import (
	"math"
	"slices"
	"testing"
)

func modelTestBuilder(t *testing.T, brush Brush, options ModelOptions) *StrokeBuilder {
	t.Helper()
	b, err := NewStrokeBuilder(brush, options)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func modelTestSample(x, y, time, pressure float64) Sample {
	return Sample{Position: Vec{x, y}, Time: time, Pressure: pressure, PressureKnown: true}
}

func modelTestAdd(t *testing.T, b *StrokeBuilder, samples ...Sample) {
	t.Helper()
	if err := b.AddBatch(samples); err != nil {
		t.Fatal(err)
	}
}

func TestModelBatchEquivalentAndFrozenPrefix(t *testing.T) {
	input := []Sample{
		modelTestSample(0, 0, 1000, .1), modelTestSample(4, 1, 1004, .3),
		modelTestSample(8, -1, 1009, .6), modelTestSample(8, -1, 1009, .9),
		modelTestSample(8, -1, 1013, 1), modelTestSample(13, 10, 1033, .4),
	}
	one := modelTestBuilder(t, DefaultPen(), ModelOptions{RetainRaw: true})
	batch := modelTestBuilder(t, DefaultPen(), ModelOptions{RetainRaw: true})
	for _, s := range input {
		if err := one.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	modelTestAdd(t, batch, input...)
	if !slices.Equal(slices.Collect(one.Points()), slices.Collect(batch.Points())) {
		t.Fatal("batch changed modeled output")
	}
	if one.Work() != batch.Work() {
		t.Fatal("batch changed work")
	}
	prefix := slices.Collect(one.Points())
	prediction := slices.Clone(one.Prediction())
	if !slices.Equal(prefix, slices.Collect(one.Points())) {
		t.Fatal("prediction mutated authoritative prefix")
	}
	if !slices.Equal(prediction, one.Prediction()) {
		t.Fatal("prediction fed back into model")
	}
	modelTestAdd(t, one, modelTestSample(16, 8, 1040, .7))
	for i, p := range prefix {
		if one.PointAt(i) != p {
			t.Fatal("input rewrote stable prefix")
		}
	}
	a, err := batch.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := modelFinishInputs(DefaultPen(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slices.Collect(a.Points()), slices.Collect(b.Points())) {
		t.Fatal("finish depends on batching")
	}
}

func modelFinishInputs(brush Brush, input []Sample) (*Stroke, error) {
	b, err := NewStrokeBuilder(brush, ModelOptions{RetainRaw: true})
	if err != nil {
		return nil, err
	}
	for _, s := range input {
		if err := b.Add(s); err != nil {
			return nil, err
		}
	}
	return b.Finish(2)
}

func TestModelOffRetainsContactAttributes(t *testing.T) {
	brush := DefaultPen()
	brush.Smoothing = SmoothingOff
	b := modelTestBuilder(t, brush, ModelOptions{RetainRaw: true})
	input := []Sample{
		modelTestSample(3, 4, 50, 0), modelTestSample(3, 4, 50, .5),
		modelTestSample(9, 4, 50, 1), modelTestSample(9, 4, 55, .2),
	}
	input[1].TiltX, input[1].TiltY, input[1].Twist = -20, 30, 359
	modelTestAdd(t, b, input...)
	modelTestAdd(t, b, input[len(input)-1])
	if b.PointCount() != len(input) {
		t.Fatal("changed attributes were dropped or identical sample retained")
	}
	for i, s := range input {
		p := b.PointAt(i)
		s.Time -= 50
		if p.Sample != s || p.Radius != brush.Radius(s.Pressure) {
			t.Fatalf("contact %d lost attributes: %+v", i, p)
		}
	}
	last, ok := b.LastSample()
	if !ok || last != input[len(input)-1] {
		t.Fatal("LastSample lost source clock")
	}
	stroke, err := b.Finish(7)
	if err != nil {
		t.Fatal(err)
	}
	if stroke.PaintGroup() != 7 || stroke.RawCount() != len(input) {
		t.Fatal("finish lost provenance or paint group")
	}
	for i, raw := range slices.Collect(stroke.Raw()) {
		want := input[i]
		want.Time -= 50
		if raw != want {
			t.Fatal("raw samples must retain attributes with elapsed time")
		}
	}
}

func TestModelClickStationaryPressureAndHighlighter(t *testing.T) {
	for _, smoothing := range []Smoothing{SmoothingOff, SmoothingNatural} {
		brush := DefaultPen()
		brush.Smoothing = smoothing
		b := modelTestBuilder(t, brush, ModelOptions{})
		s := modelTestSample(6, 8, 70, .5)
		modelTestAdd(t, b, s, s, s)
		stroke, err := b.Finish(1)
		if err != nil {
			t.Fatal(err)
		}
		if stroke.PointCount() != 1 || stroke.PointAt(0).Radius <= 0 {
			t.Fatal("click was not one visible disc")
		}
		modelTestAdd(t, b, modelTestSample(6, 8, 80, 0), modelTestSample(6, 8, 80, 1), modelTestSample(6, 8, 88, .5))
		if b.PointAt(0).Radius != brush.Radius(0) || b.PointAt(1).Radius != brush.Radius(1) || b.PointAt(b.PointCount()-1).Radius != brush.Radius(.5) {
			t.Fatal("stationary/equal-time pressure change was lost")
		}
	}
	b := modelTestBuilder(t, DefaultHighlighter(), ModelOptions{})
	modelTestAdd(t, b, modelTestSample(0, 0, 0, 0), modelTestSample(20, 0, 20, 1))
	for p := range b.Points() {
		if p.Radius != DefaultHighlighter().Width/2 {
			t.Fatal("highlighter pressure tapered the nib")
		}
	}
}

func TestModelMissingPressureAndWorldScale(t *testing.T) {
	brush := DefaultPen()
	brush.Smoothing = SmoothingOff
	b := modelTestBuilder(t, brush, ModelOptions{})
	a := modelTestSample(0, 0, 0, 0)
	a.PressureKnown = false
	z := a
	z.Time, z.Position.X = 240, 240
	modelTestAdd(t, b, a, z)
	want := brush.Width / 2 * (.4 + .6*math.Exp(-10))
	if math.Abs(b.PointAt(1).Radius-want) > 1e-12 {
		t.Fatalf("missing pressure radius %g, want %g", b.PointAt(1).Radius, want)
	}
	if b.PointAt(0).Radius == brush.Radius(0) {
		t.Fatal("missing pressure was treated as known zero")
	}
	brush.MissingPressure = ConstantPressure
	constant := modelTestBuilder(t, brush, ModelOptions{})
	modelTestAdd(t, constant, a, z)
	if constant.PointAt(1).Radius != brush.Width/2 {
		t.Fatal("constant fallback changed width")
	}
	brush = DefaultPen()
	normal := modelTestBuilder(t, brush, ModelOptions{})
	scaledBrush := brush
	scaledBrush.Width *= 2
	scaled := modelTestBuilder(t, scaledBrush, ModelOptions{WorldUnitsPerDIP: 2})
	for i := range 20 {
		s := modelTestSample(float64(i)*3, math.Sin(float64(i)), float64(i)*5, .5)
		s.PressureKnown = false
		modelTestAdd(t, normal, s)
		s.Position = s.Position.Mul(2)
		modelTestAdd(t, scaled, s)
	}
	if normal.PointCount() != scaled.PointCount() {
		t.Fatal("viewport scale changed sampling")
	}
	for i := range normal.PointCount() {
		a, z := normal.PointAt(i), scaled.PointAt(i)
		if z.Position.Sub(a.Position.Mul(2)).Length() > 1e-10 || math.Abs(z.Radius-2*a.Radius) > 1e-10 {
			t.Fatal("model was tuned in world units rather than input DIPs")
		}
	}
}

func TestModelPredictionFinishAndReuse(t *testing.T) {
	b := modelTestBuilder(t, DefaultPen(), ModelOptions{RetainRaw: true})
	modelTestAdd(t, b, modelTestSample(0, 0, 400, .3), modelTestSample(80, 10, 420, .9))
	prefix := slices.Collect(b.Points())
	prediction := slices.Clone(b.Prediction())
	if len(prediction) == 0 || len(prediction) > 24 {
		t.Fatal("missing or unbounded prediction")
	}
	start := prefix[len(prefix)-1].Position
	end := Vec{80, 10}
	prior := 0.0
	for _, p := range prediction {
		distance, fraction := distanceToSegment(p.Position, start, end)
		if p.Validate() != nil || distance > 1e-9 || fraction < prior {
			t.Fatal("prediction extrapolated or moved backwards")
		}
		prior = fraction
	}
	if prediction[len(prediction)-1].Position != end {
		t.Fatal("catch-up did not reach contact")
	}
	stroke, err := b.Finish(10)
	if err != nil {
		t.Fatal(err)
	}
	if b.Stats().LastSteps > 24 {
		t.Fatal("finish exceeded work cap")
	}
	all := slices.Collect(stroke.Points())
	if !slices.Equal(all[len(prefix):], prediction) {
		t.Fatal("wet prediction and finalized catch-up differ")
	}
	last := all[len(all)-1]
	if last.Position != end || last.Time != 20 || last.Pressure != .9 || last.Radius != DefaultPen().Radius(.9) {
		t.Fatal("finish lost endpoint pressure or invented a zero tail")
	}
	modelTestAdd(t, b, modelTestSample(-2, -3, 800, .5))
	if b.PointCount() != 1 || b.PointAt(0).Time != 0 {
		t.Fatal("builder did not reset after finish")
	}
	if !slices.Equal(all, slices.Collect(stroke.Points())) {
		t.Fatal("reuse mutated transferred stroke storage")
	}
	b.Cancel()
	if _, ok := b.LastSample(); ok {
		t.Fatal("cancel retained active source sample")
	}
	if len(b.Prediction()) != 0 || b.PointCount() != 0 {
		t.Fatal("cancel left visible ink")
	}
	modelTestAdd(t, b, modelTestSample(17, 19, 900, 1))
	if b.PointCount() != 1 || b.PointAt(0).Position != (Vec{17, 19}) {
		t.Fatal("cancel leaked previous gesture")
	}
	if _, err := b.Finish(0); err == nil {
		t.Fatal("zero ID accepted")
	}
	if _, err := b.Finish(11); err != nil {
		t.Fatal("invalid finish corrupted active gesture")
	}
}

func TestModelLongGapAndHighRate(t *testing.T) {
	b := modelTestBuilder(t, DefaultPen(), ModelOptions{})
	modelTestAdd(t, b, modelTestSample(0, 0, 0, .5))
	before := b.Work()
	modelTestAdd(t, b, modelTestSample(1000, 400, 1e12, .8))
	if b.Work()-before > 64 || b.PointCount() > 65 {
		t.Fatal("long gap created unbounded work")
	}
	for p := range b.Points() {
		if p.Validate() != nil {
			t.Fatal("long gap generated invalid geometry")
		}
	}
	stroke, err := b.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	if stroke.PointAt(stroke.PointCount()-1).Position != (Vec{1000, 400}) {
		t.Fatal("long gap lost endpoint")
	}
	for i := range 200 {
		modelTestAdd(t, b, modelTestSample(float64(i), 0, float64(i)/2, .5))
	}
	if b.PointCount() != 200 {
		t.Fatal("high-rate source samples were downsampled")
	}
}

func TestModelInvalidInputIsAtomic(t *testing.T) {
	b := modelTestBuilder(t, DefaultPen(), ModelOptions{RetainRaw: true})
	modelTestAdd(t, b, modelTestSample(1, 2, 100, .5), modelTestSample(3, 4, 110, .6))
	before := slices.Collect(b.Points())
	prediction := slices.Clone(b.Prediction())
	stats := b.Stats()
	bad := []Sample{
		modelTestSample(2, 3, 109, .5), modelTestSample(math.NaN(), 0, 120, .5),
		modelTestSample(0, 0, math.Inf(1), .5), modelTestSample(0, 0, 120, -.1),
		modelTestSample(0, 0, 120, 1.1), modelTestSample(0, 0, 120, math.NaN()),
	}
	angle := modelTestSample(0, 0, 120, .5)
	angle.TiltX = 91
	bad = append(bad, angle)
	angle = modelTestSample(0, 0, 120, .5)
	angle.Twist = 360
	bad = append(bad, angle)
	angle = modelTestSample(0, 0, 120, .5)
	angle.TiltY = math.NaN()
	bad = append(bad, angle)
	for _, s := range bad {
		if err := b.Add(s); err == nil {
			t.Fatal("invalid sample accepted")
		}
		if !slices.Equal(before, slices.Collect(b.Points())) || b.Stats() != stats {
			t.Fatal("invalid input partially mutated model")
		}
		if err := b.AddBatch([]Sample{modelTestSample(9, 5, 115, .7), s}); err == nil {
			t.Fatal("invalid batch accepted")
		}
		if !slices.Equal(before, slices.Collect(b.Points())) || b.Stats() != stats {
			t.Fatal("invalid batch partially mutated model")
		}
	}
	if !slices.Equal(prediction, b.Prediction()) {
		t.Fatal("invalid input changed prediction")
	}
	modelTestAdd(t, b, modelTestSample(10, 12, 120, .8))
	if _, err := b.Finish(1); err != nil {
		t.Fatal("rejected samples left builder unusable")
	}
	for _, options := range []ModelOptions{
		{WorldUnitsPerDIP: -1}, {WorldUnitsPerDIP: math.NaN()},
		{WobbleSlowMS: math.Inf(1)}, {SpringFastMS: -1},
		{SampleRate: math.NaN()}, {AdaptiveSpeed: -1}, {MissingPressureResponseMS: math.Inf(1)},
	} {
		if _, err := NewStrokeBuilder(DefaultPen(), options); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
	brush := DefaultPen()
	brush.Width = math.NaN()
	if _, err := NewStrokeBuilder(brush, ModelOptions{}); err == nil {
		t.Fatal("invalid brush accepted")
	}
}

func TestModelAnglesProjectForwardAcrossLoop(t *testing.T) {
	b := modelTestBuilder(t, DefaultPen(), ModelOptions{})
	a := modelTestSample(0, 0, 0, 0)
	a.Twist, a.TiltX, a.TiltY = 359, -30, 20
	z := modelTestSample(100, 0, 100, 1)
	z.Twist, z.TiltX, z.TiltY = 1, 30, -20
	modelTestAdd(t, b, a, z)
	interior := false
	for p := range b.Points() {
		if p.Position.X <= 0 || p.Position.X >= 100 {
			continue
		}
		interior = true
		fraction := p.Position.X / 100
		if math.Abs(p.Pressure-fraction) > 1e-10 || math.Abs(p.TiltX-(-30+60*fraction)) > 1e-9 || math.Abs(p.TiltY-(20-40*fraction)) > 1e-9 {
			t.Fatal("attributes did not follow modeled path projection")
		}
		if p.Twist > 2 && p.Twist < 358 {
			t.Fatal("twist took the long path through 180 degrees")
		}
	}
	if !interior {
		t.Fatal("no interpolated geometry")
	}
	// Revisit the old branch with newer pressure, then dwell at the contact.
	modelTestAdd(t, b, modelTestSample(100, 50, 200, .2), modelTestSample(0, 50, 300, .4), modelTestSample(0, 0, 400, .8), modelTestSample(0, 0, 500, .9))
	last := b.PointAt(b.PointCount() - 1)
	if last.Pressure != .9 {
		t.Fatal("older loop branch stole stationary contact pressure")
	}
}

func TestModelAttenuatesNoiseAndPreservesTurns(t *testing.T) {
	b := modelTestBuilder(t, DefaultPen(), ModelOptions{})
	for i := range 120 {
		y := 1.0
		if i%2 == 0 {
			y = -1
		}
		modelTestAdd(t, b, modelTestSample(float64(i), y, float64(i)*4, 1))
	}
	energy, count := 0.0, 0
	for p := range b.Points() {
		if p.Time > 80 {
			energy += p.Position.Y * p.Position.Y
			count++
		}
	}
	if count == 0 || energy/float64(count) >= .5 {
		t.Fatal("natural model did not attenuate alternating position noise")
	}
	b.Cancel()
	corners := []Vec{{0, 0}, {100, 0}, {100, 100}, {0, 100}, {0, 0}}
	modelTestAdd(t, b, modelTestSample(0, 0, 0, 1))
	for side := range 4 {
		for index := range 40 {
			step := index + 1
			v := modelMix(corners[side], corners[side+1], float64(step)/40)
			modelTestAdd(t, b, modelTestSample(v.X, v.Y, float64(side*160+step*4), 1))
		}
		if b.PointAt(b.PointCount()-1).Position.Sub(corners[side+1]).Length() > 15 {
			t.Fatal("smoothing deleted a sharp turn or loop")
		}
	}
	stroke, err := b.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	if stroke.PointAt(stroke.PointCount()-1).Position != corners[4] {
		t.Fatal("loop did not finish at final contact")
	}
}

func TestModelRawOptInAndLongClockOrigin(t *testing.T) {
	b := modelTestBuilder(t, DefaultPen(), ModelOptions{})
	modelTestAdd(t, b, modelTestSample(0, 0, 1e12, .2), modelTestSample(12, 4, 1e12+25, .8))
	stroke, err := b.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	if stroke.RawCount() != 0 {
		t.Fatal("default builder retained raw input")
	}
	if stroke.PointAt(0).Time != 0 || stroke.PointAt(stroke.PointCount()-1).Time != 25 {
		t.Fatal("native clock origin leaked into elapsed points")
	}
	if _, err := b.Finish(2); err == nil {
		t.Fatal("empty builder produced a stroke")
	}
	b.Cancel()
	if err := b.AddBatch(nil); err != nil {
		t.Fatal("empty batch rejected")
	}
}

func TestModelAnalyticResponse(t *testing.T) {
	// Independent closed-form expectations for a held target, one time constant.
	y := filterLinear(Vec{}, Vec{1, 0}, Vec{1, 0}, 12, 12)
	if math.Abs(y.X-(1-math.Exp(-1))) > 1e-14 {
		t.Fatal("exponential response is not analytic")
	}
	x, v := springLinear(Vec{}, Vec{}, Vec{1, 0}, Vec{1, 0}, 12, 12)
	if math.Abs(x.X-(1-2*math.Exp(-1))) > 1e-14 || math.Abs(v.X-math.Exp(-1)/12) > 1e-14 {
		t.Fatal("critical spring response is not analytic")
	}
}
