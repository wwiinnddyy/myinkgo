package myinkgo

import (
	"io"
	"iter"
	"math"
	"slices"
)

type Tool uint8

const (
	PenTool Tool = iota
	HighlighterTool
	WholeEraserTool
	PartialEraserTool
	RectangleTool
	LassoTool
	PanTool
)

type EraserBehavior uint8

const (
	FixedEraser EraserBehavior = iota
	SpeedEraser
	PressureEraser
	PalmEraser
)

// EraserFilter restricts which ink kinds an eraser gesture may affect.
type EraserFilter uint8

const (
	EraseAll EraserFilter = iota
	ErasePenOnly
	EraseHighlighterOnly
)

type Device uint8

const (
	Mouse Device = iota
	Stylus
	Finger
)

type InputKind uint8

const (
	Press InputKind = iota
	Move
	Release
	Cancel
)

// PointerInput uses element-local DIPs. Time retains one source-clock basis.
type PointerInput struct {
	Kind                        InputKind
	Sample                      Sample
	Device                      Device
	Button                      int
	Shift, Pan                  bool
	ContactWidth, ContactHeight float64 // Optional touch contact size in DIPs for PalmEraser.
}
// EraserOptions configures dynamic eraser behaviors (speed, pressure, palm).
// Zero selects defaults.
type EraserOptions struct {
	RefSpeed    float64 // Default 1200 world units/second.
	MinScale    float64 // Default 0.5, radius multiplier at zero speed/pressure.
	MaxScale    float64 // Default 2.5, radius multiplier at max speed/pressure.
	PalmMinSize float64 // Default 24 DIPs contact width/height threshold for PalmEraser.
	PalmScale   float64 // Default 3.0, maximum multiplier when contact reaches 2x PalmMinSize.
}

func (o EraserOptions) withDefaults() (EraserOptions, error) {
	if o.RefSpeed == 0 {
		o.RefSpeed = 1200
	}
	if o.MinScale == 0 {
		o.MinScale = .5
	}
	if o.MaxScale == 0 {
		o.MaxScale = 2.5
	}
	if o.PalmMinSize == 0 {
		o.PalmMinSize = 24
	}
	if o.PalmScale == 0 {
		o.PalmScale = 3.0
	}
	if !finite(o.RefSpeed) || o.RefSpeed <= 0 || !finite(o.MinScale) || o.MinScale <= 0 || !finite(o.MaxScale) || o.MaxScale < o.MinScale ||
		!finite(o.PalmMinSize) || o.PalmMinSize <= 0 || !finite(o.PalmScale) || o.PalmScale < 1 {
		return EraserOptions{}, ErrInvalid
	}
	return o, nil
}

// ViewportOptions configures zoom limits and fit margin. Zero selects defaults.
type ViewportOptions struct {
	MinScale  float64 // Default 0.1.
	MaxScale  float64 // Default 8.
	FitMargin float64 // Default 32 DIPs.
}

func (o ViewportOptions) withDefaults() (ViewportOptions, error) {
	if o.MinScale == 0 {
		o.MinScale = .1
	}
	if o.MaxScale == 0 {
		o.MaxScale = 8
	}
	if o.FitMargin == 0 {
		o.FitMargin = 32
	}
	if !finite(o.MinScale) || o.MinScale <= 0 || !finite(o.MaxScale) || o.MaxScale < o.MinScale || !finite(o.FitMargin) || o.FitMargin < 0 {
		return ViewportOptions{}, ErrInvalid
	}
	return o, nil
}

// InteractionOptions configures hit-testing tolerances and handle geometry in
// screen DIPs. Zero selects defaults.
type InteractionOptions struct {
	ClickTolerance       float64 // Default 3 screen DIPs.
	HandleHitRadius      float64 // Default 9 screen DIPs.
	RotationHandleOffset float64 // Default 28 screen DIPs.
	LassoMinSpacing      float64 // Default 1 screen DIP.
}

