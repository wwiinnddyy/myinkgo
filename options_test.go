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

func TestDistinctNibsTaperCapAndStyleCodec(t *testing.T) {
	samples := []Sample{
		{Position: Vec{0, 0}, Time: 0, Pressure: 0.3, PressureKnown: true, TiltX: 25, TiltY: 15, Twist: 20},
		{Position: Vec{40, 5}, Time: 20, Pressure: 0.7, PressureKnown: true, TiltX: 35, TiltY: 20, Twist: 25},
		{Position: Vec{100, 12}, Time: 40, Pressure: 0.9, PressureKnown: true, TiltX: 45, TiltY: 25, Twist: 30},
		{Position: Vec{160, 0}, Time: 80, Pressure: 0.25, PressureKnown: true, TiltX: 20, TiltY: 10, Twist: 15},
	}
	tips := []TipKind{RoundTip, ChiselTip, MarkerTip, FountainTip, BrushPenTip, PencilTip, BallpointTip}
	profiles := make(map[[4]float64]TipKind)
	for _, tip := range tips {
		b := DefaultPen()
		b.Tip = tip
		b.Width = 14
		b.NibAngle = 35
		b.NibAspect = 0.25
		builder, err := NewStrokeBuilder(b, ModelOptions{})
		if err != nil {
			t.Fatalf("tip %d invalid: %v", tip, err)
		}
		if err := builder.AddBatch(samples); err != nil {
			t.Fatal(err)
		}
		st, err := builder.Finish(StrokeID(tip + 1))
		if err != nil {
			t.Fatal(err)
		}
		n := st.PointCount()
		sig := [4]float64{
			math.Round(st.PointAt(0).Radius*1000) / 1000,
			math.Round(st.PointAt(n/3).Radius*1000) / 1000,
			math.Round(st.PointAt(2*n/3).Radius*1000) / 1000,
			math.Round(st.PointAt(n-1).Radius*1000) / 1000,
		}
		if prev, dup := profiles[sig]; dup {
			t.Fatalf("tip %d produced identical radius profile %v to tip %d", tip, sig, prev)
		}
		profiles[sig] = tip
	}

	// Compare tapered vs untapered with identical FountainTip nib & samples.
	untapered := DefaultPen()
	untapered.Tip = FountainTip
	untapered.CapStyle = FlatCap
	untapered.VelocityWidth = -0.35
	untapered.TiltAspectGain = 0.45
	usb, _ := NewStrokeBuilder(untapered, ModelOptions{})
	_ = usb.AddBatch(samples)
	ust, _ := usb.Finish(41)

	styled := untapered
	styled.TaperStart = 0.8
	styled.TaperEnd = 0.8
	sb, _ := NewStrokeBuilder(styled, ModelOptions{})
	_ = sb.AddBatch(samples)
	st, err := sb.Finish(42)
	if err != nil {
		t.Fatal(err)
	}
	if st.PointAt(0).Radius >= ust.PointAt(0).Radius {
		t.Fatalf("taper start did not narrow initial radius: tapered=%v untapered=%v", st.PointAt(0).Radius, ust.PointAt(0).Radius)
	}
	if st.PointAt(st.PointCount()-1).Radius >= ust.PointAt(ust.PointCount()-1).Radius {
		t.Fatalf("taper end did not narrow terminal radius: tapered=%v untapered=%v", st.PointAt(st.PointCount()-1).Radius, ust.PointAt(ust.PointCount()-1).Radius)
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
	if got.CapStyle != FlatCap || got.TaperStart != 0.8 || got.TaperEnd != 0.8 || got.VelocityWidth != -0.35 || got.TiltAspectGain != 0.45 {
		t.Fatalf("style extension did not roundtrip: %+v", got)
	}

	// Verify FlatCap emits fewer contours (omits end discs) than RoundCap.
	var geom Geometry
	pts := []Point{
		{Sample: Sample{Position: Vec{0, 0}}, Radius: 6},
		{Sample: Sample{Position: Vec{20, 0}, Time: 10}, Radius: 6},
		{Sample: Sample{Position: Vec{40, 0}, Time: 20}, Radius: 6},
	}
	clip := Rectangle(Vec{-20, -20}, Vec{60, 20})
	roundN, flatN := 0, 0
	geom.RangeWithCap(len(pts), func(i int) Point { return pts[i] }, clip, 0.2, RoundCap, func([]Vec) { roundN++ })
	geom.RangeWithCap(len(pts), func(i int) Point { return pts[i] }, clip, 0.2, FlatCap, func([]Vec) { flatN++ })
	if flatN != roundN-2 {
		t.Fatalf("expected FlatCap to omit 2 end discs: round=%d flat=%d", roundN, flatN)
	}

	// Verify custom TipProfile hook overrides radius.
	e, _ := NewEditor(Snapshot{}, EditorOptions{})
	e.SetTipProfile(func(ctx TipContext) float64 { return 13.5 })
	_ = e.Pointer(PointerInput{Kind: Press, Device: Stylus, Sample: Sample{Position: Vec{10, 10}, Time: 0, Pressure: 0.5, PressureKnown: true}})
	_ = e.Pointer(PointerInput{Kind: Release, Device: Stylus, Sample: Sample{Position: Vec{30, 10}, Time: 16, Pressure: 0.5, PressureKnown: true}})
	if gotR := e.Snapshot().StrokeAt(0).PointAt(0).Radius; gotR != 13.5 {
		t.Fatalf("custom TipProfile radius=%v, want 13.5", gotR)
	}
}

func TestEraserBehaviorsAndFilters(t *testing.T) {
	e, err := NewEditor(Snapshot{}, EditorOptions{EraserRadius: 10})
	if err != nil {
		t.Fatal(err)
	}
	// Draw one pen stroke and one highlighter stroke along the same path.
	_ = e.SetTool(PenTool)
	_ = e.Pointer(PointerInput{Kind: Press, Sample: Sample{Position: Vec{10, 20}, Time: 0}})
	_ = e.Pointer(PointerInput{Kind: Release, Sample: Sample{Position: Vec{100, 20}, Time: 20}})
	_ = e.SetTool(HighlighterTool)
	_ = e.Pointer(PointerInput{Kind: Press, Sample: Sample{Position: Vec{10, 20}, Time: 40}})
	_ = e.Pointer(PointerInput{Kind: Release, Sample: Sample{Position: Vec{100, 20}, Time: 60}})
	if e.Document().Len() != 2 {
		t.Fatalf("setup strokes=%d", e.Document().Len())
	}

	// ErasePenOnly removes pen and keeps highlighter.
	_ = e.SetTool(WholeEraserTool)
	if err := e.SetEraserFilter(ErasePenOnly); err != nil {
		t.Fatal(err)
	}
	_ = e.Pointer(PointerInput{Kind: Press, Sample: Sample{Position: Vec{50, 20}, Time: 80}})
	_ = e.Pointer(PointerInput{Kind: Release, Sample: Sample{Position: Vec{55, 20}, Time: 90}})
	if e.Document().Len() != 1 || e.Snapshot().StrokeAt(0).Brush().Kind != Highlighter {
		t.Fatalf("ErasePenOnly failed: len=%d", e.Document().Len())
	}
	_, _ = e.Undo()
	if e.Document().Len() != 2 {
		t.Fatal("undo after filtered erase failed")
	}

	// EraseHighlighterOnly removes highlighter and keeps pen.
	_ = e.SetEraserFilter(EraseHighlighterOnly)
	_ = e.Pointer(PointerInput{Kind: Press, Sample: Sample{Position: Vec{50, 20}, Time: 100}})
	_ = e.Pointer(PointerInput{Kind: Release, Sample: Sample{Position: Vec{55, 20}, Time: 110}})
	if e.Document().Len() != 1 || e.Snapshot().StrokeAt(0).Brush().Kind != Pen {
		t.Fatalf("EraseHighlighterOnly failed: len=%d", e.Document().Len())
	}
	_, _ = e.Undo()

	// Verify PressureEraser and PalmEraser dynamically scale ActiveEraserRadius.
	_ = e.SetEraserFilter(EraseAll)
	_ = e.SetEraserBehavior(PressureEraser)
	_ = e.Pointer(PointerInput{Kind: Press, Device: Stylus, Sample: Sample{Position: Vec{0, 0}, Time: 120, Pressure: 1, PressureKnown: true}})
	if r := e.ActiveEraserRadius(); r <= 10 {
		t.Fatalf("expected PressureEraser at full pressure >10, got %v", r)
	}
	_ = e.Pointer(PointerInput{Kind: Release, Device: Stylus, Sample: Sample{Position: Vec{0, 0}, Time: 130, Pressure: 1, PressureKnown: true}})

	_ = e.SetEraserBehavior(PalmEraser)
	_ = e.Pointer(PointerInput{Kind: Press, Device: Finger, ContactWidth: 48, ContactHeight: 48, Sample: Sample{Position: Vec{0, 0}, Time: 140}})
	if r := e.ActiveEraserRadius(); r <= 20 {
		t.Fatalf("expected PalmEraser for 48x48 contact >20, got %v", r)
	}
	_ = e.Pointer(PointerInput{Kind: Release, Device: Finger, Sample: Sample{Position: Vec{0, 0}, Time: 150}})
}

func TestSpeedSmoothingSuppressesTimestampJitterBubbling(t *testing.T) {
	b := DefaultPen()
	b.MissingPressure = SpeedPressure
	b.Width = 10
	// Constant true speed (200 DIP/s) with wildly alternating timestamp gaps (2ms vs 18ms).
	var samples []Sample
	x, tm := 0.0, 0.0
	for i := range 40 {
		dt := 2.0
		if i%2 == 1 {
			dt = 18.0
		}
		if i > 0 {
			tm += dt
			x += dt * 0.2
		}
		samples = append(samples, Sample{Position: Vec{x, 0}, Time: tm})
	}
	sb, err := NewStrokeBuilder(b, ModelOptions{SpeedSmoothingMS: 28})
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.AddBatch(samples); err != nil {
		t.Fatal(err)
	}
	st, err := sb.Finish(1)
	if err != nil {
		t.Fatal(err)
	}
	var maxJump float64
	for i := 10; i < st.PointCount()-5; i++ {
		d := math.Abs(st.PointAt(i).Radius - st.PointAt(i-1).Radius)
		if d > maxJump {
			maxJump = d
		}
	}
	if maxJump > 0.25 {
		t.Fatalf("smoothed speed allowed large radius bubbling jump: maxJump=%v", maxJump)
	}
}

func TestGeometrySkipsRedundantCollinearInteriorDiscs(t *testing.T) {
	var pts []Point
	for i := range 20 {
		pts = append(pts, testPoint(float64(i*10), 0, 5, float64(i*4)))
	}
	var g Geometry
	clip := Rectangle(Vec{-20, -20}, Vec{250, 20})
	contours := 0
	g.Contours(pts, clip, 0.2, func([]Vec) { contours++ })
	// 19 quads + 2 end caps = 21 contours (vs 39 with redundant interior discs).
	if contours > 21 {
		t.Fatalf("expected redundant collinear discs skipped (<=21 contours), got %d", contours)
	}
}

func TestNoPenDownLollipopDotAndNoTaperStartCracks(t *testing.T) {
	cases := []struct {
		name  string
		brush Brush
	}{
		{"BrushPen", func() Brush {
			b := DefaultPen()
			b.Tip, b.Width, b.MinFraction, b.Gamma = BrushPenTip, 16, .08, 1.1
			b.TaperStart, b.TaperEnd, b.VelocityWidth = .6, .8, -.5
			b.TiltWidthGain = 1.0
			return b
		}()},
		{"Fountain", func() Brush {
			b := DefaultPen()
			b.Tip, b.NibAngle, b.NibAspect = FountainTip, 35, .36
			b.Width, b.MinFraction, b.Gamma = 10, .18, .85
			b.TaperStart, b.TaperEnd, b.VelocityWidth = .3, .45, -.3
			return b
		}()},
		{"ChiselFlat", func() Brush {
			b := DefaultPen()
			b.Tip, b.CapStyle = ChiselTip, FlatCap
			b.Width, b.MinFraction, b.Gamma = 18, .25, .8
			b.NibAngle, b.NibAspect = 45, .14
			return b
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sb, err := NewStrokeBuilder(tc.brush, ModelOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for i := range 25 {
				u := float64(i) / 24.0
				if err := sb.Add(Sample{
					Position: Vec{40 + u*320, 80 + math.Sin(u*math.Pi*2)*24},
					Time:     float64(i) * 16,
				}); err != nil {
					t.Fatal(err)
				}
			}
			st, err := sb.Finish(1)
			if err != nil {
				t.Fatal(err)
			}
			r0, r1 := st.PointAt(0).Radius, st.PointAt(1).Radius
			if r0 > r1*1.15 {
				t.Fatalf("oversized pen-down dot: r0=%v r1=%v", r0, r1)
			}
			// Ensure every interior point along the stroke is covered (no white cracks).
			var g Geometry
			clip := Rectangle(Vec{0, 0}, Vec{420, 180})
			var polys [][]Vec
			g.RangeWithCap(st.PointCount(), st.PointAt, clip, 0.2, tc.brush.CapStyle, func(v []Vec) {
				cp := make([]Vec, len(v))
				copy(cp, v)
				polys = append(polys, cp)
			})
			for i := 1; i < st.PointCount()-1; i++ {
				mid := mix(st.PointAt(i-1).Position, st.PointAt(i).Position, 0.5)
				hit := false
				for _, p := range polys {
					if polygonContains(p, mid) {
						hit = true
						break
					}
				}
				if !hit {
					t.Fatalf("crack/gap at segment %d midpoint %v", i, mid)
				}
			}
		})
	}
}
