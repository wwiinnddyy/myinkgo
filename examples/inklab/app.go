package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

type cacheLimits struct{ Dry, Wet int64 }

type modelField struct {
	key, label, format string
	lo, hi, step       float64
	get                func(ink.ModelOptions) float64
	set                func(*ink.ModelOptions, float64)
}

type modelControl struct {
	modelField
	value *ui.Signal[float64]
}

var modelFields = [...]modelField{
	{"wobble-slow", "低速抖动滤波", "%.1f ms", .5, 40, .5,
		func(m ink.ModelOptions) float64 { return m.WobbleSlowMS }, func(m *ink.ModelOptions, v float64) { m.WobbleSlowMS = v }},
	{"wobble-fast", "高速抖动滤波", "%.1f ms", .5, 20, .5,
		func(m ink.ModelOptions) float64 { return m.WobbleFastMS }, func(m *ink.ModelOptions, v float64) { m.WobbleFastMS = v }},
	{"spring-slow", "低速弹簧响应", "%.1f ms", .5, 40, .5,
		func(m ink.ModelOptions) float64 { return m.SpringSlowMS }, func(m *ink.ModelOptions, v float64) { m.SpringSlowMS = v }},
	{"spring-fast", "高速弹簧响应", "%.1f ms", .5, 20, .5,
		func(m ink.ModelOptions) float64 { return m.SpringFastMS }, func(m *ink.ModelOptions, v float64) { m.SpringFastMS = v }},
	{"adaptive-speed", "速度自适应阈值", "%.0f DIP/s", 50, 1500, 25,
		func(m ink.ModelOptions) float64 { return m.AdaptiveSpeed }, func(m *ink.ModelOptions, v float64) { m.AdaptiveSpeed = v }},
	{"sample-rate", "模型采样率", "%.0f Hz", 60, 960, 30,
		func(m ink.ModelOptions) float64 { return m.SampleRate }, func(m *ink.ModelOptions, v float64) { m.SampleRate = v }},
	{"missing-response", "无压感宽度响应", "%.0f ms", 1, 100, 1,
		func(m ink.ModelOptions) float64 { return m.MissingPressureResponseMS }, func(m *ink.ModelOptions, v float64) { m.MissingPressureResponseMS = v }},
}

type labApp struct {
	editor                                          *ink.Editor
	canvas                                          ui.Element
	liveStats                                       *myinkui.Stats
	state                                           *ui.Signal[ink.EditorState]
	tab                                             *ui.Signal[int]
	limits                                          *ui.Signal[cacheLimits]
	stats                                           *ui.Signal[myinkui.Stats]
	status                                          *ui.Signal[string]
	errorText                                       *ui.Signal[string]
	notice                                          *ui.Signal[string]
	colorHex                                        *ui.Signal[string]
	width, opacity, minimumPressure, gamma          *ui.Signal[float64]
	nibAngle, nibAspect, eraser                     *ui.Signal[float64]
	dryMiB, wetMiB                                  *ui.Signal[float64]
	smoothing, constantFallback, retainRaw, fingers *ui.Signal[bool]
	tip                                             *ui.Signal[ink.TipKind]
	eraserBehavior                                  *ui.Signal[ink.EraserBehavior]
	renderMode                                      *ui.Signal[myinkui.RenderMode]
	model                                           []modelControl
}

func defaultModelOptions() ink.ModelOptions {
	return ink.ModelOptions{
		WobbleSlowMS: 12, WobbleFastMS: 2, SpringSlowMS: 12, SpringFastMS: 6,
		AdaptiveSpeed: 300, SampleRate: 240, MissingPressureResponseMS: 24,
	}
}

func newLabApp() (*labApp, error) {
	model := defaultModelOptions()
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{Model: model, FingerDrawing: true})
	if err != nil {
		return nil, err
	}
	a := &labApp{
		editor: e, state: ui.NewSignal(e.State()), tab: ui.NewSignal(0),
		limits: ui.NewSignal(cacheLimits{64 << 20, 16 << 20}), stats: ui.NewSignal(myinkui.Stats{}),
		status: ui.NewSignal(""), errorText: ui.NewSignal(""), notice: ui.NewSignal("参数立即用于后续笔迹；现有笔迹不会被重塑。"), colorHex: ui.NewSignal(""),
		width: ui.NewSignal(e.Brush().Width), opacity: ui.NewSignal(float64(e.Brush().Color.A)), minimumPressure: ui.NewSignal(e.Brush().MinFraction), gamma: ui.NewSignal(e.Brush().Gamma),
		nibAngle: ui.NewSignal(float64(0)), nibAspect: ui.NewSignal(float64(1)), eraser: ui.NewSignal(e.EraserRadius()), dryMiB: ui.NewSignal(float64(64)), wetMiB: ui.NewSignal(float64(16)),
		smoothing: ui.NewSignal(true), constantFallback: ui.NewSignal(false), retainRaw: ui.NewSignal(false), fingers: ui.NewSignal(true),
		tip: ui.NewSignal(ink.RoundTip), eraserBehavior: ui.NewSignal(ink.FixedEraser), renderMode: ui.NewSignal(myinkui.RenderWetDrySeparated),
	}
	for _, field := range modelFields {
		a.model = append(a.model, modelControl{modelField: field, value: ui.NewSignal(field.get(model))})
	}
	a.refresh()
	return a, nil
}

