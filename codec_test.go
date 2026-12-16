package myinkgo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
)

func codecTestPoint(x, y, elapsed, pressure, radius float64) Point {
	return Point{Sample: Sample{Position: Vec{x, y}, Time: elapsed, Pressure: pressure, PressureKnown: true}, Radius: radius}
}

func codecTestStroke(t *testing.T, id StrokeID, group PaintGroupID, brush Brush, points []Point, raw []Sample) *Stroke {
	t.Helper()
	s, err := NewStroke(id, group, brush, points, raw)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func codecTestEncode(t *testing.T, strokes ...*Stroke) []byte {
	t.Helper()
	snapshot, err := NewSnapshot(strokes)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Encode(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func codecTestSmall(t *testing.T) []byte {
	t.Helper()
	return codecTestEncode(t, codecTestStroke(t, 1, 1, DefaultPen(), []Point{codecTestPoint(3, -2, 0, .5, 2)}, nil))
}

func codecTestReject(t *testing.T, data []byte, options DecodeOptions) {
	t.Helper()
	snapshot, err := Decode(bytes.NewReader(data), options)
	if err == nil {
		t.Fatal("accepted invalid or over-budget document")
	}
	if snapshot.Len() != 0 {
		t.Fatal("decode failure exposed partial document")
	}
}

func codecTestSameSample(t *testing.T, want, got Sample) {
	t.Helper()
	if want.PressureKnown != got.PressureKnown {
		t.Fatalf("pressure availability: got %v, want %v", got.PressureKnown, want.PressureKnown)
	}
	a := [...]float64{want.Position.X, want.Position.Y, want.Time, want.Pressure, want.TiltX, want.TiltY, want.Twist}
	b := [...]float64{got.Position.X, got.Position.Y, got.Time, got.Pressure, got.TiltX, got.TiltY, got.Twist}
	for i := range a {
		if math.Float64bits(a[i]) != math.Float64bits(b[i]) {
			t.Fatalf("sample field %d changed bits: got %x, want %x", i, math.Float64bits(b[i]), math.Float64bits(a[i]))
		}
	}
}

func TestCodecDeterministicAuthoritativeRoundTrip(t *testing.T) {
	pen := DefaultPen()
	pen.Width, pen.Gamma = 7.25, 1.125
	points := []Point{
		codecTestPoint(math.Copysign(0, -1), 2.125, 0, 0, .42),
		codecTestPoint(3.75, -4.5, 3.125, .5, 2.731),
		codecTestPoint(1.5, 9.25, 3.125, 1, 3.625),
	}
	points[0].TiltX, points[0].TiltY, points[0].Twist = -32.5, 16.75, 359
	points[1].Twist, points[2].Twist = 1, 359.875
	points[2].PressureKnown = false
	raw := []Sample{points[0].Sample, points[1].Sample, points[2].Sample}
	for i := range raw {
		raw[i].Time += 1234.5
	}
	// IDs 9 and 10 are surviving fragments of a removed original stroke 7.
	// The last fragment has been rotated, translated and uniformly scaled;
	// its authoritative radius intentionally differs from brush.Radius(p).
	highlighter := DefaultHighlighter()
	scaled := highlighter
	scaled.Width *= 2
	original := []*Stroke{
		codecTestStroke(t, 2, 2, pen, points, raw),
		codecTestStroke(t, 9, 7, highlighter, []Point{codecTestPoint(-10, -5, 1.25, .25, 10), codecTestPoint(-8, -5, 2, .75, 10)}, nil),
		codecTestStroke(t, 10, 7, scaled, []Point{codecTestPoint(14, 20, 5, .75, 20), codecTestPoint(14, 24, 6, 0, 20)}, nil),
	}
	encoded := codecTestEncode(t, original...)
	if again := codecTestEncode(t, original...); !bytes.Equal(encoded, again) {
		t.Fatal("encoding identical immutable content is nondeterministic")
	}
	decoded, err := Decode(bytes.NewReader(encoded), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Len() != len(original) {
		t.Fatalf("stroke count: got %d, want %d", decoded.Len(), len(original))
	}
	for i, want := range original {
		got := decoded.StrokeAt(i)
		if got.ID() != want.ID() || got.PaintGroup() != want.PaintGroup() || got.Brush() != want.Brush() || got.PointCount() != want.PointCount() || got.RawCount() != want.RawCount() {
			t.Fatalf("stroke %d lost identity, style or counts", i)
		}
		for j := range want.PointCount() {
			a, b := want.PointAt(j), got.PointAt(j)
			codecTestSameSample(t, a.Sample, b.Sample)
			if math.Float64bits(a.Radius) != math.Float64bits(b.Radius) {
				t.Fatalf("stroke %d point %d was retipped", i, j)
			}
		}
		j := 0
		for sample := range got.Raw() {
			codecTestSameSample(t, raw[j], sample)
			j++
		}
	}
	var reencoded bytes.Buffer
	if err := Encode(&reencoded, decoded); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, reencoded.Bytes()) {
		t.Fatal("canonical bytes changed after decode/encode")
	}
}

func TestCodecPersistsDistinctNibMetadata(t *testing.T) {
	brush := DefaultPen()
	brush.Tip, brush.NibAngle, brush.NibAspect = ChiselTip, 37.5, .1
	stroke := codecTestStroke(t, 1, 1, brush, []Point{codecTestPoint(0, 0, 0, .5, 2)}, nil)
	encoded := codecTestEncode(t, stroke)
	decoded, err := Decode(bytes.NewReader(encoded), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	brush = brush.normalized()
	if got := decoded.StrokeAt(0).Brush(); got != brush {
		t.Fatalf("brush roundtrip: got %+v, want %+v", got, brush)
	}
	if again := codecTestEncode(t, decoded.StrokeAt(0)); !bytes.Equal(encoded, again) {
		t.Fatal("nib extension encoding changed after decode")
	}
	for cut := range len(encoded) {
		snapshot, err := Decode(bytes.NewReader(encoded[:cut]), DecodeOptions{})
		if err == nil || snapshot.Len() != 0 {
			t.Fatalf("accepted nib truncation %d/%d", cut, len(encoded))
		}
	}
}

func TestCodecEmptyAndEveryTruncation(t *testing.T) {
	var empty bytes.Buffer
	if err := Encode(&empty, Snapshot{}); err != nil {
		t.Fatal(err)
	}
	loaded, err := Decode(bytes.NewReader(empty.Bytes()), DecodeOptions{})
	if err != nil || loaded.Len() != 0 {
		t.Fatalf("empty document round trip: len=%d err=%v", loaded.Len(), err)
	}
	p := codecTestPoint(1, 2, 0, 0, .25)
	withRaw := codecTestEncode(t, codecTestStroke(t, 1, 1, DefaultPen(), []Point{p}, []Sample{p.Sample}))
	for _, data := range [][]byte{empty.Bytes(), codecTestSmall(t), withRaw} {
		for cut := range len(data) {
			snapshot, err := Decode(bytes.NewReader(data[:cut]), DecodeOptions{})
			if err == nil || snapshot.Len() != 0 {
				t.Fatalf("accepted truncation at %d/%d, len=%d err=%v", cut, len(data), snapshot.Len(), err)
			}
		}
	}
}

// Mutations below use the documented on-disk offsets, not Go struct layouts.
func TestCodecRejectsMalformedHeaderRecordAndSample(t *testing.T) {
	base := codecTestSmall(t)
	tests := []struct {
		name string
		edit func([]byte) []byte
	}{
		{"magic", func(b []byte) []byte { b[0] ^= 1; return b }},
		{"zero major", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[8:10], 0); return b }},
		{"future major", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[8:10], 2); return b }},
		{"header flags", func(b []byte) []byte { b[12] = 1; return b }},
		{"count overflow", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[16:24], math.MaxUint64); return b }},
		{"record overflow", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[24:32], math.MaxUint64); return b }},
		{"record too short", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[24:32], 127); return b }},
		{"record too long", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[24:32], 129); return b }},
		{"zero id", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[32:40], 0); return b }},
		{"exhausted id", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[32:40], math.MaxUint64); return b }},
		{"zero group", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[40:48], 0); return b }},
		{"exhausted group", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[40:48], math.MaxUint64); return b }},
		{"unknown kind", func(b []byte) []byte { b[48] = 255; return b }},
		{"unknown smoothing", func(b []byte) []byte { b[49] = 255; return b }},
		{"unknown missing pressure", func(b []byte) []byte { b[50] = 255; return b }},
		{"reserved style", func(b []byte) []byte { b[51] = 1; return b }},
		{"zero width", func(b []byte) []byte { codecPutFloat(b[56:64], 0); return b }},
		{"negative width", func(b []byte) []byte { codecPutFloat(b[56:64], -1); return b }},
		{"minimum fraction", func(b []byte) []byte { codecPutFloat(b[64:72], 1.01); return b }},
		{"gamma", func(b []byte) []byte { codecPutFloat(b[72:80], 0); return b }},
		{"zero points", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[80:88], 0); return b }},
		{"point count overflow", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[80:88], math.MaxUint64); return b }},
		{"point length mismatch", func(b []byte) []byte { binary.LittleEndian.PutUint64(b[80:88], 2); return b }},
		{"negative time", func(b []byte) []byte { codecPutFloat(b[104:112], -1); return b }},
		{"negative pressure", func(b []byte) []byte { codecPutFloat(b[112:120], -.01); return b }},
		{"pressure above one", func(b []byte) []byte { codecPutFloat(b[112:120], 1.01); return b }},
		{"tilt out of range", func(b []byte) []byte { codecPutFloat(b[120:128], 91); return b }},
		{"twist out of range", func(b []byte) []byte { codecPutFloat(b[136:144], 360); return b }},
		{"pressure availability", func(b []byte) []byte { b[144] = 2; return b }},
		{"sample reserved", func(b []byte) []byte { b[145] = 1; return b }},
		{"negative radius", func(b []byte) []byte { codecPutFloat(b[152:160], -1); return b }},
		{"trailing byte", func(b []byte) []byte { return append(b, 0) }},
		{"trailing record", func(b []byte) []byte { return append(b, base[24:]...) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			codecTestReject(t, test.edit(bytes.Clone(base)), DecodeOptions{})
		})
	}
	// No multiplication can rescue an overflowing record/count, even when
	// callers deliberately disable the practical limits with huge budgets.
	large := DecodeOptions{MaxBytes: math.MaxUint64, MaxStrokes: math.MaxUint64, MaxPoints: math.MaxUint64, MaxPointsPerStroke: math.MaxUint64, MaxRecordBytes: math.MaxUint64}
	for _, offset := range []int{16, 24, 80} {
		bad := bytes.Clone(base)
		binary.LittleEndian.PutUint64(bad[offset:offset+8], math.MaxUint64)
		codecTestReject(t, bad, large)
	}
}