func (o InteractionOptions) withDefaults() (InteractionOptions, error) {
	if o.ClickTolerance == 0 {
		o.ClickTolerance = 3
	}
	if o.HandleHitRadius == 0 {
		o.HandleHitRadius = 9
	}
	if o.RotationHandleOffset == 0 {
		o.RotationHandleOffset = 28
	}
	if o.LassoMinSpacing == 0 {
		o.LassoMinSpacing = 1
	}
	if !finite(o.ClickTolerance) || o.ClickTolerance <= 0 || !finite(o.HandleHitRadius) || o.HandleHitRadius <= 0 ||
		!finite(o.RotationHandleOffset) || o.RotationHandleOffset <= 0 || !finite(o.LassoMinSpacing) || o.LassoMinSpacing <= 0 {
		return InteractionOptions{}, ErrInvalid
	}
	return o, nil
}

type EditorOptions struct {
	History        HistoryOptions
	Model          ModelOptions
	Eraser         EraserOptions
	Viewport       ViewportOptions
	Interaction    InteractionOptions
	FingerDrawing  bool
	EraserRadius   float64
	EraserBehavior EraserBehavior
	EraserFilter   EraserFilter
}

// Update distinguishes content/preview work from wet and overlay-only changes.
// Change carries immutable before/after ink for sparse cache invalidation.
type Update struct {
	Change                                    Change
	Dry, Wet, Overlay, Viewport, State, Reset bool
}
type EditorState struct {
	Tool                            Tool
	Brush                           Brush
	Viewport                        Viewport
	SelectionCount                  int
	CanUndo, CanRedo, Dirty, Active bool
}

type editorGesture struct {
	kind          Tool
	device        Device
	button        int
	start, last   Vec
	screenStart   Vec
	view          Viewport
	tx            *Transaction
	originals     map[StrokeID]*Stroke
	replacements  map[StrokeID][]*Stroke
	owners        map[StrokeID]StrokeID
	lasso         []Vec
	toggle        bool
	transform     int // 1 move, 2 scale, 3 rotate
	pivot         Vec
	radius        float64
	baseRadius    float64
	behavior      EraserBehavior
	lastInputTime float64
	hasInputTime  bool
}

// Editor owns content, selection, navigation and the single active gesture.
// Applications serialize programmatic commands through this object while a view
// is mounted. Document itself also rejects mutations during an edit transaction.
type Editor struct {
	doc              *Document
	docOff           func()
	tool             Tool
	pen, highlighter Brush
	view             Viewport
	options          EditorOptions
	radius           float64
	selection        map[StrokeID]bool
	builder          *StrokeBuilder
	tipProfile       TipProfile
	lastModelStats   ModelStats
	lastPointer      PointerInput
	hasLastPointer   bool
	gesture          *editorGesture
	cursor           Vec
	cursorValid      bool
	observers        map[uint64]func(Update)
	observerID       uint64
}

func NewEditor(snapshot Snapshot, options EditorOptions) (*Editor, error) {
	if options.EraserRadius == 0 {
		options.EraserRadius = 12
	}
	if !finite(options.EraserRadius) || options.EraserRadius <= 0 {
		return nil, ErrInvalid
	}
	if options.EraserBehavior > PalmEraser || options.EraserFilter > EraseHighlighterOnly {
		return nil, ErrInvalid
	}
	eraserOpts, err := options.Eraser.withDefaults()
	if err != nil {
		return nil, err
	}
	options.Eraser = eraserOpts
	viewportOpts, err := options.Viewport.withDefaults()
	if err != nil {
		return nil, err
	}
	options.Viewport = viewportOpts
	interactionOpts, err := options.Interaction.withDefaults()
	if err != nil {
		return nil, err
	}
	options.Interaction = interactionOpts
	if _, err := NewStrokeBuilder(DefaultPen(), options.Model); err != nil {
		return nil, err
	}
	d, err := NewDocument(snapshot, options.History)
	if err != nil {
		return nil, err
	}
	e := &Editor{doc: d, pen: DefaultPen(), highlighter: DefaultHighlighter(), view: DefaultViewport(), options: options, radius: options.EraserRadius, selection: make(map[StrokeID]bool), observers: make(map[uint64]func(Update))}
	e.bindDocument()
	return e, nil
}
func (e *Editor) bindDocument() {
	e.docOff = e.doc.Observe(func(c Change) {
		for id := range e.selection {
			if _, ok := e.doc.Stroke(id); !ok {
				delete(e.selection, id)
			}
		}
		e.emit(Update{Change: c, Dry: true, Wet: true, Overlay: true, State: true})
	})
}
func (e *Editor) emit(u Update) {
	for _, fn := range e.observers {
		fn(u)
	}
}
func (e *Editor) Observe(fn func(Update)) func() {
	e.observerID++
	id := e.observerID
	e.observers[id] = fn
	return func() { delete(e.observers, id) }
}
func (e *Editor) Document() *Document { return e.doc }
func (e *Editor) Snapshot() Snapshot  { return e.doc.Snapshot() }
func (e *Editor) Tool() Tool          { return e.tool }
func (e *Editor) Brush() Brush {
	if e.tool == HighlighterTool {
		return e.highlighter
	}
	return e.pen
}