func (a *labApp) refresh() {
	state := a.editor.State()
	a.state.Set(state)
	b := state.Brush
	a.width.Set(b.Width)
	a.opacity.Set(float64(b.Color.A))
	a.minimumPressure.Set(b.MinFraction)
	a.gamma.Set(b.Gamma)
	a.tip.Set(b.Tip)
	a.nibAngle.Set(b.NibAngle)
	a.nibAspect.Set(effectiveNibAspect(b))
	a.colorHex.Set(fmt.Sprintf("#%02X%02X%02X", b.Color.R, b.Color.G, b.Color.B))
	a.smoothing.Set(b.Smoothing == ink.SmoothingNatural)
	a.constantFallback.Set(b.MissingPressure == ink.ConstantPressure)
	a.eraser.Set(a.editor.EraserRadius())
	a.eraserBehavior.Set(a.editor.EraserBehavior())
	a.fingers.Set(a.editor.FingerDrawing())
	m := a.editor.ModelOptions()
	a.retainRaw.Set(m.RetainRaw)
	for _, control := range a.model {
		control.value.Set(control.get(m))
	}
	a.status.Set(fmt.Sprintf("%d 笔墨迹 · %d 项选中 · %.0f%%", a.editor.Document().Len(), state.SelectionCount, state.Viewport.Scale*100))
}

func effectiveNibAspect(b ink.Brush) float64 {
	if b.NibAspect == 0 {
		return 1
	}
	return b.NibAspect
}

func (a *labApp) report(err error) {
	if err != nil {
		a.errorText.Set(err.Error())
	} else {
		a.errorText.Set("")
	}
}

func (a *labApp) applyBrush() {
	b := a.editor.Brush()
	b.Width, b.MinFraction, b.Gamma = a.width.Peek(), a.minimumPressure.Peek(), a.gamma.Peek()
	b.Color.A = uint8(math.Round(a.opacity.Peek()))
	b.Tip, b.NibAngle, b.NibAspect = a.tip.Peek(), a.nibAngle.Peek(), a.nibAspect.Peek()
	b.Smoothing = ink.SmoothingOff
	if a.smoothing.Peek() {
		b.Smoothing = ink.SmoothingNatural
	}
	b.MissingPressure = ink.SpeedPressure
	if a.constantFallback.Peek() {
		b.MissingPressure = ink.ConstantPressure
	}
	a.report(a.editor.SetBrush(b))
}

func (a *labApp) applyModel() {
	m := a.editor.ModelOptions()
	for _, control := range a.model {
		control.set(&m, control.value.Peek())
	}
	m.RetainRaw = a.retainRaw.Peek()
	a.report(a.editor.SetModelOptions(m))
}

func (a *labApp) applyColor() {
	text := strings.TrimPrefix(strings.TrimSpace(a.colorHex.Peek()), "#")
	color, err := strconv.ParseUint(text, 16, 32)
	if err != nil || len(text) != 6 {
		a.report(fmt.Errorf("请输入六位 RGB 颜色，例如 #2563EB"))
		return
	}
	b := a.editor.Brush()
	b.Color.R, b.Color.G, b.Color.B = uint8(color>>16), uint8(color>>8), uint8(color)
	a.report(a.editor.SetBrush(b))
}

func (a *labApp) useBrushPreset(preset int) {
	brush := ink.DefaultPen()
	tool := ink.PenTool
	switch preset {
	case 0: // pressure-sensitive round fountain pen
	case 1: // finely tapered pencil
		brush.Width, brush.MinFraction, brush.Gamma = 5, .025, 1.7
		brush.Color = ink.Color{R: 45, G: 52, B: 63, A: 255}
	case 2: // broad diagonal chisel calligraphy nib
		brush.Width, brush.MinFraction, brush.Gamma = 18, .25, .8
		brush.Tip, brush.NibAngle, brush.NibAspect = ink.ChiselTip, 45, .14
	case 3: // constant-width round marker
		brush.Width, brush.MinFraction, brush.Gamma = 14, 1, 1
		brush.Tip, brush.Color = ink.MarkerTip, ink.Color{R: 34, G: 90, B: 178, A: 255}
		brush.Smoothing = ink.SmoothingOff
	case 4:
		brush, tool = ink.DefaultHighlighter(), ink.HighlighterTool
	default:
		return
	}
	if err := a.editor.SetBrush(brush); err != nil {
		a.report(err)
		return
	}
	a.report(a.editor.SetTool(tool))
}

