package myinkgo

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// DecodeOptions limits untrusted input before allocating stroke or point storage.
// Each zero field independently selects its default. Point limits count modeled
// points and raw provenance samples together, including the per-stroke limit.
// Larger limits permit larger files on read; Encode always uses the defaults.
// MaxRecordBytes excludes the record's eight-byte length prefix.
type DecodeOptions struct {
	MaxBytes           uint64 // Default: 64 MiB, including the file header.
	MaxStrokes         uint64 // Default: 100,000.
	MaxPoints          uint64 // Default: 1,000,000, modeled and raw combined.
	MaxPointsPerStroke uint64 // Default: 100,000, modeled and raw combined.
	MaxRecordBytes     uint64 // Default: 64 MiB.
}

const (
	codecMagic            = "MYINKGO\x00"
	codecHeaderBytes      = uint64(24)
	codecRecordBaseBytes  = uint64(56)
	codecSampleBytes      = uint64(64)
	codecPointBytes       = uint64(72)
	codecExtensionBytes   = uint64(12)
	codecRawExtension      = uint16(1)
	codecNibExtension      = uint16(2)
	codecDynamicsExtension = uint16(3)
	codecDynamicsSize      = uint64(18)
	codecStyleExtension    = uint16(4)
	codecStyleSize         = uint64(34)
	codecMandatory         = uint16(1)
	codecDefaultBytes     = uint64(64 << 20)
	codecDefaultStrokes   = uint64(100_000)
	codecDefaultPoints    = uint64(1_000_000)
	codecDefaultPerStroke = uint64(100_000)
)

// The original MYINKGO version-1 format uses little-endian integers and exact
// IEEE-754 binary64 values, with no architecture-dependent padding:
//
//   Header: magic[8], major u16 (1), minor u16 (0), flags u32 (0), strokes u64.
//   Each record: byteLength u64, followed by exactly byteLength bytes:
//     strokeID u64, paintGroupID u64;
//     kind u8, smoothing u8, missingPressure u8, reserved u8 (0), RGBA[4];
//     width f64, minimumRadiusFraction f64, pressureGamma f64;
//     modeledPointCount u64, modeled points[modeledPointCount];
//     zero or more extension blocks, through the end of the record.
//   A sample is x, y, time, pressure, tiltX, tiltY, twist (seven f64s),
//     pressureKnown u8 (0 or 1), reserved[7] (all zero). A modeled point is
//     one sample followed by radius f64. These radii, not brush pressure
//     simulation, are the rendering authority.
//   An extension is tag u16, flags u16, payloadBytes u64, payload[payloadBytes].
//     Flag bit 0 means mandatory; all other flag bits are reserved. Tag 1 is
//     optional raw provenance: count u64, then count samples. Tag 2 is the
//     optional nib metadata extension: tip u8, angle f64, aspect f64. Both
//     occur at most once. Tag 0 is reserved. Unknown optional tags are skipped;
//     unknown mandatory tags are rejected. Future minor versions may add
//     optional extensions but cannot change the understood fixed layout.
//
// No geometry revision, derived bounds, history, selection, viewport or cache
// data is stored. IDs and paint groups survive exactly, including groups whose
// original stroke was erased. The maximum uint64 ID is invalid, leaving the
// next document-local ID representable when an editor installs the snapshot.

func (o DecodeOptions) defaults() DecodeOptions {
	if o.MaxBytes == 0 {
		o.MaxBytes = codecDefaultBytes
	}
	if o.MaxStrokes == 0 {
		o.MaxStrokes = codecDefaultStrokes
	}
	if o.MaxPoints == 0 {
		o.MaxPoints = codecDefaultPoints
	}
	if o.MaxPointsPerStroke == 0 {
		o.MaxPointsPerStroke = codecDefaultPerStroke
	}
	if o.MaxRecordBytes == 0 {
		o.MaxRecordBytes = codecDefaultBytes
	}
	return o
}

func codecInvalid(reason string) error {
	return fmt.Errorf("%w: codec %s", ErrInvalid, reason)
}