// ModelOptions returns the settings captured by future stroke builders.
func (e *Editor) ModelOptions() ModelOptions { return e.options.Model }

// SetModelOptions validates settings for future strokes. An active builder keeps
// its captured options; changing tuning never reshapes existing or wet ink.
func (e *Editor) SetModelOptions(options ModelOptions) error {
	if _, err := NewStrokeBuilder(DefaultPen(), options); err != nil {
		return err
	}
	if e.options.Model != options {
		e.options.Model = options
		e.emit(Update{State: true})
	}
	return nil
}

func (e *Editor) Viewport() Viewport             { return e.view }
func (e *Editor) FingerDrawing() bool            { return e.options.FingerDrawing }
func (e *Editor) EraserRadius() float64          { return e.radius }
func (e *Editor) EraserBehavior() EraserBehavior { return e.options.EraserBehavior }
func (e *Editor) EraserFilter() EraserFilter     { return e.options.EraserFilter }
func (e *Editor) EraserOptions() EraserOptions   { return e.options.Eraser }

// ActiveEraserRadius returns the current eraser radius in screen DIPs,
// reflecting live speed/pressure/palm scaling during an active erase gesture.
func (e *Editor) ActiveEraserRadius() float64 {
	if e.gesture != nil && (e.gesture.kind == WholeEraserTool || e.gesture.kind == PartialEraserTool) {
		return e.gesture.radius * e.gesture.view.Scale
	}
	return e.radius
}

// SetTipProfile attaches an optional custom nib radius function for future strokes.
func (e *Editor) SetTipProfile(fn TipProfile) { e.tipProfile = fn }

// SetEraserFilter chooses which ink kinds future eraser gestures may erase.
func (e *Editor) SetEraserFilter(filter EraserFilter) error {
	if filter > EraseHighlighterOnly {
		return ErrInvalid
	}
	if filter == e.options.EraserFilter {
		return nil
	}
	e.Cancel()
	e.options.EraserFilter = filter
	e.emit(Update{Overlay: true, State: true})
	return nil
}
func (e *Editor) ViewportOptions() ViewportOptions { return e.options.Viewport }
func (e *Editor) InteractionOptions() InteractionOptions { return e.options.Interaction }
func (e *Editor) HistoryOptions() HistoryOptions { return e.doc.HistoryOptions() }
func (e *Editor) ActiveBuilder() *StrokeBuilder  { return e.builder }

// ModelStats returns the active stroke builder's stats, or the most recently
// finished stroke's stats if no stroke is currently active.
func (e *Editor) ModelStats() ModelStats {
	if e.builder != nil {
		return e.builder.Stats()
	}
	return e.lastModelStats
}

// LastPointer returns the most recently accepted PointerInput event.
func (e *Editor) LastPointer() (PointerInput, bool) { return e.lastPointer, e.hasLastPointer }

// SetEraserOptions updates speed-eraser response parameters for future gestures.
func (e *Editor) SetEraserOptions(o EraserOptions) error {
	next, err := o.withDefaults()
	if err != nil {
		return err
	}
	if next != e.options.Eraser {
		e.options.Eraser = next
		e.emit(Update{State: true})
	}
	return nil
}

// SetViewportOptions updates zoom bounds and fit margin.
func (e *Editor) SetViewportOptions(o ViewportOptions) error {
	next, err := o.withDefaults()
	if err != nil {
		return err
	}
	if next != e.options.Viewport {
		e.options.Viewport = next
		e.emit(Update{State: true})
	}
	return nil
}

// SetInteractionOptions updates hit-testing tolerances and handle geometry.
func (e *Editor) SetInteractionOptions(o InteractionOptions) error {
	next, err := o.withDefaults()
	if err != nil {
		return err
	}
	if next != e.options.Interaction {
		e.options.Interaction = next
		e.emit(Update{Overlay: true, State: true})
	}
	return nil
}