func TestCodecRejectsNonfiniteFloatsOnRead(t *testing.T) {
	base := codecTestSmall(t)
	// All style and modeled-point float fields must reject each nonfinite kind.
	for _, offset := range []int{56, 64, 72, 88, 96, 104, 112, 120, 128, 136, 152} {
		for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			bad := bytes.Clone(base)
			binary.LittleEndian.PutUint64(bad[offset:offset+8], math.Float64bits(value))
			codecTestReject(t, bad, DecodeOptions{})
		}
	}
}

func codecTestExtension(t *testing.T, data []byte, tag, flags uint16, payload []byte) []byte {
	t.Helper()
	// These extension tests use exactly one record.
	result := bytes.Clone(data)
	var header [12]byte
	binary.LittleEndian.PutUint16(header[:2], tag)
	binary.LittleEndian.PutUint16(header[2:4], flags)
	binary.LittleEndian.PutUint64(header[4:12], uint64(len(payload)))
	result = append(result, header[:]...)
	result = append(result, payload...)
	binary.LittleEndian.PutUint64(result[24:32], uint64(len(result)-32))
	return result
}

func TestCodecOptionalAndMandatoryExtensions(t *testing.T) {
	base := codecTestSmall(t)
	optional := codecTestExtension(t, base, 42, 0, []byte("original optional metadata"))
	for _, minor := range []uint16{0, 1, math.MaxUint16} {
		data := bytes.Clone(optional)
		binary.LittleEndian.PutUint16(data[10:12], minor)
		snapshot, err := Decode(bytes.NewReader(data), DecodeOptions{})
		if err != nil || snapshot.Len() != 1 || snapshot.StrokeAt(0).PointAt(0).Position != (Vec{3, -2}) {
			t.Fatalf("optional extension/minor %d changed content: %v", minor, err)
		}
		var canonical bytes.Buffer
		if err := Encode(&canonical, snapshot); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(canonical.Bytes(), base) {
			t.Fatal("unknown optional data leaked into authoritative document")
		}
	}
	codecTestReject(t, codecTestExtension(t, base, 42, 1, nil), DecodeOptions{})
	codecTestReject(t, codecTestExtension(t, base, 42, 2, nil), DecodeOptions{})
	codecTestReject(t, codecTestExtension(t, base, 0, 0, nil), DecodeOptions{})
	bad := codecTestExtension(t, base, 42, 0, nil)
	binary.LittleEndian.PutUint64(bad[164:172], math.MaxUint64)
	codecTestReject(t, bad, DecodeOptions{})
	// A record cannot end partway through an extension header.
	for remainder := 1; remainder < 12; remainder++ {
		bad := append(bytes.Clone(base), make([]byte, remainder)...)
		binary.LittleEndian.PutUint64(bad[24:32], uint64(len(bad)-32))
		codecTestReject(t, bad, DecodeOptions{})
	}
	// Large optional payloads are streamed rather than read as one allocation.
	largeOptional := codecTestExtension(t, base, 42, 0, bytes.Repeat([]byte{0xA5}, 8193))
	if snapshot, err := Decode(bytes.NewReader(largeOptional), DecodeOptions{}); err != nil || snapshot.Len() != 1 {
		t.Fatalf("streamed optional payload: %v", err)
	}
}

