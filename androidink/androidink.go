// Package androidink provides an opt-in Android low-latency wet-ink overlay
// backed by Jetpack Ink (androidx.ink InProgressStrokesView) and
// androidx.input:input-motionprediction, implementing Option A of mygo#3770.
//
// On Android, importing this package tells `mygo build` to bundle the Kotlin
// plugin named in mygo-plugin.json (minSdk 26). Wet strokes render directly in
// the low-latency native overlay while raw historical samples flow back to
// myinkgo.Editor so dry tiles, editing, undo/redo, and .myink persistence stay
// identical across all platforms.
//
// On desktops, iOS, and browsers, New returns errors.ErrUnsupported so apps can
// fall back seamlessly to myinkui's built-in wet layer.
package androidink

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

const (
	pluginID = "myinkgo_androidink"
	viewType = "myinkgo_wet_ink"
)

// Options configures initial brush and input behavior for the wet overlay.
type Options struct {
	FingerDrawing bool
}

// Overlay implements myinkui.WetOverlay using Jetpack Ink's
// InProgressStrokesView on Android.
type Overlay struct {
	view          *mygo.PluginView
	mu            sync.Mutex
	offs          []func()
	editor        *ink.Editor
	onError       func(error)
	onSample      func(myinkui.SampleInfo)
	lastTime      float64
	hasTime       bool
	lastBrushJSON string
	disposed      bool
}

// New creates an Android low-latency wet-ink overlay attached to window w.
// Non-Android platforms return errors.ErrUnsupported.
func New(w *mygo.Window, o Options) (*Overlay, error) {
	v, err := mygo.NewPluginView(w, viewType, map[string]any{
		"enabled":       true,
		"fingerDrawing": o.FingerDrawing,
	})
	if err != nil {
		return nil, err
	}
	return &Overlay{view: v}, nil
}

// Mount attaches the native wet-ink view inside the myinkui Canvas root
// container and subscribes to sample batches emitted from Android.
func (o *Overlay) Mount(editor *ink.Editor, onError func(error), onSample func(myinkui.SampleInfo)) {
	o.mu.Lock()
	o.editor = editor
	o.onError = onError
	o.onSample = onSample
	id := o.view.ID
	o.mu.Unlock()

	ui.WebView(o.view).Style(
		style.Position(style.Absolute),
		style.Left(0), style.Top(0),
		style.Width(style.Fill), style.Height(style.Fill),
	)

	offSamples := mygo.Native(pluginID).On("samples", func(data []byte) {
		var msg sampleEnvelope
		if err := json.Unmarshal(data, &msg); err != nil || msg.ID != id {
			return
		}
		o.handleSamples(msg.Samples)
	})
	offFinished := mygo.Native(pluginID).On("finished", func(data []byte) {
		var msg struct {
			ID int `json:"id"`
		}
		if json.Unmarshal(data, &msg) == nil && msg.ID == id {
			// Acknowledge once the UI thread has committed dry ink.
			go o.call("clearFinished", map[string]any{})
		}
	})
	o.mu.Lock()
	o.offs = append(o.offs, offSamples, offFinished)
	o.mu.Unlock()
}

type samplePayload struct {
	Kind          string  `json:"kind"`
	Device        string  `json:"device"`
	X             float64 `json:"x"`
	Y             float64 `json:"y"`
	Time          float64 `json:"time"`
	Pressure      float64 `json:"pressure"`
	PressureKnown bool    `json:"pressureKnown"`
	TiltX         float64 `json:"tiltX"`
	TiltY         float64 `json:"tiltY"`
	Twist         float64 `json:"twist"`
	ContactWidth  float64 `json:"contactWidth"`
	ContactHeight float64 `json:"contactHeight"`
}

type sampleEnvelope struct {
	ID      int             `json:"id"`
	Samples []samplePayload `json:"samples"`
}

func (p samplePayload) toPointerInput() (ink.PointerInput, bool) {
	var kind ink.InputKind
	switch p.Kind {
	case "press":
		kind = ink.Press
	case "move":
		kind = ink.Move
	case "release":
		kind = ink.Release
	case "cancel":
		return ink.PointerInput{Kind: ink.Cancel}, true
	default:
		return ink.PointerInput{}, false
	}
	var dev ink.Device
	switch p.Device {
	case "stylus":
		dev = ink.Stylus
	case "finger":
		dev = ink.Finger
	default:
		dev = ink.Mouse
	}
	return ink.PointerInput{
		Kind:          kind,
		Device:        dev,
		Button:        0,
		ContactWidth:  p.ContactWidth,
		ContactHeight: p.ContactHeight,
		Sample: ink.Sample{
			Position:      ink.Vec{X: p.X, Y: p.Y},
			Time:          p.Time,
			Pressure:      p.Pressure,
			PressureKnown: p.PressureKnown,
			TiltX:         p.TiltX,
			TiltY:         p.TiltY,
			Twist:         p.Twist,
		},
	}, true
}