// Encode writes a deterministic version-1 document. It validates the complete
// snapshot and default decoder budgets before writing any bytes. Writer errors
// can still leave partial output; filesystem replacement belongs to the caller.
func Encode(w io.Writer, snapshot Snapshot) error {
	limits := (DecodeOptions{}).defaults()
	if uint64(len(snapshot.strokes)) > limits.MaxStrokes {
		return codecInvalid("stroke limit exceeded")
	}
	if _, err := NewSnapshot(snapshot.strokes); err != nil {
		return err
	}
	totalBytes, totalPoints := codecHeaderBytes, uint64(0)
	for _, s := range snapshot.strokes {
		points := uint64(len(s.points)) + uint64(len(s.raw))
		if points > limits.MaxPointsPerStroke || points > limits.MaxPoints-totalPoints {
			return codecInvalid("point limit exceeded")
		}
		totalPoints += points
		// Point counts have already been limited, so these products cannot
		// overflow. The subtraction checks keep cumulative sizes bounded.
		size := codecRecordSize(s)
		if size > limits.MaxRecordBytes || totalBytes > limits.MaxBytes-8 || size > limits.MaxBytes-totalBytes-8 {
			return codecInvalid("encoded byte limit exceeded")
		}
		totalBytes += 8 + size
	}

	out := bufio.NewWriterSize(w, 32<<10)
	var header [24]byte
	copy(header[:8], codecMagic)
	binary.LittleEndian.PutUint16(header[8:10], 1)
	binary.LittleEndian.PutUint64(header[16:24], uint64(len(snapshot.strokes)))
	if _, err := out.Write(header[:]); err != nil {
		return err
	}
	for _, s := range snapshot.strokes {
		var fixed [64]byte
		binary.LittleEndian.PutUint64(fixed[:8], codecRecordSize(s))
		binary.LittleEndian.PutUint64(fixed[8:16], uint64(s.id))
		binary.LittleEndian.PutUint64(fixed[16:24], uint64(s.group))
		fixed[24], fixed[25], fixed[26] = byte(s.brush.Kind), byte(s.brush.Smoothing), byte(s.brush.MissingPressure)
		fixed[28], fixed[29], fixed[30], fixed[31] = s.brush.Color.R, s.brush.Color.G, s.brush.Color.B, s.brush.Color.A
		codecPutFloat(fixed[32:40], s.brush.Width)
		codecPutFloat(fixed[40:48], s.brush.MinFraction)
		codecPutFloat(fixed[48:56], s.brush.Gamma)
		binary.LittleEndian.PutUint64(fixed[56:64], uint64(len(s.points)))
		if _, err := out.Write(fixed[:]); err != nil {
			return err
		}
		var point [72]byte
		for _, p := range s.points {
			codecPutSample(point[:64], p.Sample)
			codecPutFloat(point[64:72], p.Radius)
			if _, err := out.Write(point[:]); err != nil {
				return err
			}
		}
		if s.brush.hasNonDefaultNib() {
			var extension [12]byte
			binary.LittleEndian.PutUint16(extension[:2], codecNibExtension)
			binary.LittleEndian.PutUint64(extension[4:12], 17)
			if _, err := out.Write(extension[:]); err != nil {
				return err
			}
			var nib [17]byte
			nib[0] = byte(s.brush.Tip)
			codecPutFloat(nib[1:9], s.brush.NibAngle)
			codecPutFloat(nib[9:17], s.brush.NibAspect)
			if _, err := out.Write(nib[:]); err != nil {
				return err
			}
		}
		if s.brush.hasNonDefaultDynamics() {
			var extension [12]byte
			binary.LittleEndian.PutUint16(extension[:2], codecDynamicsExtension)
			binary.LittleEndian.PutUint64(extension[4:12], codecDynamicsSize)
			if _, err := out.Write(extension[:]); err != nil {
				return err
			}
			var dyn [18]byte
			codecPutFloat(dyn[0:8], s.brush.TiltWidthGain)
			if s.brush.TiltAffectsAngle {
				dyn[8] |= 1
			}
			if s.brush.TwistAffectsAngle {
				dyn[8] |= 2
			}
			if _, err := out.Write(dyn[:]); err != nil {
				return err
			}
		}
		if s.brush.hasNonDefaultStyle() {
			var extension [12]byte
			binary.LittleEndian.PutUint16(extension[:2], codecStyleExtension)
			binary.LittleEndian.PutUint64(extension[4:12], codecStyleSize)
			if _, err := out.Write(extension[:]); err != nil {
				return err
			}
			var st [34]byte
			codecPutFloat(st[0:8], s.brush.TaperStart)
			codecPutFloat(st[8:16], s.brush.TaperEnd)
			codecPutFloat(st[16:24], s.brush.VelocityWidth)
			codecPutFloat(st[24:32], s.brush.TiltAspectGain)
			st[32] = byte(s.brush.CapStyle)
			if _, err := out.Write(st[:]); err != nil {
				return err
			}
		}
		if len(s.raw) != 0 {
			var extension [20]byte
			binary.LittleEndian.PutUint16(extension[:2], codecRawExtension)
			binary.LittleEndian.PutUint64(extension[4:12], 8+codecSampleBytes*uint64(len(s.raw)))
			binary.LittleEndian.PutUint64(extension[12:20], uint64(len(s.raw)))
			if _, err := out.Write(extension[:]); err != nil {
				return err
			}
			for _, sample := range s.raw {
				codecPutSample(point[:64], sample)
				if _, err := out.Write(point[:64]); err != nil {
					return err
				}
			}
		}
	}
	return out.Flush()
}

