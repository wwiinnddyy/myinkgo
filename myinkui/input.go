package myinkui

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

// pointerInput fixes the time source at contact. MyGo delivers historical and
// coalesced samples as ordinary chronological PointerEvents; none are resampled
// here. The core alone maps element DIPs into document coordinates.
type pointerInput struct {
	clock      func() float64
	active     bool
	native     bool
	last       float64
	lastNative bool
	lastDelta  float64
	pointer    ui.PointerType
	button     int
}

func newPointerInput(clock func() float64) pointerInput {
	if clock == nil {
		origin := time.Now()
		clock = func() float64 { return float64(time.Since(origin)) / float64(time.Millisecond) }
	}
	return pointerInput{clock: clock}
}

func (n *pointerInput) reset() {
	n.active, n.native, n.last = false, false, 0
}

func validNumber(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// normalize returns false for unrelated buttons/contacts. Invalid samples leave
// the previous basis and timestamp usable, including on an invalid release.
func (n *pointerInput) normalize(ev ui.PointerEvent, space bool) (ink.PointerInput, bool, error) {
	var in ink.PointerInput
	switch ev.Kind {
	case ui.PointerCancel:
		n.reset()
		return ink.PointerInput{Kind: ink.Cancel}, true, nil
	case ui.PointerPress:
		in.Kind = ink.Press
	case ui.PointerMove:
		in.Kind = ink.Move
	case ui.PointerRelease:
		in.Kind = ink.Release
	default:
		return in, false, ink.ErrInvalid
	}
	if n.active {
		if ev.Kind == ui.PointerPress || ev.Pointer != n.pointer || ev.Button != n.button {
			return in, false, nil
		}
	} else if (ev.Kind == ui.PointerPress && ev.Button != 0 && ev.Button != 2) || ev.Kind == ui.PointerRelease {
		return in, false, nil
	}
	switch ev.Pointer {
	case ui.PointerMouse:
		in.Device = ink.Mouse
	case ui.PointerPen:
		in.Device = ink.Stylus
	case ui.PointerTouch:
		in.Device = ink.Finger
	default:
		return in, false, ink.ErrInvalid
	}
	in.Button, in.Shift, in.Pan = ev.Button, ev.Mods&ui.Shift != 0, space
	in.Sample = ink.Sample{
		Position: ink.Vec{X: float64(ev.X), Y: float64(ev.Y)},
		Time:     ev.Time, Pressure: float64(ev.Pressure), PressureKnown: ev.Pointer == ui.PointerPen,
		TiltX: float64(ev.TiltX), TiltY: float64(ev.TiltY), Twist: float64(ev.Twist),
	}
	if err := in.Sample.Validate(); err != nil {
		return in, false, err
	}
	press := ev.Kind == ui.PointerPress
	native := n.native
	if press {
		native = ev.Time != 0
	}
	stamp := ev.Time
	if press || n.active {
		if !native {
			stamp = n.clock()
		} else if stamp == 0 {
			stamp = n.last
		}
		if !validNumber(stamp) || !press && stamp < n.last {
			return in, false, ink.ErrInvalid
		}
	}
	in.Sample.Time = stamp
	if press {
		n.active, n.native, n.pointer, n.button = true, native, ev.Pointer, ev.Button
		n.lastNative, n.lastDelta = native, 0
	} else if n.active {
		n.lastNative, n.lastDelta = native, stamp-n.last
	} else {
		n.lastNative, n.lastDelta = ev.Time != 0, 0
	}
	if n.active {
		n.last = stamp
	}
	if ev.Kind == ui.PointerRelease {
		n.reset()
	}
	return in, true, nil
}