func TestCodecRawValidation(t *testing.T) {
	p := codecTestPoint(1, 2, 0, .25, 2)
	data := codecTestEncode(t, codecTestStroke(t, 1, 1, DefaultPen(), []Point{p}, []Sample{p.Sample, p.Sample}))
	// Raw extension starts at 160: header[12], count[8], samples[64].
	for _, offset := range []int{180, 188, 196, 204, 212, 220, 228} {
		for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			bad := bytes.Clone(data)
			codecPutFloat(bad[offset:offset+8], value)
			codecTestReject(t, bad, DecodeOptions{})
		}
	}
	for _, test := range []struct {
		name string
		edit func([]byte)
	}{
		{"overflow count", func(b []byte) { binary.LittleEndian.PutUint64(b[172:180], math.MaxUint64) }},
		{"wrong count", func(b []byte) { binary.LittleEndian.PutUint64(b[172:180], 1) }},
		{"bad payload size", func(b []byte) { binary.LittleEndian.PutUint64(b[164:172], 135) }},
		{"pressure", func(b []byte) { codecPutFloat(b[204:212], 2) }},
		{"availability", func(b []byte) { b[236] = 2 }},
		{"reserved", func(b []byte) { b[237] = 1 }},
		{"decreasing time", func(b []byte) { codecPutFloat(b[260:268], -1) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := bytes.Clone(data)
			test.edit(bad)
			codecTestReject(t, bad, DecodeOptions{})
		})
	}
	codecTestReject(t, codecTestExtension(t, data, 1, 0, make([]byte, 8)), DecodeOptions{})
	codecTestReject(t, codecTestExtension(t, codecTestSmall(t), 1, 0, make([]byte, 7)), DecodeOptions{})
	// Known raw provenance can be marked mandatory because this version can
	// interpret it; unknown mandatory data is rejected in the test above.
	mandatoryRaw := bytes.Clone(data)
	binary.LittleEndian.PutUint16(mandatoryRaw[162:164], 1)
	if _, err := Decode(bytes.NewReader(mandatoryRaw), DecodeOptions{}); err != nil {
		t.Fatalf("known mandatory raw extension: %v", err)
	}
}