func (a *labApp) setTip(tip ink.TipKind) {
	a.tip.Set(tip)
	a.applyBrush()
}

func (a *labApp) setEraserBehavior(mode ink.EraserBehavior) {
	a.report(a.editor.SetEraserBehavior(mode))
}

func (a *labApp) setEraserRadius(radius float64) {
	a.eraser.Set(radius)
	a.report(a.editor.SetEraserRadius(radius))
}

func (a *labApp) preset(level int) {
	m := defaultModelOptions()
	m.RetainRaw = a.editor.ModelOptions().RetainRaw
	switch level {
	case 0:
		m.WobbleSlowMS, m.WobbleFastMS, m.SpringSlowMS, m.SpringFastMS = 5, 1, 6, 3
	case 2:
		m.WobbleSlowMS, m.WobbleFastMS, m.SpringSlowMS, m.SpringFastMS = 24, 5, 20, 8
	}
	if err := a.editor.SetModelOptions(m); err != nil {
		a.report(err)
		return
	}
	b := a.editor.Brush()
	b.Smoothing = ink.SmoothingNatural
	a.report(a.editor.SetBrush(b))
}

func (a *labApp) applyCaches() {
	a.editor.Cancel()
	a.stats.Set(myinkui.Stats{})
	a.limits.Set(cacheLimits{int64(a.dryMiB.Peek()) << 20, int64(a.wetMiB.Peek()) << 20})
	a.notice.Set("缓存目标已应用；文档、选择与撤销记录保持不变。")
}

func (a *labApp) setRenderMode(mode myinkui.RenderMode) {
	if mode == a.renderMode.Peek() {
		return
	}
	a.editor.Cancel()
	a.renderMode.Set(mode)
	a.notice.Set("渲染模式已切换；分离模式保留湿/干两层，合并模式用于整帧重绘对照。")
}

func (a *labApp) resetSettings() {
	if err := a.editor.SetBrush(ink.DefaultPen()); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetBrush(ink.DefaultHighlighter()); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetModelOptions(defaultModelOptions()); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetEraserRadius(12); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetEraserBehavior(ink.FixedEraser); err != nil {
		a.report(err)
		return
	}
	a.editor.SetFingerDrawing(true)
	a.renderMode.Set(myinkui.RenderWetDrySeparated)
	a.dryMiB.Set(64)
	a.wetMiB.Set(16)
	a.applyCaches()
	a.notice.Set("默认参数已恢复；试写内容与撤销记录保留。")
	a.report(nil)
}

func (a *labApp) copySettings() {
	config := struct {
		Tool           ink.Tool           `json:"tool"`
		Brush          ink.Brush          `json:"brush"`
		Model          ink.ModelOptions   `json:"model"`
		EraserRadius   float64            `json:"eraser_radius_dip"`
		EraserBehavior ink.EraserBehavior `json:"eraser_behavior"`
		FingerDrawing  bool               `json:"finger_drawing"`
		RenderMode     myinkui.RenderMode `json:"render_mode"`
		CacheTargets   cacheLimits        `json:"cache_target_bytes"`
	}{a.editor.Tool(), a.editor.Brush(), a.editor.ModelOptions(), a.editor.EraserRadius(), a.editor.EraserBehavior(), a.editor.FingerDrawing(), a.renderMode.Peek(), a.limits.Peek()}
	data, err := json.MarshalIndent(config, "", "  ")
	if err == nil {
		err = mygo.Clipboard.Write(transfer.TextData(string(data)))
	}
	a.report(err)
	if err == nil {
		a.notice.Set("当前画笔、笔锋、模型、橡皮、输入与渲染参数已复制为 JSON。")
	}
}

func (a *labApp) undo()            { _, err := a.editor.Undo(); a.report(err) }
func (a *labApp) redo()            { _, err := a.editor.Redo(); a.report(err) }
func (a *labApp) clear()           { _, err := a.editor.Clear(); a.report(err) }
func (a *labApp) deleteSelection() { _, err := a.editor.DeleteSelection(); a.report(err) }
func (a *labApp) zoom(factor float64) {
	b := a.canvas.LayoutBounds()
	a.report(a.editor.Zoom(ink.Vec{X: float64(b.W) / 2, Y: float64(b.H) / 2}, factor))
}
func (a *labApp) fit() {
	b := a.canvas.LayoutBounds()
	a.report(a.editor.Fit(ink.Vec{X: float64(b.W), Y: float64(b.H)}))
}