func (o *Overlay) handleSamples(batch []samplePayload) {
	o.mu.Lock()
	editor := o.editor
	onError := o.onError
	onSample := o.onSample
	disposed := o.disposed
	o.mu.Unlock()
	if disposed || editor == nil {
		return
	}
	released := false
	for _, raw := range batch {
		in, ok := raw.toPointerInput()
		if !ok {
			continue
		}
		if err := editor.Pointer(in); err != nil {
			if onError != nil {
				onError(err)
			}
			continue
		}
		if in.Kind == ink.Cancel {
			o.mu.Lock()
			o.hasTime = false
			o.mu.Unlock()
			continue
		}
		if onSample != nil {
			delta := 0.0
			o.mu.Lock()
			if o.hasTime && in.Kind != ink.Press && in.Sample.Time >= o.lastTime {
				delta = in.Sample.Time - o.lastTime
			}
			o.lastTime = in.Sample.Time
			o.hasTime = true
			o.mu.Unlock()
			onSample(myinkui.SampleInfo{
				Input:       in,
				NativeClock: in.Sample.Time != 0,
				DeltaMS:     delta,
			})
		}
		if in.Kind == ink.Release {
			released = true
			o.mu.Lock()
			o.hasTime = false
			o.mu.Unlock()
		}
	}
	if released && o.view != nil {
		go o.call("clearFinished", map[string]any{})
	}
}

// SyncBrush updates the native wet-ink brush configuration, tool visibility,
// and zoom scale. Redundant updates are skipped.
func (o *Overlay) SyncBrush(brush ink.Brush, tool ink.Tool, fingerDrawing bool, viewportScale float64) {
	o.mu.Lock()
	if o.disposed || o.view == nil {
		o.mu.Unlock()
		return
	}
	kind := "pen"
	if brush.Kind == ink.Highlighter {
		kind = "highlighter"
	}
	tip := "round"
	if brush.Tip == ink.MarkerTip {
		tip = "marker"
	}
	argb := int32(uint32(brush.Color.A)<<24 | uint32(brush.Color.R)<<16 | uint32(brush.Color.G)<<8 | uint32(brush.Color.B))
	enabled := tool == ink.PenTool || tool == ink.HighlighterTool
	args := map[string]any{
		"enabled":       enabled,
		"fingerDrawing": fingerDrawing,
		"kind":          kind,
		"tip":           tip,
		"color":         argb,
		"width":         brush.Width,
		"scale":         viewportScale,
	}
	sigBytes, _ := json.Marshal(args)
	sig := string(sigBytes)
	if sig == o.lastBrushJSON {
		o.mu.Unlock()
		return
	}
	o.lastBrushJSON = sig
	o.mu.Unlock()
	go o.call("setBrush", args)
}

// Cancel clears any in-progress native wet stroke.
func (o *Overlay) Cancel() {
	o.mu.Lock()
	o.hasTime = false
	disposed := o.disposed
	hasView := o.view != nil
	o.mu.Unlock()
	if disposed || !hasView {
		return
	}
	go o.call("cancel", map[string]any{})
}

// Dispose unsubscribes event handlers and destroys the underlying PluginView.
func (o *Overlay) Dispose() {
	o.mu.Lock()
	if o.disposed {
		o.mu.Unlock()
		return
	}
	o.disposed = true
	offs := o.offs
	o.offs = nil
	v := o.view
	o.mu.Unlock()
	for _, off := range offs {
		off()
	}
	if v != nil {
		go mygo.Native(pluginID).Call(context.Background(), "dispose", map[string]any{"id": v.ID}, nil)
		v.Destroy()
	}
}

func (o *Overlay) call(method string, args map[string]any) {
	o.mu.Lock()
	v := o.view
	disposed := o.disposed
	o.mu.Unlock()
	if disposed || v == nil {
		return
	}
	args["id"] = v.ID
	_ = mygo.Native(pluginID).Call(context.Background(), method, args, nil)
}