func TestCodecRejectsDecreasingModeledTime(t *testing.T) {
	p := []Point{codecTestPoint(1, 0, 1, .5, 2), codecTestPoint(2, 0, 2, .5, 2)}
	data := codecTestEncode(t, codecTestStroke(t, 1, 1, DefaultPen(), p, nil))
	codecPutFloat(data[176:184], .5) // Second point's elapsed time.
	codecTestReject(t, data, DecodeOptions{})
}

func TestCodecPaintGroupsAndDuplicateIDs(t *testing.T) {
	p := []Point{codecTestPoint(1, 2, 0, .5, 2)}
	one := codecTestStroke(t, 1, 1, DefaultPen(), p, nil)
	two := codecTestStroke(t, 2, 2, DefaultPen(), p, nil)
	three := codecTestStroke(t, 3, 3, DefaultPen(), p, nil)
	base := codecTestEncode(t, one, two, three)
	// Each single-point/no-raw record is 136 bytes including its prefix.
	for _, test := range []struct {
		name string
		edit func([]byte)
	}{
		{"duplicate stroke id", func(b []byte) { binary.LittleEndian.PutUint64(b[168:176], 1) }},
		{"noncontiguous group", func(b []byte) { binary.LittleEndian.PutUint64(b[312:320], 1) }},
		{"incompatible group kind", func(b []byte) { binary.LittleEndian.PutUint64(b[176:184], 1); b[184] = byte(Highlighter) }},
		{"incompatible group color", func(b []byte) { binary.LittleEndian.PutUint64(b[176:184], 1); b[188] ^= 1 }},
		{"incompatible group alpha", func(b []byte) { binary.LittleEndian.PutUint64(b[176:184], 1); b[191] ^= 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := bytes.Clone(base)
			test.edit(bad)
			codecTestReject(t, bad, DecodeOptions{})
		})
	}
	// Encode must validate even same-package snapshots that bypass NewSnapshot.
	noncontiguous := codecTestStroke(t, 3, 1, DefaultPen(), p, nil)
	incompatible := codecTestStroke(t, 2, 1, DefaultHighlighter(), p, nil)
	for _, strokes := range [][]*Stroke{{one, one}, {one, two, noncontiguous}, {one, incompatible}, {one, nil}} {
		if _, err := NewSnapshot(strokes); err == nil {
			t.Fatal("NewSnapshot accepted invalid IDs or paint groups")
		}
		var output bytes.Buffer
		if err := Encode(&output, Snapshot{strokes: strokes}); err == nil || output.Len() != 0 {
			t.Fatalf("invalid snapshot produced bytes: len=%d err=%v", output.Len(), err)
		}
	}
}