func codecRecordSize(s *Stroke) uint64 {
	n := codecRecordBaseBytes + uint64(len(s.points))*codecPointBytes
	if s.brush.hasNonDefaultNib() {
		n += codecExtensionBytes + 17
	}
	if s.brush.hasNonDefaultDynamics() {
		n += codecExtensionBytes + codecDynamicsSize
	}
	if s.brush.hasNonDefaultStyle() {
		n += codecExtensionBytes + codecStyleSize
	}
	if len(s.raw) != 0 {
		n += codecExtensionBytes + 8 + uint64(len(s.raw))*codecSampleBytes
	}
	return n
}

func codecPutFloat(dst []byte, f float64) {
	binary.LittleEndian.PutUint64(dst, math.Float64bits(f))
}

func codecFloat(src []byte) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(src))
}

func codecPutSample(dst []byte, s Sample) {
	codecPutFloat(dst[0:8], s.Position.X)
	codecPutFloat(dst[8:16], s.Position.Y)
	codecPutFloat(dst[16:24], s.Time)
	codecPutFloat(dst[24:32], s.Pressure)
	codecPutFloat(dst[32:40], s.TiltX)
	codecPutFloat(dst[40:48], s.TiltY)
	codecPutFloat(dst[48:56], s.Twist)
	clear(dst[56:64])
	if s.PressureKnown {
		dst[56] = 1
	}
}

func codecSample(src []byte) (Sample, error) {
	if src[56] > 1 {
		return Sample{}, codecInvalid("invalid pressure availability")
	}
	for _, b := range src[57:64] {
		if b != 0 {
			return Sample{}, codecInvalid("sample reserved bytes are nonzero")
		}
	}
	return Sample{
		Position: Vec{codecFloat(src[0:8]), codecFloat(src[8:16])},
		Time:     codecFloat(src[16:24]), Pressure: codecFloat(src[24:32]),
		TiltX: codecFloat(src[32:40]), TiltY: codecFloat(src[40:48]), Twist: codecFloat(src[48:56]),
		PressureKnown: src[56] != 0,
	}, nil
}

