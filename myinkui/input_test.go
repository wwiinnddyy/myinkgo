package myinkui

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

func normalized(t *testing.T, n *pointerInput, ev ui.PointerEvent) ink.PointerInput {
	t.Helper()
	in, deliver, err := n.normalize(ev, false)
	if err != nil || !deliver {
		t.Fatalf("normalize %+v: delivered %v, error %v", ev, deliver, err)
	}
	return in
}

func TestPointerClockBasisAndFractionalHistory(t *testing.T) {
	calls := 0
	n := newPointerInput(func() float64 { calls++; return 40 + float64(calls)*.125 })
	events := []ui.PointerEvent{
		{Kind: ui.PointerPress, Time: 1234.125, Pointer: ui.PointerPen, Pressure: .2},
		{Kind: ui.PointerMove, Time: 1234.25, Pointer: ui.PointerPen, Pressure: .4},
		{Kind: ui.PointerMove, Time: 1234.5, Pointer: ui.PointerPen, Pressure: .7},
		{Kind: ui.PointerMove, Time: 0, Pointer: ui.PointerPen, Pressure: .9},
		{Kind: ui.PointerRelease, Time: 1234.625, Pointer: ui.PointerPen},
	}
	wantTimes := []float64{1234.125, 1234.25, 1234.5, 1234.5, 1234.625}
	var singles []ink.PointerInput
	for i, ev := range events {
		in := normalized(t, &n, ev)
		if in.Sample.Time != wantTimes[i] {
			t.Fatalf("sample %d time %.9f, want %.9f", i, in.Sample.Time, wantTimes[i])
		}
		singles = append(singles, in)
	}
	if calls != 0 || n.active {
		t.Fatalf("native gesture used fallback %d times or stayed active", calls)
	}
	// History is delivered through the same event entry point, without a
	// callback-time timestamp replacing its original chronological timestamps.
	batched := newPointerInput(func() float64 { t.Fatal("history read arrival clock"); return 0 })
	var history []ink.PointerInput
	for _, batch := range [][]ui.PointerEvent{events[:1], events[1:4], events[4:]} {
		for _, ev := range batch {
			history = append(history, normalized(t, &batched, ev))
		}
	}
	if !reflect.DeepEqual(singles, history) {
		t.Fatal("batch boundaries changed sample order or attributes")
	}
	// A missing timestamp on press chooses arrival time for the entire next
	// contact, even when a later event has a native timestamp.
	for i, ev := range []ui.PointerEvent{
		{Kind: ui.PointerPress, Pointer: ui.PointerMouse, Pressure: .5},
		{Kind: ui.PointerMove, Time: 999999.75, Pointer: ui.PointerMouse, Pressure: .5},
		{Kind: ui.PointerRelease, Time: 1000000, Pointer: ui.PointerMouse},
	} {
		in := normalized(t, &n, ev)
		if in.Sample.Time != 40+float64(i+1)*.125 || in.Sample.PressureKnown {
			t.Fatalf("arrival sample %d: %+v", i, in)
		}
	}
	if calls != 3 {
		t.Fatalf("arrival clock called %d times, want 3", calls)
	}
}

func TestPointerInvalidTimeKeepsContactUsable(t *testing.T) {
	n := newPointerInput(nil)
	normalized(t, &n, ui.PointerEvent{Kind: ui.PointerPress, Pointer: ui.PointerPen, Time: 10.5, Pressure: .3})
	for _, kind := range []ui.PointerEventKind{ui.PointerMove, ui.PointerRelease} {
		for _, stamp := range []float64{10.25, math.NaN(), math.Inf(1)} {
			_, deliver, err := n.normalize(ui.PointerEvent{Kind: kind, Pointer: ui.PointerPen, Time: stamp, Pressure: .4}, false)
			if !errors.Is(err, ink.ErrInvalid) || deliver || !n.active || n.last != 10.5 {
				t.Fatalf("invalid time changed contact: time %v, delivered %v, error %v, state %+v", stamp, deliver, err, n)
			}
		}
	}
	in := normalized(t, &n, ui.PointerEvent{Kind: ui.PointerMove, Pointer: ui.PointerPen, Time: 10.5, Pressure: .8})
	if in.Sample.Pressure != float64(float32(.8)) {
		t.Fatal("equal-time pressure change lost")
	}
	normalized(t, &n, ui.PointerEvent{Kind: ui.PointerRelease, Pointer: ui.PointerPen, Time: 11})
	if n.active {
		t.Fatal("valid release after errors did not finish")
	}
}