func TestCodecConfiguredLimitsIncludeRaw(t *testing.T) {
	p := codecTestPoint(1, 2, 0, .5, 2)
	data := codecTestEncode(t, codecTestStroke(t, 1, 1, DefaultPen(), []Point{p, p}, []Sample{p.Sample, p.Sample}))
	exact := DecodeOptions{MaxBytes: uint64(len(data)), MaxStrokes: 1, MaxPoints: 4, MaxPointsPerStroke: 4, MaxRecordBytes: uint64(len(data) - 32)}
	if snapshot, err := Decode(bytes.NewReader(data), exact); err != nil || snapshot.Len() != 1 {
		t.Fatalf("exact budgets rejected: %v", err)
	}
	limits := []DecodeOptions{
		{MaxBytes: uint64(len(data) - 1)},
		{MaxPoints: 3},
		{MaxPointsPerStroke: 3},
		{MaxRecordBytes: uint64(len(data) - 33)},
		{MaxBytes: 1},
	}
	for _, limit := range limits {
		codecTestReject(t, data, limit)
	}
	second := codecTestStroke(t, 2, 2, DefaultPen(), []Point{p}, nil)
	two := codecTestEncode(t, codecTestStroke(t, 1, 1, DefaultPen(), []Point{p}, nil), second)
	codecTestReject(t, two, DecodeOptions{MaxStrokes: 1})
	codecTestReject(t, two, DecodeOptions{MaxPoints: 1})
	// Zero fields do not disable unrelated default budgets.
	if _, err := Decode(bytes.NewReader(data), DecodeOptions{MaxPoints: 4}); err != nil {
		t.Fatalf("per-field zero defaults: %v", err)
	}
}

