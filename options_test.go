package myinkgo

import (
	"bytes"
	"math"
	"testing"
)

func TestBrushTiltTwistDynamicsAndCodec(t *testing.T) {
	b := DefaultPen()
	b.Tip = ChiselTip
	b.Width = 10
	b.MinFraction = 1
	b.NibAngle = 0
	b.NibAspect = 0.2
	b.TiltWidthGain = 1.5
	b.TiltAffectsAngle = true
	b.TwistAffectsAngle = true
	if err := b.Validate(); err != nil {
		t.Fatalf("valid brush rejected: %v", err)
	}
	bad := b
	bad.TiltWidthGain = 4
	if bad.Validate() == nil {
		t.Fatal("out-of-range TiltWidthGain accepted")
	}

	flat := Sample{Position: Vec{0, 0}, Pressure: 1, PressureKnown: true}
	tilted := Sample{Position: Vec{10, 0}, Pressure: 1, PressureKnown: true, TiltX: 0, TiltY: 45, Twist: 90}
	rFlat := b.RadiusForSample(flat, Vec{1, 0})
	rTilted := b.RadiusForSample(tilted, Vec{1, 0})
	if rTilted <= rFlat {
		t.Fatalf("expected tilt width/angle to expand radius: flat=%v tilted=%v", rFlat, rTilted)
	}

	// Verify codec roundtrip preserves dynamics metadata.
	builder, err := NewStrokeBuilder(b, ModelOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := builder.Add(flat); err != nil {
		t.Fatal(err)
	}
	if err := builder.Add(tilted); err != nil {
		t.Fatal(err)
	}
	st, err := builder.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := NewSnapshot([]*Stroke{st})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Encode(&buf, snap); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(&buf, DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := decoded.StrokeAt(0).Brush()
	if got.TiltWidthGain != b.TiltWidthGain || got.TiltAffectsAngle != b.TiltAffectsAngle || got.TwistAffectsAngle != b.TwistAffectsAngle {
		t.Fatalf("dynamics not preserved: got=%+v want=%+v", got, b)
	}
}

func TestModelOptionsPredictionAndLimits(t *testing.T) {
	b := DefaultPen()
	opts := ModelOptions{
		MissingPressureMinFraction: 0.2,
		MissingPressureSpeed:       500,
		MaxIntegrationSteps:        16,
		DisablePrediction:          true,
		MaxPredictionSteps:         8,
		PredictionSnapDIP:          0.2,
	}
	builder, err := NewStrokeBuilder(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	_ = builder.Add(Sample{Position: Vec{0, 0}, Time: 0})
	_ = builder.Add(Sample{Position: Vec{200, 0}, Time: 100})
	if p := builder.Prediction(); len(p) != 0 {
		t.Fatalf("expected disabled prediction to return empty tail, got %d", len(p))
	}
	if builder.Stats().LastSteps > 16 {
		t.Fatalf("LastSteps=%d exceeded MaxIntegrationSteps=16", builder.Stats().LastSteps)
	}
	if _, err := NewStrokeBuilder(b, ModelOptions{MaxIntegrationSteps: 200}); err == nil {
		t.Fatal("expected invalid MaxIntegrationSteps error")
	}
	if _, err := NewStrokeBuilder(b, ModelOptions{MaxPredictionSteps: 100}); err == nil {
		t.Fatal("expected invalid MaxPredictionSteps error")
	}
	if _, err := NewStrokeBuilder(b, ModelOptions{MissingPressureMinFraction: 1.5}); err == nil {
		t.Fatal("expected invalid MissingPressureMinFraction error")
	}
}

func TestEditorExtraOptionsAndHistoryTrim(t *testing.T) {
	e, err := NewEditor(Snapshot{}, EditorOptions{
		Eraser:      EraserOptions{RefSpeed: 800, MinScale: 0.3, MaxScale: 3.5},
		Viewport:    ViewportOptions{MinScale: 0.2, MaxScale: 4, FitMargin: 16},
		Interaction: InteractionOptions{ClickTolerance: 6, HandleHitRadius: 12, RotationHandleOffset: 40, LassoMinSpacing: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Zoom(Vec{0, 0}, 10); err != nil {
		t.Fatal(err)
	}
	if math.Abs(e.Viewport().Scale-4) > 1e-9 {
		t.Fatalf("expected max zoom 4, got %v", e.Viewport().Scale)
	}
	if err := e.SetEraserOptions(EraserOptions{MinScale: 3, MaxScale: 1}); err == nil {
		t.Fatal("expected invalid EraserOptions error")
	}
	if err := e.SetInteractionOptions(InteractionOptions{ClickTolerance: -1}); err == nil {
		t.Fatal("expected invalid InteractionOptions error")
	}
	for i := range 5 {
		b, _ := NewStrokeBuilder(DefaultPen(), ModelOptions{})
		_ = b.Add(Sample{Position: Vec{float64(i * 10), 0}, Time: 0})
		_ = b.Add(Sample{Position: Vec{float64(i*10 + 5), 5}, Time: 10})
		st, _ := b.Finish(StrokeID(i + 1))
		if _, err := e.Append(st); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.SetHistoryOptions(HistoryOptions{MaxActions: 2}); err != nil {
		t.Fatal(err)
	}
	hs := e.Document().HistoryStats()
	if hs.Actions != 2 {
		t.Fatalf("expected history trimmed to 2 actions, got %d", hs.Actions)
	}
}

func TestStrokeSpansWith(t *testing.T) {
	b, _ := NewStrokeBuilder(DefaultPen(), ModelOptions{})
	for i := range 50 {
		_ = b.Add(Sample{Position: Vec{float64(i * 4), 0}, Time: float64(i * 4)})
	}
	st, err := b.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for sp := range st.SpansWith(16) {
		if sp.Last-sp.First > 16 {
			t.Fatalf("span exceeded maxSegments: %+v", sp)
		}
		count++
	}
	if count < 3 {
		t.Fatalf("expected at least 3 spans for %d points, got %d", st.PointCount(), count)
	}
}