// SetHistoryOptions updates document history retention targets and trims excess.
func (e *Editor) SetHistoryOptions(o HistoryOptions) error {
	if err := e.doc.SetHistoryOptions(o); err != nil {
		return err
	}
	e.options.History = e.doc.HistoryOptions()
	e.emit(Update{State: true})
	return nil
}
func (e *Editor) ActiveBrush() Brush {
	if e.builder != nil {
		return e.builder.brush
	}
	return e.Brush()
}
func (e *Editor) Active() bool { return e.gesture != nil }
func (e *Editor) State() EditorState {
	return EditorState{e.tool, e.Brush(), e.view, len(e.selection), e.doc.CanUndo(), e.doc.CanRedo(), e.doc.Dirty(), e.Active()}
}
func (e *Editor) SetTool(t Tool) error {
	if t > PanTool {
		return ErrInvalid
	}
	if t == e.tool {
		return nil
	}
	e.Cancel()
	e.tool = t
	e.emit(Update{State: true, Overlay: true})
	return nil
}
func (e *Editor) SetBrush(b Brush) error {
	if err := b.Validate(); err != nil {
		return err
	}
	old := e.pen
	if b.Kind == Highlighter {
		old = e.highlighter
	}
	b = b.normalized()
	if old == b {
		return nil
	}
	if b.Kind == Highlighter {
		e.highlighter = b
	} else {
		e.pen = b
	}
	e.emit(Update{State: true})
	return nil
}
func (e *Editor) SetFingerDrawing(on bool) {
	if on == e.options.FingerDrawing {
		return
	}
	e.Cancel()
	e.options.FingerDrawing = on
	e.emit(Update{State: true})
}
func (e *Editor) SetEraserRadius(r float64) error {
	if !finite(r) || r <= 0 {
		return ErrInvalid
	}
	if r != e.radius {
		e.radius = r
		e.emit(Update{Overlay: true, State: true})
	}
	return nil
}