func TestCodecIDsLeaveSuccessorRepresentable(t *testing.T) {
	p := []Point{codecTestPoint(0, 0, 0, .5, 1)}
	stroke := codecTestStroke(t, StrokeID(math.MaxUint64-2), PaintGroupID(math.MaxUint64-1), DefaultPen(), p, nil)
	decoded, err := Decode(bytes.NewReader(codecTestEncode(t, stroke)), DecodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := decoded.StrokeAt(0)
	next := max(uint64(got.ID()), uint64(got.PaintGroup())) + 1
	if next != math.MaxUint64 {
		t.Fatalf("maximum preserved ID lost a representable successor: %d", next)
	}
	// No wraparound ID can enter from write-side snapshots either.
	for _, edit := range []func(*Stroke){func(s *Stroke) { s.id = StrokeID(math.MaxUint64) }, func(s *Stroke) { s.group = PaintGroupID(math.MaxUint64) }} {
		bad := *stroke
		edit(&bad)
		var out bytes.Buffer
		if err := Encode(&out, Snapshot{strokes: []*Stroke{&bad}}); err == nil || out.Len() != 0 {
			t.Fatalf("exhausted ID encoded: %v", err)
		}
	}
}

func TestCodecRejectsInvalidWriteBeforeAnyBytes(t *testing.T) {
	p := codecTestPoint(1, 2, 1, .5, 2)
	valid := codecTestStroke(t, 1, 1, DefaultPen(), []Point{p}, nil)
	edits := []func(*Stroke){
		func(s *Stroke) { s.id = 0 },
		func(s *Stroke) { s.group = 0 },
		func(s *Stroke) { s.brush.Kind = BrushKind(255) },
		func(s *Stroke) { s.brush.Width = 0 },
		func(s *Stroke) { s.brush.Width = math.NaN() },
		func(s *Stroke) { s.brush.Gamma = math.Inf(1) },
		func(s *Stroke) { s.brush.MinFraction = math.Inf(-1) },
		func(s *Stroke) { s.points[0].Position.X = math.NaN() },
		func(s *Stroke) { s.points[0].Position.Y = math.Inf(1) },
		func(s *Stroke) { s.points[0].Time = math.Inf(-1) },
		func(s *Stroke) { s.points[0].Time = -1 },
		func(s *Stroke) { s.points[0].Pressure = math.NaN() },
		func(s *Stroke) { s.points[0].Pressure = 1.1 },
		func(s *Stroke) { s.points[0].TiltX = math.NaN() },
		func(s *Stroke) { s.points[0].TiltY = math.Inf(1) },
		func(s *Stroke) { s.points[0].Twist = math.Inf(-1) },
		func(s *Stroke) { s.points[0].Radius = -1 },
		func(s *Stroke) { s.points[0].Radius = math.NaN() },
		func(s *Stroke) { s.points[0].Radius = math.Inf(1) },
		func(s *Stroke) { s.points = []Point{p, codecTestPoint(2, 3, 0, .5, 2)} },
		func(s *Stroke) { s.points = nil },
		func(s *Stroke) { s.raw = []Sample{{Time: math.NaN()}} },
		func(s *Stroke) { s.raw = []Sample{{Pressure: -1}} },
		func(s *Stroke) { s.raw = []Sample{{Time: 2}, {Time: 1}} },
	}
	for i, edit := range edits {
		bad := *valid
		bad.id, bad.group = 2, 2
		bad.points = []Point{p}
		edit(&bad)
		var output bytes.Buffer
		err := Encode(&output, Snapshot{strokes: []*Stroke{valid, &bad}})
		if err == nil || output.Len() != 0 {
			t.Fatalf("invalid write case %d: bytes=%d err=%v", i, output.Len(), err)
		}
	}
}

func TestCodecEncodeEnforcesDefaultBudgets(t *testing.T) {
	p := codecTestPoint(1, 2, 0, .5, 2)
	base := codecTestStroke(t, 1, 1, DefaultPen(), []Point{p}, nil)
	// Repeated immutable data keeps the test small while exercising combined
	// modeled/raw limits and the complete preflight before writer activity.
	points := make([]Point, 100_000)
	for i := range points {
		points[i] = p
	}
	tooMany := *base
	tooMany.points, tooMany.raw = points, []Sample{p.Sample}
	var out bytes.Buffer
	tooManyStrokes := make([]*Stroke, 100_001)
	for i := range tooManyStrokes {
		tooManyStrokes[i] = base
	}
	if err := Encode(&out, Snapshot{strokes: tooManyStrokes}); err == nil || !strings.Contains(err.Error(), "stroke limit") || out.Len() != 0 {
		t.Fatalf("default stroke count limit: bytes=%d err=%v", out.Len(), err)
	}
	if err := Encode(&out, Snapshot{strokes: []*Stroke{&tooMany}}); err == nil || out.Len() != 0 {
		t.Fatalf("per-stroke default limit: bytes=%d err=%v", out.Len(), err)
	}
	strokes := make([]*Stroke, 11)
	for i := range strokes {
		s := *base
		s.id, s.group, s.points = StrokeID(i+1), PaintGroupID(i+1), points
		strokes[i] = &s
	}
	if err := Encode(&out, Snapshot{strokes: strokes}); err == nil || out.Len() != 0 {
		t.Fatalf("default total/byte limits: bytes=%d err=%v", out.Len(), err)
	}
	// 1,000,000 modeled points alone pass the point cap but exceed 64 MiB.
	if err := Encode(&out, Snapshot{strokes: strokes[:10]}); err == nil || !strings.Contains(err.Error(), "byte limit") || out.Len() != 0 {
		t.Fatalf("default encoded byte limit: bytes=%d err=%v", out.Len(), err)
	}
	// Raw records are smaller, allowing the combined document point cap to
	// be reached independently of the byte cap.
	raw := make([]Sample, 99_999)
	for i := range raw {
		raw[i] = p.Sample
	}
	for _, s := range strokes {
		s.points, s.raw = []Point{p}, raw
	}
	if err := Encode(&out, Snapshot{strokes: strokes}); err == nil || !strings.Contains(err.Error(), "point limit") || out.Len() != 0 {
		t.Fatalf("default combined document point limit: bytes=%d err=%v", out.Len(), err)
	}
}

type codecTestFailWriter struct {
	left int
	err  error
}

func (w *codecTestFailWriter) Write(p []byte) (int, error) {
	if len(p) <= w.left {
		w.left -= len(p)
		return len(p), nil
	}
	n := w.left
	w.left = 0
	return n, w.err
}

type codecTestShortWriter struct{}

func (codecTestShortWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

func TestCodecPropagatesWriterAndReaderFailures(t *testing.T) {
	p := codecTestPoint(1, 2, 0, .5, 2)
	snapshot, err := NewSnapshot([]*Stroke{codecTestStroke(t, 1, 1, DefaultPen(), []Point{p}, nil)})
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("original storage failure")
	for _, after := range []int{0, 4, 24, 159} {
		err := Encode(&codecTestFailWriter{left: after, err: failure}, snapshot)
		if !errors.Is(err, failure) {
			t.Fatalf("writer failure at %d not preserved: %v", after, err)
		}
	}
	if err := Encode(codecTestShortWriter{}, snapshot); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short writer: %v", err)
	}
	// Force a failure during buffered record output, not just final flush.
	many := make([]Point, 1000)
	for i := range many {
		many[i] = p
	}
	large, err := NewSnapshot([]*Stroke{codecTestStroke(t, 1, 1, DefaultPen(), many, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := Encode(&codecTestFailWriter{left: 33_000, err: failure}, large); !errors.Is(err, failure) {
		t.Fatalf("mid-record writer failure: %v", err)
	}
	valid := codecTestSmall(t)
	for _, cut := range []int{0, 20, 30, 60, 100, len(valid)} {
		r := io.MultiReader(bytes.NewReader(valid[:cut]), codecTestErrorReader{failure})
		snapshot, err := Decode(r, DecodeOptions{})
		if !errors.Is(err, failure) || snapshot.Len() != 0 {
			t.Fatalf("reader failure at %d: len=%d err=%v", cut, snapshot.Len(), err)
		}
	}
}

type codecTestErrorReader struct{ err error }

func (r codecTestErrorReader) Read([]byte) (int, error) { return 0, r.err }