func TestPointerArrivalClockValidationAndCancellation(t *testing.T) {
	stamp := 7.25
	n := newPointerInput(func() float64 { return stamp })
	normalized(t, &n, ui.PointerEvent{Kind: ui.PointerPress})
	for _, bad := range []float64{7, math.Inf(-1), math.NaN()} {
		stamp = bad
		if _, deliver, err := n.normalize(ui.PointerEvent{Kind: ui.PointerMove, Time: 100}, false); err != ink.ErrInvalid || deliver || n.last != 7.25 {
			t.Fatalf("bad arrival %v: delivered %v, error %v, last %v", bad, deliver, err, n.last)
		}
	}
	// Cancellation has no meaningful sample and must work even if its axes or
	// clock would be invalid. It clears the basis before the next press.
	in := normalized(t, &n, ui.PointerEvent{Kind: ui.PointerCancel, Time: math.NaN(), X: float32(math.Inf(1))})
	if in.Kind != ink.Cancel || n.active || n.native {
		t.Fatalf("cancel failed: %+v, %+v", in, n)
	}
	in = normalized(t, &n, ui.PointerEvent{Kind: ui.PointerPress, Pointer: ui.PointerPen, Time: 2.125})
	if in.Sample.Time != 2.125 || !n.native {
		t.Fatal("cancel retained old clock basis")
	}
}

func TestPointerPressureAnglesButtonsAndHover(t *testing.T) {
	calls := 0
	n := newPointerInput(func() float64 { calls++; return float64(calls) })
	hover := normalized(t, &n, ui.PointerEvent{Kind: ui.PointerMove, Pointer: ui.PointerPen, Pressure: 0})
	if n.active || hover.Kind != ink.Move || calls != 0 {
		t.Fatal("hover started a contact or consumed contact time")
	}
	ev := ui.PointerEvent{Kind: ui.PointerPress, Pointer: ui.PointerPen, Time: 1, Pressure: 0, X: -3.25, Y: 8.5, TiltX: -89, TiltY: 42, Twist: 359, Mods: ui.Shift}
	in, deliver, err := n.normalize(ev, true)
	if err != nil || !deliver || !in.Sample.PressureKnown || in.Sample.Pressure != 0 || in.Sample.Position != (ink.Vec{X: -3.25, Y: 8.5}) || in.Sample.TiltX != -89 || in.Sample.TiltY != 42 || in.Sample.Twist != 359 || !in.Shift || !in.Pan || in.Device != ink.Stylus {
		t.Fatalf("pen attributes changed: %+v, %v", in, err)
	}
	for _, other := range []ui.PointerEvent{
		{Kind: ui.PointerPress, Pointer: ui.PointerMouse, Time: 900},
		{Kind: ui.PointerMove, Pointer: ui.PointerMouse, Time: 900},
		{Kind: ui.PointerRelease, Pointer: ui.PointerPen, Button: 1, Time: 900},
	} {
		if _, delivered, err := n.normalize(other, false); delivered || err != nil || n.last != 1 {
			t.Fatal("unrelated contact changed the active contact")
		}
	}
	ev.Kind, ev.Time, ev.Pressure = ui.PointerRelease, 2, 0
	in = normalized(t, &n, ev)
	if in.Kind != ink.Release || !in.Sample.PressureKnown || in.Sample.Pressure != 0 {
		t.Fatal("release state was manufactured into a pressure sample")
	}
	for _, device := range []struct {
		pointer ui.PointerType
		want    ink.Device
	}{{ui.PointerMouse, ink.Mouse}, {ui.PointerTouch, ink.Finger}} {
		in = normalized(t, &n, ui.PointerEvent{Kind: ui.PointerPress, Pointer: device.pointer, Button: 2, Time: 3, Pressure: .5})
		if in.Device != device.want || in.Button != 2 || in.Sample.PressureKnown || in.Sample.Pressure != .5 {
			t.Fatalf("fallback pressure misrepresented: %+v", in)
		}
		n.reset()
	}
	if _, delivered, err := n.normalize(ui.PointerEvent{Kind: ui.PointerPress, Button: 1}, false); delivered || err != nil || n.active {
		t.Fatal("secondary mouse button started ink")
	}
}

func TestPointerDefaultClockIsMonotonicMilliseconds(t *testing.T) {
	n := newPointerInput(nil)
	first := normalized(t, &n, ui.PointerEvent{Kind: ui.PointerPress})
	last := normalized(t, &n, ui.PointerEvent{Kind: ui.PointerRelease})
	if !validNumber(first.Sample.Time) || first.Sample.Time < 0 || last.Sample.Time < first.Sample.Time {
		t.Fatalf("default monotonic clock: first %v, last %v", first.Sample.Time, last.Sample.Time)
	}
}

func TestPointerRejectsInvalidAxesBeforeStarting(t *testing.T) {
	for _, ev := range []ui.PointerEvent{
		{X: float32(math.NaN())}, {Y: float32(math.Inf(1))},
		{Pressure: -1}, {Pressure: 2}, {Pressure: float32(math.NaN())},
		{TiltX: 91}, {TiltY: -91}, {Twist: 360}, {Twist: -1},
		{Time: math.NaN()},
	} {
		n := newPointerInput(func() float64 { t.Fatal("invalid axes read clock"); return 0 })
		ev.Kind, ev.Pointer = ui.PointerPress, ui.PointerPen
		if _, deliver, err := n.normalize(ev, false); err != ink.ErrInvalid || deliver || n.active {
			t.Fatalf("invalid axes accepted: %+v, %v", ev, err)
		}
	}
}