// SetEraserBehavior chooses a fixed, speed, pressure, or palm-responsive eraser
// for future gestures. Existing content and history are unaffected.
func (e *Editor) SetEraserBehavior(mode EraserBehavior) error {
	if mode > PalmEraser {
		return ErrInvalid
	}
	if mode == e.options.EraserBehavior {
		return nil
	}
	e.Cancel()
	e.options.EraserBehavior = mode
	e.emit(Update{Overlay: true, State: true})
	return nil
}
func (e *Editor) SelectionIDs() []StrokeID {
	ids := make([]StrokeID, 0, len(e.selection))
	for id := range e.selection {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
func (e *Editor) SelectionBounds() Rect {
	r := EmptyRect()
	for id := range e.selection {
		if s, ok := e.doc.ViewStroke(id); ok {
			r = r.Union(s.Bounds())
		}
	}
	return r
}
func (e *Editor) SetSelection(ids []StrokeID, toggle bool) error {
	for _, id := range ids {
		if _, ok := e.doc.Stroke(id); !ok {
			return ErrInvalid
		}
	}
	e.Cancel()
	before := e.SelectionIDs()
	if !toggle {
		clear(e.selection)
	}
	for _, id := range ids {
		if toggle && e.selection[id] {
			delete(e.selection, id)
		} else {
			e.selection[id] = true
		}
	}
	if !slices.Equal(before, e.SelectionIDs()) {
		e.emit(Update{Overlay: true, State: true})
	}
	return nil
}
func (e *Editor) ViewQuery(r Rect) []*Stroke { return e.doc.ViewQuery(r) }
func (e *Editor) MarkSaved()                 { e.doc.MarkSaved(); e.emit(Update{State: true}) }
func (e *Editor) Load(snapshot Snapshot) error {
	d, err := NewDocument(snapshot, e.options.History)
	if err != nil {
		return err
	}
	e.Cancel()
	old := e.doc.Snapshot()
	e.docOff()
	e.doc = d
	e.bindDocument()
	clear(e.selection)
	e.view = DefaultViewport()
	e.emit(Update{Change: Change{Before: old.strokes, After: snapshot.strokes}, Dry: true, Wet: true, Overlay: true, Viewport: true, State: true, Reset: true})
	return nil
}
func (e *Editor) Decode(r io.Reader, options DecodeOptions) error {
	s, err := Decode(r, options)
	if err != nil {
		return err
	}
	return e.Load(s)
}
func (e *Editor) Append(s *Stroke) (Change, error) { e.Cancel(); return e.doc.Append(s) }
func (e *Editor) Clear() (Change, error)           { e.Cancel(); return e.doc.Clear() }
func (e *Editor) DeleteSelection() (Change, error) { e.Cancel(); return e.doc.Remove(e.SelectionIDs()) }
func (e *Editor) Undo() (Change, error)            { e.Cancel(); return e.doc.Undo() }
func (e *Editor) Redo() (Change, error)            { e.Cancel(); return e.doc.Redo() }
func (e *Editor) SetViewport(v Viewport) error {
	if v.Validate() != nil {
		return ErrInvalid
	}
	if e.gesture != nil && e.gesture.kind != PanTool {
		return ErrActive
	}
	if e.view != v {
		e.view = v
		e.emit(Update{Viewport: true, Dry: true, Wet: true, Overlay: true, State: true})
	}
	return nil
}
func (e *Editor) Pan(delta Vec) error {
	if !delta.Valid() {
		return ErrInvalid
	}
	v := e.view
	v.Translation = v.Translation.Add(delta)
	return e.SetViewport(v)
}
func (e *Editor) Zoom(anchor Vec, factor float64) error {
	vo := e.options.Viewport
	v, err := e.view.ZoomAt(anchor, factor, vo.MinScale, vo.MaxScale)
	if err != nil {
		return err
	}
	return e.SetViewport(v)
}
func (e *Editor) Pinch(anchor Vec, factor float64) error {
	if e.gesture != nil {
		if e.gesture.device != Finger {
			return ErrActive
		}
		e.Cancel()
	}
	return e.Zoom(anchor, factor)
}
func (e *Editor) ResetViewport() error { return e.SetViewport(DefaultViewport()) }
func (e *Editor) Fit(size Vec) error {
	bounds := EmptyRect()
	for s := range e.doc.Strokes() {
		bounds = bounds.Union(s.Bounds())
	}
	vo := e.options.Viewport
	v, err := FitViewport(bounds, size, vo.FitMargin, vo.MinScale, vo.MaxScale)
	if err != nil {
		return err
	}
	return e.SetViewport(v)
}

// Overlay returns the current marquee/lasso in world coordinates by value.
func (e *Editor) Marquee() (Rect, bool) {
	g := e.gesture
	if g != nil && g.kind == RectangleTool && g.transform == 0 {
		return Rectangle(g.start, g.last), true
	}
	return Rect{}, false
}
func (e *Editor) Lasso() []Vec {
	if g := e.gesture; g != nil && g.kind == LassoTool && g.transform == 0 {
		return slices.Clone(g.lasso)
	}
	return nil
}

// LassoPoints borrows an iterator until the next input or cancellation.
func (e *Editor) LassoPoints() iter.Seq[Vec] {
	if g := e.gesture; g != nil && g.kind == LassoTool && g.transform == 0 {
		return slices.Values(g.lasso)
	}
	return slices.Values([]Vec(nil))
}
func (e *Editor) Cursor() (Vec, bool) { return e.cursor, e.cursorValid }

// SelectionHandles returns four corner handles and the rotation handle in local
// screen DIPs. Selection itself remains in world coordinates.
func (e *Editor) SelectionHandles() ([5]Vec, bool) {
	r := e.SelectionBounds()
	if r.Empty() {
		return [5]Vec{}, false
	}
	a, z := e.view.WorldToScreen(r.Min), e.view.WorldToScreen(r.Max)
	return [5]Vec{a, {z.X, a.Y}, z, {a.X, z.Y}, {(a.X + z.X) / 2, a.Y - e.options.Interaction.RotationHandleOffset}}, true
}
func (e *Editor) Cancel() {
	g := e.gesture
	if g == nil {
		return
	}
	var c Change
	if g.tx != nil {
		c = g.tx.Changes()
		g.tx.Cancel()
		c.Before, c.After = c.After, c.Before
		c.Preview = true
	}
	e.gesture = nil
	e.builder = nil
	e.emit(Update{Change: c, Dry: g.tx != nil, Wet: true, Overlay: true, State: true})
}
func (e *Editor) Pointer(in PointerInput) error {
	if in.Kind > Cancel || in.Device > Finger {
		return ErrInvalid
	}
	if in.Kind == Cancel {
		e.Cancel()
		return nil
	}
	if in.Sample.Validate() != nil {
		return ErrInvalid
	}
	e.cursor = in.Sample.Position
	e.cursorValid = true
	e.lastPointer = in
	e.hasLastPointer = true
	if in.Kind == Press {
		return e.press(in)
	}
	g := e.gesture
	if g == nil {
		if e.tool == WholeEraserTool || e.tool == PartialEraserTool {
			e.emit(Update{Overlay: true})
		}
		return nil
	}
	if g.device != in.Device || g.button != in.Button {
		return nil
	}
	p := g.view.ScreenToWorld(in.Sample.Position)
	if !p.Valid() {
		return ErrInvalid
	}
	if g.kind == PanTool {
		delta := in.Sample.Position.Sub(g.screenStart)
		v := g.view
		v.Translation = v.Translation.Add(delta)
		if err := e.SetViewport(v); err != nil {
			return err
		}
		if in.Kind == Release {
			e.gesture = nil
			e.emit(Update{State: true})
		}
		return nil
	}
	if e.builder != nil {
		s := in.Sample
		s.Position = p
		if in.Kind == Release {
			last, _ := e.builder.LastSample()
			s.Pressure, s.PressureKnown, s.TiltX, s.TiltY, s.Twist = last.Pressure, last.PressureKnown, last.TiltX, last.TiltY, last.Twist
		}
		if err := e.builder.Add(s); err != nil {
			return err
		}
		if in.Kind == Release {
			id, err := e.doc.NextID()
			if err != nil {
				return err
			}
			stroke, err := e.builder.Finish(id)
			if err != nil {
				return err
			}
			e.lastModelStats = e.builder.Stats()
			e.builder = nil
			e.gesture = nil
			_, err = e.doc.Append(stroke)
			return err
		}
		e.emit(Update{Wet: true})
		return nil
	}
	if g.transform != 0 {
		if err := e.previewTransform(p); err != nil {
			return err
		}
	} else if g.kind == WholeEraserTool || g.kind == PartialEraserTool {
		e.updateEraserRadius(g, p, in)
		if err := e.eraseTo(p); err != nil {
			return err
		}
	} else {
		g.last = p
		if g.kind == LassoTool && (len(g.lasso) == 0 || p.Sub(g.lasso[len(g.lasso)-1]).Length()*g.view.Scale >= e.options.Interaction.LassoMinSpacing) {
			g.lasso = append(g.lasso, p)
		}
		e.emit(Update{Overlay: true})
	}
	if in.Kind == Release {
		if g.tx != nil {
			e.gesture = nil
			_, err := g.tx.Commit()
			if err != nil {
				e.gesture = g
			}
			e.emit(Update{Overlay: true, State: true})
			return err
		}
		var ids []StrokeID
		var err error
		clickDistance := p.Sub(g.start).Length() * g.view.Scale
		if g.kind == LassoTool {
			// A closed lasso ends near its start despite traversing a large area.
			// Classify it by the traveled path, not the final endpoint distance.
			clickDistance = 0
			for i := 1; i < len(g.lasso) && clickDistance < 3; i++ {
				clickDistance += g.lasso[i].Sub(g.lasso[i-1]).Length() * g.view.Scale
			}
		}
		clickTol := e.options.Interaction.ClickTolerance
		if clickDistance < clickTol {
			candidates := e.doc.Query(Rectangle(p, p).Expand(clickTol / g.view.Scale))
			for i := len(candidates) - 1; i >= 0; i-- {
				var hit bool
				hit, err = HitStroke(candidates[i], p, clickTol/g.view.Scale)
				if hit {
					ids = []StrokeID{candidates[i].ID()}
					break
				}
			}
		} else if g.kind == RectangleTool {
			r := Rectangle(g.start, p)
			ids, err = SelectRectangle(e.doc.Query(r), r)
		} else {
			r := EmptyRect()
			for _, v := range g.lasso {
				r = r.Union(Rectangle(v, v))
			}
			ids, err = SelectLasso(e.doc.Query(r), g.lasso)
		}
		if err != nil {
			return err
		}
		e.gesture = nil
		if err = e.SetSelection(ids, g.toggle); err != nil {
			return err
		}
		e.emit(Update{Overlay: true, State: true})
	}
	return nil
}
func (e *Editor) press(in PointerInput) error {
	if e.gesture != nil {
		return nil
	}
	if in.Button != 0 && in.Button != 2 {
		return nil
	}
	g := &editorGesture{kind: e.tool, device: in.Device, button: in.Button, start: e.view.ScreenToWorld(in.Sample.Position), last: e.view.ScreenToWorld(in.Sample.Position), screenStart: in.Sample.Position, view: e.view, toggle: in.Shift, radius: e.radius / e.view.Scale, baseRadius: e.radius / e.view.Scale, behavior: e.options.EraserBehavior, lastInputTime: in.Sample.Time, hasInputTime: true}
	if !g.start.Valid() {
		return ErrInvalid
	}
	isPalmErase := (g.kind == WholeEraserTool || g.kind == PartialEraserTool) &&
		g.behavior == PalmEraser &&
		max(in.ContactWidth, in.ContactHeight) >= e.options.Eraser.PalmMinSize
	if in.Pan || in.Button == 2 || (in.Device == Finger && !e.options.FingerDrawing && !isPalmErase) {
		g.kind = PanTool
	}
	if g.kind == PanTool {
		e.gesture = g
		e.emit(Update{State: true})
		return nil
	}
	if g.kind == PenTool || g.kind == HighlighterTool {
		options := e.options.Model
		options.WorldUnitsPerDIP = 1 / e.view.Scale
		b, err := NewStrokeBuilder(e.Brush(), options)
		if err != nil {
			return err
		}
		if e.tipProfile != nil {
			b.SetTipProfile(e.tipProfile)
		}
		s := in.Sample
		s.Position = g.start
		if err = b.Add(s); err != nil {
			return err
		}
		e.builder = b
		e.gesture = g
		e.emit(Update{Wet: true, State: true})
		return nil
	}
	if g.kind == WholeEraserTool || g.kind == PartialEraserTool {
		tx, err := e.doc.Begin()
		if err != nil {
			return err
		}
		g.tx = tx
		g.replacements = make(map[StrokeID][]*Stroke)
		g.owners = make(map[StrokeID]StrokeID)
		e.updateEraserRadius(g, g.start, in)
		e.gesture = g
		if err = e.eraseTo(g.start); err != nil {
			e.Cancel()
			return err
		}
		e.emit(Update{Overlay: true, State: true})
		return nil
	}
	if !in.Shift && len(e.selection) > 0 {
		if handles, ok := e.SelectionHandles(); ok {
			for i, h := range handles {
				if h.Sub(in.Sample.Position).Length() <= e.options.Interaction.HandleHitRadius {
					g.transform = 2
					if i == 4 {
						g.transform = 3
					}
					break
				}
			}
		}
		if g.transform == 0 && e.SelectionBounds().Contains(g.start) {
			g.transform = 1
		}
		if g.transform != 0 {
			tx, err := e.doc.Begin()
			if err != nil {
				return err
			}
			g.tx = tx
			g.originals = make(map[StrokeID]*Stroke, len(e.selection))
			for id := range e.selection {
				s, _ := e.doc.Stroke(id)
				g.originals[id] = s
			}
			g.pivot = e.SelectionBounds().Center()
		}
	}
	if g.kind == LassoTool {
		g.lasso = append(g.lasso, g.start)
	}
	e.gesture = g
	e.emit(Update{Overlay: true, State: true})
	return nil
}
func (e *Editor) updateEraserRadius(g *editorGesture, p Vec, in PointerInput) {
	eo := e.options.Eraser
	timeMS := in.Sample.Time
	switch g.behavior {
	case FixedEraser:
		g.radius = g.baseRadius
	case PressureEraser:
		if in.Sample.PressureKnown {
			g.radius = g.baseRadius * lerp(eo.MinScale, eo.MaxScale, clamp(in.Sample.Pressure, 0, 1))
		} else {
			g.radius = g.baseRadius
		}
	case PalmEraser:
		contact := max(in.ContactWidth, in.ContactHeight)
		if contact >= eo.PalmMinSize {
			ratio := clamp((contact-eo.PalmMinSize)/eo.PalmMinSize, 0, 1)
			g.radius = g.baseRadius * lerp(1.5, eo.PalmScale, ratio)
		} else {
			g.radius = g.baseRadius
		}
	case SpeedEraser:
		if !g.hasInputTime || timeMS <= g.lastInputTime {
			if timeMS >= g.lastInputTime {
				g.lastInputTime = timeMS
			}
			return
		}
		dt := timeMS - g.lastInputTime
		distance := p.Sub(g.last).Length()
		speed := distance * 1000 / dt
		ratio := clamp(speed/eo.RefSpeed, 0, 1)
		g.radius = g.baseRadius * lerp(eo.MinScale, eo.MaxScale, ratio)
	}
	if timeMS >= g.lastInputTime {
		g.lastInputTime = timeMS
	}
}

func (e *Editor) eraseTo(p Vec) error {
	g := e.gesture
	mode := ErasePartial
	if g.kind == WholeEraserTool {
		mode = EraseWhole
	}
	eraser := Eraser{From: g.last, To: p, Radius: g.radius, Mode: mode}
	candidates := e.doc.ViewQuery(Rectangle(g.last, p).Expand(g.radius))
	touched := make(map[StrokeID]bool)
	var before, after []*Stroke
	for _, s := range candidates {
		owner := s.ID()
		if o, ok := g.owners[owner]; ok {
			owner = o
		}
		if touched[owner] {
			continue
		}
		touched[owner] = true
		parts, ok := g.replacements[owner]
		if !ok {
			original, found := e.doc.Stroke(owner)
			if !found {
				continue
			}
			if e.options.EraserFilter == ErasePenOnly && original.Brush().Kind != Pen ||
				e.options.EraserFilter == EraseHighlighterOnly && original.Brush().Kind != Highlighter {
				continue
			}
			parts = []*Stroke{original}
		}
		next := make([]*Stroke, 0, len(parts))
		changed := false
		for _, part := range parts {
			fragments, err := EraseStroke(part, eraser, e.doc.NextID)
			if err != nil {
				return err
			}
			if len(fragments) != 1 || fragments[0] != part {
				changed = true
			}
			next = append(next, fragments...)
		}
		if !changed {
			continue
		}
		if err := g.tx.Replace(owner, next); err != nil {
			return err
		}
		before = append(before, parts...)
		after = append(after, next...)
		g.replacements[owner] = next
		for _, part := range next {
			g.owners[part.ID()] = owner
		}
	}
	g.last = p
	if len(before) > 0 || len(after) > 0 {
		e.emit(Update{Change: Change{Before: before, After: after, Preview: true}, Dry: true, Overlay: true})
	} else {
		e.emit(Update{Overlay: true})
	}
	return nil
}
func (e *Editor) previewTransform(p Vec) error {
	g := e.gesture
	t := Transform{Pivot: g.pivot, Scale: 1}
	switch g.transform {
	case 1:
		t.Translation = p.Sub(g.start)
	case 2:
		d := g.start.Sub(g.pivot).Length()
		if d > 0 {
			t.Scale = clamp(p.Sub(g.pivot).Length()/d, .01, 100)
		}
	case 3:
		a, z := g.start.Sub(g.pivot), p.Sub(g.pivot)
		t.Rotation = math.Atan2(z.Y, z.X) - math.Atan2(a.Y, a.X)
	}
	var before, after []*Stroke
	for id, s := range g.originals {
		old, _ := e.doc.ViewStroke(id)
		next, err := TransformStroke(s, t)
		if err != nil {
			return err
		}
		if err = g.tx.Replace(id, []*Stroke{next}); err != nil {
			return err
		}
		before = append(before, old)
		after = append(after, next)
	}
	g.last = p
	e.emit(Update{Change: Change{Before: before, After: after, Preview: true}, Dry: true, Overlay: true})
	return nil
}
func (e *Editor) TransformSelection(t Transform) (Change, error) {
	e.Cancel()
	tx, err := e.doc.Begin()
	if err != nil {
		return Change{}, err
	}
	for id := range e.selection {
		s, _ := e.doc.Stroke(id)
		next, err := TransformStroke(s, t)
		if err != nil {
			tx.Cancel()
			return Change{}, err
		}
		if err = tx.Replace(id, []*Stroke{next}); err != nil {
			tx.Cancel()
			return Change{}, err
		}
	}
	change, err := tx.Commit()
	if err != nil {
		tx.Cancel()
	}
	return change, err
}