// Decode reads one complete bounded document, requiring EOF after its records.
// Errors return an empty snapshot, never partially decoded content. Future major
// versions, reserved flags and unknown mandatory data are rejected. The caller
// installs the result atomically and allocates new IDs above all stroke/group IDs.
func Decode(r io.Reader, options DecodeOptions) (Snapshot, error) {
	limits := options.defaults()
	in := codecInput{reader: r, left: limits.MaxBytes}
	var header [24]byte
	if err := in.read(header[:]); err != nil {
		return Snapshot{}, fmt.Errorf("myinkgo: decode header: %w", err)
	}
	if string(header[:8]) != codecMagic {
		return Snapshot{}, codecInvalid("bad magic")
	}
	if binary.LittleEndian.Uint16(header[8:10]) != 1 {
		return Snapshot{}, codecInvalid("unsupported major version")
	}
	if binary.LittleEndian.Uint32(header[12:16]) != 0 {
		return Snapshot{}, codecInvalid("unsupported header flags")
	}
	count := binary.LittleEndian.Uint64(header[16:24])
	// Every valid record has a prefix, fixed fields and at least one point.
	// Check the byte budget as well as the count before allocating references.
	if count > limits.MaxStrokes || count > codecMaxInt()/8 || count > in.left/(8+codecRecordBaseBytes+codecPointBytes) {
		return Snapshot{}, codecInvalid("stroke count exceeds budget")
	}
	strokes := make([]*Stroke, 0, int(count))
	pointsLeft := limits.MaxPoints
	for i := range count {
		var sizeBytes [8]byte
		if err := in.read(sizeBytes[:]); err != nil {
			return Snapshot{}, fmt.Errorf("myinkgo: decode record length: %w", err)
		}
		size := binary.LittleEndian.Uint64(sizeBytes[:])
		if size < codecRecordBaseBytes+codecPointBytes || size > limits.MaxRecordBytes || size > in.left {
			return Snapshot{}, codecInvalid("record size exceeds budget or is too small")
		}
		record := codecRecordInput{input: &in, left: size}
		s, err := codecReadStroke(&record, limits, &pointsLeft)
		if err != nil {
			return Snapshot{}, fmt.Errorf("myinkgo: decode stroke %d: %w", i, err)
		}
		strokes = append(strokes, s)
	}
	// Even an exactly-full budget must be followed by EOF. Reading a single
	// probe byte cannot allocate unbounded trailing data or accept it silently.
	var probe [1]byte
	if n, err := io.ReadFull(r, probe[:]); n != 0 {
		return Snapshot{}, codecInvalid("trailing data")
	} else if err != io.EOF {
		return Snapshot{}, fmt.Errorf("myinkgo: decode end: %w", err)
	}
	return NewSnapshot(strokes)
}

func codecMaxInt() uint64 { return uint64(^uint(0) >> 1) }

// codecInput and codecRecordInput check uint64 budgets without converting
// attacker-controlled lengths to int or int64. Only validated point counts are
// converted to allocation sizes, also bounded by the element size on this host.
type codecInput struct {
	reader io.Reader
	left   uint64
}

func (in *codecInput) read(dst []byte) error {
	if uint64(len(dst)) > in.left {
		return codecInvalid("byte limit exceeded")
	}
	n, err := io.ReadFull(in.reader, dst)
	in.left -= uint64(n)
	return err
}

type codecRecordInput struct {
	input *codecInput
	left  uint64
}

func (in *codecRecordInput) read(dst []byte) error {
	if uint64(len(dst)) > in.left {
		return codecInvalid("record length mismatch")
	}
	in.left -= uint64(len(dst))
	return in.input.read(dst)
}

func (in *codecRecordInput) skip(size uint64) error {
	if size > in.left {
		return codecInvalid("extension length mismatch")
	}
	var scratch [4096]byte
	for size != 0 {
		n := min(size, uint64(len(scratch)))
		if err := in.read(scratch[:int(n)]); err != nil {
			return err
		}
		size -= n
	}
	return nil
}

func codecReadStroke(in *codecRecordInput, limits DecodeOptions, pointsLeft *uint64) (*Stroke, error) {
	var fixed [56]byte
	if err := in.read(fixed[:]); err != nil {
		return nil, err
	}
	id, group := StrokeID(binary.LittleEndian.Uint64(fixed[0:8])), PaintGroupID(binary.LittleEndian.Uint64(fixed[8:16]))
	brush := Brush{
		Kind: BrushKind(fixed[16]), Smoothing: Smoothing(fixed[17]), MissingPressure: MissingPressure(fixed[18]),
		Tip: RoundTip, NibAspect: 1,
		Color: Color{fixed[20], fixed[21], fixed[22], fixed[23]},
		Width: codecFloat(fixed[24:32]), MinFraction: codecFloat(fixed[32:40]), Gamma: codecFloat(fixed[40:48]),
	}
	if fixed[19] != 0 {
		return nil, codecInvalid("style reserved byte is nonzero")
	}
	if err := brush.Validate(); err != nil {
		return nil, err
	}
	count := binary.LittleEndian.Uint64(fixed[48:56])
	if count == 0 || count > limits.MaxPointsPerStroke || count > *pointsLeft || count > in.left/codecPointBytes || count > codecMaxInt()/codecPointBytes {
		return nil, codecInvalid("modeled point count exceeds budget")
	}
	*pointsLeft -= count
	points := make([]Point, int(count))
	var point [72]byte
	for i := range points {
		if err := in.read(point[:]); err != nil {
			return nil, err
		}
		s, err := codecSample(point[:64])
		if err != nil {
			return nil, err
		}
		points[i] = Point{Sample: s, Radius: codecFloat(point[64:72])}
	}
	var raw []Sample
	rawSeen := false
	nibSeen := false
	dynSeen := false
	styleSeen := false
	for in.left != 0 {
		var extension [12]byte
		if err := in.read(extension[:]); err != nil {
			return nil, err
		}
		tag := binary.LittleEndian.Uint16(extension[:2])
		flags := binary.LittleEndian.Uint16(extension[2:4])
		size := binary.LittleEndian.Uint64(extension[4:12])
		if tag == 0 || flags & ^codecMandatory != 0 || size > in.left {
			return nil, codecInvalid("invalid extension header")
		}
		if tag == codecNibExtension {
			if nibSeen || size != 17 {
				return nil, codecInvalid("duplicate or malformed nib extension")
			}
			nibSeen = true
			var nib [17]byte
			if err := in.read(nib[:]); err != nil {
				return nil, err
			}
			brush.Tip = TipKind(nib[0])
			brush.NibAngle = codecFloat(nib[1:9])
			brush.NibAspect = codecFloat(nib[9:17])
			if err := brush.Validate(); err != nil {
				return nil, err
			}
			continue
		}
		if tag == codecDynamicsExtension {
			if dynSeen || size != codecDynamicsSize {
				return nil, codecInvalid("duplicate or malformed dynamics extension")
			}
			dynSeen = true
			var dyn [18]byte
			if err := in.read(dyn[:]); err != nil {
				return nil, err
			}
			if dyn[8]&^3 != 0 {
				return nil, codecInvalid("invalid dynamics flags")
			}
			for _, b := range dyn[9:18] {
				if b != 0 {
					return nil, codecInvalid("dynamics reserved bytes are nonzero")
				}
			}
			brush.TiltWidthGain = codecFloat(dyn[0:8])
			brush.TiltAffectsAngle = dyn[8]&1 != 0
			brush.TwistAffectsAngle = dyn[8]&2 != 0
			if err := brush.Validate(); err != nil {
				return nil, err
			}
			continue
		}
		if tag == codecStyleExtension {
			if styleSeen || size != codecStyleSize {
				return nil, codecInvalid("duplicate or malformed style extension")
			}
			styleSeen = true
			var st [34]byte
			if err := in.read(st[:]); err != nil {
				return nil, err
			}
			if st[33] != 0 {
				return nil, codecInvalid("style extension reserved byte is nonzero")
			}
			brush.TaperStart = codecFloat(st[0:8])
			brush.TaperEnd = codecFloat(st[8:16])
			brush.VelocityWidth = codecFloat(st[16:24])
			brush.TiltAspectGain = codecFloat(st[24:32])
			brush.CapStyle = CapStyle(st[32])
			if err := brush.Validate(); err != nil {
				return nil, err
			}
			continue
		}
		if tag != codecRawExtension {
			if flags&codecMandatory != 0 {
				return nil, codecInvalid("unknown mandatory extension")
			}
			if err := in.skip(size); err != nil {
				return nil, err
			}
			continue
		}
		if rawSeen || size < 8 {
			return nil, codecInvalid("duplicate or malformed raw provenance")
		}
		rawSeen = true
		var rawCountBytes [8]byte
		if err := in.read(rawCountBytes[:]); err != nil {
			return nil, err
		}
		rawCount := binary.LittleEndian.Uint64(rawCountBytes[:])
		// Division/remainder checks precede multiplication and allocation.
		if (size-8)%codecSampleBytes != 0 || rawCount != (size-8)/codecSampleBytes || rawCount > limits.MaxPointsPerStroke-count || rawCount > *pointsLeft || rawCount > codecMaxInt()/codecSampleBytes {
			return nil, codecInvalid("raw sample count exceeds budget or length")
		}
		*pointsLeft -= rawCount
		raw = make([]Sample, int(rawCount))
		for i := range raw {
			if err := in.read(point[:64]); err != nil {
				return nil, err
			}
			s, err := codecSample(point[:64])
			if err != nil {
				return nil, err
			}
			raw[i] = s
		}
	}
	if err := validateStroke(id, group, brush, points, raw); err != nil {
		return nil, err
	}
	return ownedStroke(id, group, brush, points, raw), nil
}
