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

type labApp struct {
	editor    *ink.Editor
	window    *mygo.Window
	canvas    ui.Element
	liveStats *myinkui.Stats

	// Global UI state
	state        *ui.Signal[ink.EditorState]
	tab          *ui.Signal[int]
	dark         *ui.Signal[bool]
	paper        *ui.Signal[paperMode]
	status       *ui.Signal[string]
	errorText    *ui.Signal[string]
	notice       *ui.Signal[string]
	filePath     *ui.Signal[string]
	configText   *ui.Signal[string]
	importOpen   *ui.Signal[bool]
	benchHistory *ui.Signal[benchLog]

	// Live telemetry
	sampleInfo   *ui.Signal[myinkui.SampleInfo]
	hasSample    *ui.Signal[bool]
	stats        *ui.Signal[myinkui.Stats]
	modelStats   *ui.Signal[ink.ModelStats]
	historyStats *ui.Signal[ink.HistoryStats]

	// Brush & nib & tilt/twist dynamics
	colorHex                                    *ui.Signal[string]
	width, opacity, minimumPressure, gamma      *ui.Signal[float64]
	nibAngle, nibAspect, tiltWidthGain          *ui.Signal[float64]
	tiltAspectGain, taperStart, taperEnd        *ui.Signal[float64]
	velocityWidth                               *ui.Signal[float64]
	tiltAffectsAngle, twistAffectsAngle         *ui.Signal[bool]
	smoothing, constantFallback, fingers        *ui.Signal[bool]
	tip                                         *ui.Signal[ink.TipKind]
	capStyle                                    *ui.Signal[ink.CapStyle]
	eraser                                      *ui.Signal[float64]
	eraserBehavior                              *ui.Signal[ink.EraserBehavior]
	eraserFilter                                *ui.Signal[ink.EraserFilter]
	eraserCtrls                                 []floatControl[ink.EraserOptions]

	// Model & prediction
	modelCtrls     []floatControl[ink.ModelOptions]
	retainRaw               *ui.Signal[bool]
	disablePrediction       *ui.Signal[bool]
	disableNormalProjection *ui.Signal[bool]
	disableLoopMitigation   *ui.Signal[bool]

	// Render config & controls
	renderCfg               *ui.Signal[renderConfig]
	renderMode              *ui.Signal[myinkui.RenderMode]
	forceWetPolyline        *ui.Signal[bool]
	naiveHighlighterOverlap *ui.Signal[bool]
	tileDIP                 *ui.Signal[float64]
	dryMiB, wetMiB *ui.Signal[float64]
	renderCtrls []floatControl[renderConfig]

	// Benchmark generator settings
	benchCount  *ui.Signal[float64]
	benchPoints *ui.Signal[float64]
	benchMix    *ui.Signal[int]

	// Document / Viewport / Interaction / History / Selection / Codec
	viewportCtrls    []floatControl[ink.ViewportOptions]
	interactionCtrls []floatControl[ink.InteractionOptions]
	histMaxActions      *ui.Signal[float64]
	histMaxMiB          *ui.Signal[float64]
	txDX, txDY          *ui.Signal[float64]
	txScale, txRotDeg   *ui.Signal[float64]
	decMaxBytesMiB      *ui.Signal[float64]
	decMaxStrokes       *ui.Signal[float64]
	decMaxPoints        *ui.Signal[float64]
	decMaxPerStroke     *ui.Signal[float64]
	decMaxRecordMiB     *ui.Signal[float64]
}

func newLabApp() (*labApp, error) {
	model := defaultModelOptions()
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{Model: model, FingerDrawing: true})
	if err != nil {
		return nil, err
	}
	rc := defaultRenderConfig()
	dc := defaultDecodeConfig()
	a := &labApp{
		editor:              e,
		state:               ui.NewSignal(e.State()),
		tab:                 ui.NewSignal(0),
		dark:                ui.NewSignal(false),
		paper:               ui.NewSignal(paperPlain),
		status:              ui.NewSignal(""),
		errorText:           ui.NewSignal(""),
		notice:              ui.NewSignal("参数立即用于后续笔迹；现有笔迹不会被重塑。渲染与缓存参数应用时重建视图，保留文档与撤销记录。"),
		filePath:            ui.NewSignal(""),
		configText:          ui.NewSignal(""),
		importOpen:          ui.NewSignal(false),
		benchHistory:        ui.NewSignal(benchLog{}),
		sampleInfo:          ui.NewSignal(myinkui.SampleInfo{}),
		hasSample:           ui.NewSignal(false),
		stats:               ui.NewSignal(myinkui.Stats{}),
		modelStats:          ui.NewSignal(ink.ModelStats{}),
		historyStats:        ui.NewSignal(e.Document().HistoryStats()),
		colorHex:            ui.NewSignal(""),
		width:               ui.NewSignal(e.Brush().Width),
		opacity:             ui.NewSignal(float64(e.Brush().Color.A)),
		minimumPressure:     ui.NewSignal(e.Brush().MinFraction),
		gamma:               ui.NewSignal(e.Brush().Gamma),
		nibAngle:            ui.NewSignal(float64(0)),
		nibAspect:           ui.NewSignal(float64(1)),
		tiltWidthGain:       ui.NewSignal(float64(0)),
		tiltAspectGain:      ui.NewSignal(float64(0)),
		taperStart:          ui.NewSignal(float64(0)),
		taperEnd:            ui.NewSignal(float64(0)),
		velocityWidth:       ui.NewSignal(float64(0)),
		tiltAffectsAngle:    ui.NewSignal(false),
		twistAffectsAngle:   ui.NewSignal(false),
		smoothing:           ui.NewSignal(true),
		constantFallback:    ui.NewSignal(false),
		fingers:             ui.NewSignal(true),
		tip:                 ui.NewSignal(ink.RoundTip),
		capStyle:            ui.NewSignal(ink.RoundCap),
		eraser:              ui.NewSignal(e.EraserRadius()),
		eraserBehavior:      ui.NewSignal(ink.FixedEraser),
		eraserFilter:        ui.NewSignal(ink.EraseAll),
		eraserCtrls:         newControls(eraserFields, e.EraserOptions()),
		modelCtrls:          newControls(modelFields, model),
		retainRaw:               ui.NewSignal(false),
		disablePrediction:       ui.NewSignal(false),
		disableNormalProjection: ui.NewSignal(false),
		disableLoopMitigation:   ui.NewSignal(false),
		renderCfg:               ui.NewSignal(rc),
		renderMode:              ui.NewSignal(rc.Mode),
		forceWetPolyline:        ui.NewSignal(rc.ForceWetPolyline),
		naiveHighlighterOverlap: ui.NewSignal(rc.NaiveHighlighterOverlap),
		tileDIP:                 ui.NewSignal(rc.TileDIP),
		dryMiB:              ui.NewSignal(float64(rc.DryBytes >> 20)),
		wetMiB:              ui.NewSignal(float64(rc.WetBytes >> 20)),
		renderCtrls:      newControls(renderFields, rc),
		benchCount:          ui.NewSignal(float64(1000)),
		benchPoints:         ui.NewSignal(float64(24)),
		benchMix:            ui.NewSignal(1),
		viewportCtrls:    newControls(viewportFields, e.ViewportOptions()),
		interactionCtrls: newControls(interactionFields, e.InteractionOptions()),
		histMaxActions:      ui.NewSignal(float64(e.HistoryOptions().MaxActions)),
		histMaxMiB:          ui.NewSignal(float64(e.HistoryOptions().MaxBytes >> 20)),
		txDX:                ui.NewSignal(float64(0)),
		txDY:                ui.NewSignal(float64(0)),
		txScale:             ui.NewSignal(float64(1)),
		txRotDeg:            ui.NewSignal(float64(0)),
		decMaxBytesMiB:      ui.NewSignal(dc.MaxBytesMiB),
		decMaxStrokes:       ui.NewSignal(dc.MaxStrokes),
		decMaxPoints:        ui.NewSignal(dc.MaxPoints),
		decMaxPerStroke:     ui.NewSignal(dc.MaxPointsPerStroke),
		decMaxRecordMiB:     ui.NewSignal(dc.MaxRecordMiB),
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
	a.capStyle.Set(b.CapStyle)
	a.nibAngle.Set(b.NibAngle)
	a.nibAspect.Set(effectiveNibAspect(b))
	a.taperStart.Set(b.TaperStart)
	a.taperEnd.Set(b.TaperEnd)
	a.velocityWidth.Set(b.VelocityWidth)
	a.tiltWidthGain.Set(b.TiltWidthGain)
	a.tiltAspectGain.Set(b.TiltAspectGain)
	a.tiltAffectsAngle.Set(b.TiltAffectsAngle)
	a.twistAffectsAngle.Set(b.TwistAffectsAngle)
	a.colorHex.Set(fmt.Sprintf("#%02X%02X%02X", b.Color.R, b.Color.G, b.Color.B))
	a.smoothing.Set(b.Smoothing == ink.SmoothingNatural)
	a.constantFallback.Set(b.MissingPressure == ink.ConstantPressure)
	a.eraser.Set(a.editor.EraserRadius())
	a.eraserBehavior.Set(a.editor.EraserBehavior())
	a.eraserFilter.Set(a.editor.EraserFilter())
	a.fingers.Set(a.editor.FingerDrawing())
	eo := a.editor.EraserOptions()
	for _, c := range a.eraserCtrls {
		c.value.Set(c.get(eo))
	}
	m := a.editor.ModelOptions()
	a.retainRaw.Set(m.RetainRaw)
	a.disablePrediction.Set(m.DisablePrediction)
	a.disableNormalProjection.Set(m.DisableNormalProjection)
	a.disableLoopMitigation.Set(m.DisableLoopMitigation)
	for _, c := range a.modelCtrls {
		c.value.Set(c.get(m))
	}
	vo := a.editor.ViewportOptions()
	for _, c := range a.viewportCtrls {
		c.value.Set(c.get(vo))
	}
	io := a.editor.InteractionOptions()
	for _, c := range a.interactionCtrls {
		c.value.Set(c.get(io))
	}
	ho := a.editor.HistoryOptions()
	a.histMaxActions.Set(float64(ho.MaxActions))
	a.histMaxMiB.Set(float64(ho.MaxBytes >> 20))
	a.historyStats.Set(a.editor.Document().HistoryStats())
	a.modelStats.Set(a.editor.ModelStats())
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

func (a *labApp) onSample(info myinkui.SampleInfo) {
	a.sampleInfo.Set(info)
	a.hasSample.Set(true)
	a.modelStats.Set(a.editor.ModelStats())
}

func (a *labApp) applyBrush() {
	b := a.editor.Brush()
	b.Width, b.MinFraction, b.Gamma = a.width.Peek(), a.minimumPressure.Peek(), a.gamma.Peek()
	b.Color.A = uint8(math.Round(a.opacity.Peek()))
	b.Tip, b.CapStyle = a.tip.Peek(), a.capStyle.Peek()
	b.NibAngle, b.NibAspect = a.nibAngle.Peek(), a.nibAspect.Peek()
	b.TaperStart, b.TaperEnd = a.taperStart.Peek(), a.taperEnd.Peek()
	b.VelocityWidth = a.velocityWidth.Peek()
	b.TiltWidthGain, b.TiltAspectGain = a.tiltWidthGain.Peek(), a.tiltAspectGain.Peek()
	b.TiltAffectsAngle = a.tiltAffectsAngle.Peek()
	b.TwistAffectsAngle = a.twistAffectsAngle.Peek()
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

func (a *labApp) applyEraserOptions() {
	o := a.editor.EraserOptions()
	for _, c := range a.eraserCtrls {
		c.set(&o, c.value.Peek())
	}
	a.report(a.editor.SetEraserOptions(o))
}

func (a *labApp) applyModel() {
	m := a.editor.ModelOptions()
	for _, c := range a.modelCtrls {
		c.set(&m, c.value.Peek())
	}
	m.RetainRaw = a.retainRaw.Peek()
	m.DisablePrediction = a.disablePrediction.Peek()
	m.DisableNormalProjection = a.disableNormalProjection.Peek()
	m.DisableLoopMitigation = a.disableLoopMitigation.Peek()
	a.report(a.editor.SetModelOptions(m))
}

func (a *labApp) applyViewportOptions() {
	o := a.editor.ViewportOptions()
	for _, c := range a.viewportCtrls {
		c.set(&o, c.value.Peek())
	}
	a.report(a.editor.SetViewportOptions(o))
}

func (a *labApp) applyInteractionOptions() {
	o := a.editor.InteractionOptions()
	for _, c := range a.interactionCtrls {
		c.set(&o, c.value.Peek())
	}
	a.report(a.editor.SetInteractionOptions(o))
}

func (a *labApp) applyHistoryOptions() {
	o := ink.HistoryOptions{
		MaxActions: int(math.Round(a.histMaxActions.Peek())),
		MaxBytes:   int64(math.Round(a.histMaxMiB.Peek())) << 20,
	}
	if err := a.editor.SetHistoryOptions(o); err != nil {
		a.report(err)
		return
	}
	a.historyStats.Set(a.editor.Document().HistoryStats())
	a.notice.Set("历史保留目标已更新；超出新上限的旧动作已按需裁剪。")
	a.report(nil)
}

func (a *labApp) applyTransform() {
	if a.editor.State().SelectionCount == 0 {
		a.report(fmt.Errorf("请先选中至少一笔墨迹"))
		return
	}
	bounds := a.editor.SelectionBounds()
	t := ink.Transform{
		Pivot:       bounds.Center(),
		Translation: ink.Vec{X: a.txDX.Peek(), Y: a.txDY.Peek()},
		Scale:       a.txScale.Peek(),
		Rotation:    a.txRotDeg.Peek() * math.Pi / 180,
	}
	if _, err := a.editor.TransformSelection(t); err != nil {
		a.report(err)
		return
	}
	a.notice.Set("已对选中墨迹执行数值变换（可撤销）。")
	a.report(nil)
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
	case 0: // Classic pressure-sensitive round pen
	case 1: // Expressive fountain pen: directional ellipse, speed thinning, crisp taper
		brush.Tip, brush.NibAngle, brush.NibAspect = ink.FountainTip, 35, .36
		brush.Width, brush.MinFraction, brush.Gamma = 8, .18, .85
		brush.TaperStart, brush.TaperEnd, brush.VelocityWidth = .3, .45, -.3
		brush.Color = ink.Color{R: 20, G: 38, B: 82, A: 255}
	case 2: // Soft calligraphy brush pen: dramatic pressure/taper/tilt swell
		brush.Tip, brush.Width, brush.MinFraction, brush.Gamma = ink.BrushPenTip, 16, .08, 1.1
		brush.TaperStart, brush.TaperEnd, brush.VelocityWidth = .6, .8, -.5
		brush.TiltWidthGain = 1.0
		brush.Color = ink.Color{R: 18, G: 20, B: 26, A: 245}
	case 3: // Broad diagonal chisel calligraphy nib with flat end caps
		brush.Tip, brush.CapStyle = ink.ChiselTip, ink.FlatCap
		brush.Width, brush.MinFraction, brush.Gamma = 18, .25, .8
		brush.NibAngle, brush.NibAspect = 45, .14
	case 4: // Fine graphite pencil with strong tilt side-shading
		brush.Tip, brush.Width, brush.MinFraction, brush.Gamma = ink.PencilTip, 5.5, .06, 1.75
		brush.TiltWidthGain, brush.Color = 1.4, ink.Color{R: 52, G: 58, B: 70, A: 220}
	case 5: // Steady fine ballpoint pen
		brush.Tip, brush.Width, brush.MinFraction, brush.Gamma = ink.BallpointTip, 3.5, .75, 1.0
		brush.Color = ink.Color{R: 28, G: 78, B: 184, A: 255}
	case 6: // Constant-width flat-cap marker
		brush.Tip, brush.CapStyle = ink.MarkerTip, ink.FlatCap
		brush.Width, brush.MinFraction, brush.Gamma = 14, 1, 1
		brush.Color = ink.Color{R: 34, G: 90, B: 178, A: 255}
		brush.Smoothing = ink.SmoothingOff
	case 7: // Translucent single-pass highlighter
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

func (a *labApp) setCapStyle(capStyle ink.CapStyle) {
	a.capStyle.Set(capStyle)
	a.applyBrush()
}

func (a *labApp) setEraserBehavior(mode ink.EraserBehavior) {
	a.report(a.editor.SetEraserBehavior(mode))
}

func (a *labApp) setEraserFilter(filter ink.EraserFilter) {
	a.report(a.editor.SetEraserFilter(filter))
}

func (a *labApp) setEraserRadius(radius float64) {
	a.eraser.Set(radius)
	a.report(a.editor.SetEraserRadius(radius))
}

func (a *labApp) preset(level int) {
	m := defaultModelOptions()
	m.RetainRaw = a.editor.ModelOptions().RetainRaw
	m.DisablePrediction = a.editor.ModelOptions().DisablePrediction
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

func (a *labApp) applyRender() {
	a.editor.Cancel()
	rc := a.renderCfg.Peek()
	rc.Mode = a.renderMode.Peek()
	rc.ForceWetPolyline = a.forceWetPolyline.Peek()
	rc.NaiveHighlighterOverlap = a.naiveHighlighterOverlap.Peek()
	rc.DryBytes = int64(math.Round(a.dryMiB.Peek())) << 20
	rc.WetBytes = int64(math.Round(a.wetMiB.Peek())) << 20
	rc.TileDIP = a.tileDIP.Peek()
	for _, c := range a.renderCtrls {
		c.set(&rc, c.value.Peek())
	}
	a.stats.Set(myinkui.Stats{})
	a.renderCfg.Set(rc)
	modeName := "#3770 后：湿/干分离 + 瓦片（默认）"
	switch rc.Mode {
	case myinkui.RenderCombined:
		modeName = "对照：合并重绘（有瓦片无分离）"
	case myinkui.RenderDirectUntiled:
		modeName = "#3770 前：单层直绘（无分离无瓦片）"
	case myinkui.RenderDirectSeparated:
		modeName = "对照：分离直绘（有分离无瓦片）"
	}
	a.notice.Set(fmt.Sprintf("渲染已切换为 %s · Tile %.0f DIP · Span %d · 文档与撤销保持不变。",
		modeName, rc.TileDIP, rc.SpanSegments))
	a.report(nil)
}

func (a *labApp) setRenderMode(mode myinkui.RenderMode) {
	if mode == a.renderMode.Peek() {
		return
	}
	a.renderMode.Set(mode)
	a.applyRender()
}

func (a *labApp) setTileDIP(size float64) {
	if size == a.tileDIP.Peek() {
		return
	}
	a.tileDIP.Set(size)
	a.applyRender()
}

func (a *labApp) readStats() {
	if a.liveStats != nil {
		a.stats.Set(*a.liveStats)
	}
	a.modelStats.Set(a.editor.ModelStats())
	a.historyStats.Set(a.editor.Document().HistoryStats())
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
	if err := a.editor.SetEraserFilter(ink.EraseAll); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetEraserOptions(ink.EraserOptions{}); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetViewportOptions(ink.ViewportOptions{}); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetInteractionOptions(ink.InteractionOptions{}); err != nil {
		a.report(err)
		return
	}
	if err := a.editor.SetHistoryOptions(ink.HistoryOptions{}); err != nil {
		a.report(err)
		return
	}
	a.editor.SetFingerDrawing(true)
	rc := defaultRenderConfig()
	a.renderMode.Set(rc.Mode)
	a.forceWetPolyline.Set(rc.ForceWetPolyline)
	a.naiveHighlighterOverlap.Set(rc.NaiveHighlighterOverlap)
	a.tileDIP.Set(rc.TileDIP)
	a.dryMiB.Set(float64(rc.DryBytes >> 20))
	a.wetMiB.Set(float64(rc.WetBytes >> 20))
	for _, c := range a.renderCtrls {
		c.value.Set(c.get(rc))
	}
	a.applyRender()
	a.notice.Set("全部默认参数已恢复；试写内容与撤销记录保留。")
	a.report(nil)
}

func (a *labApp) currentConfig() labConfig {
	return labConfig{
		Tool:           a.editor.Tool(),
		Brush:          a.editor.Brush(),
		Model:          a.editor.ModelOptions(),
		EraserRadius:   a.editor.EraserRadius(),
		EraserBehavior: a.editor.EraserBehavior(),
		EraserFilter:   a.editor.EraserFilter(),
		Eraser:         a.editor.EraserOptions(),
		Viewport:       a.editor.ViewportOptions(),
		Interaction:    a.editor.InteractionOptions(),
		History:        a.editor.HistoryOptions(),
		FingerDrawing:  a.editor.FingerDrawing(),
		Render:         a.renderCfg.Peek(),
	}
}

func (a *labApp) copySettings() {
	data, err := json.MarshalIndent(a.currentConfig(), "", "  ")
	if err == nil {
		err = mygo.Clipboard.Write(transfer.TextData(string(data)))
	}
	a.report(err)
	if err == nil {
		a.notice.Set("当前完整参数（画笔/倾斜/模型/橡皮/渲染/视口/交互/历史）已复制为 JSON。")
	}
}

func (a *labApp) applyConfigJSON(raw string) error {
	var cfg labConfig
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &cfg); err != nil {
		return fmt.Errorf("JSON 解析失败：%w", err)
	}
	if err := a.editor.SetBrush(cfg.Brush); err != nil {
		return err
	}
	if err := a.editor.SetTool(cfg.Tool); err != nil {
		return err
	}
	if err := a.editor.SetModelOptions(cfg.Model); err != nil {
		return err
	}
	if cfg.EraserRadius > 0 {
		if err := a.editor.SetEraserRadius(cfg.EraserRadius); err != nil {
			return err
		}
	}
	if err := a.editor.SetEraserBehavior(cfg.EraserBehavior); err != nil {
		return err
	}
	if err := a.editor.SetEraserFilter(cfg.EraserFilter); err != nil {
		return err
	}
	if err := a.editor.SetEraserOptions(cfg.Eraser); err != nil {
		return err
	}
	if err := a.editor.SetViewportOptions(cfg.Viewport); err != nil {
		return err
	}
	if err := a.editor.SetInteractionOptions(cfg.Interaction); err != nil {
		return err
	}
	if err := a.editor.SetHistoryOptions(cfg.History); err != nil {
		return err
	}
	a.editor.SetFingerDrawing(cfg.FingerDrawing)
	rc := defaultRenderConfig()
	if cfg.Render.TileDIP > 0 || cfg.Render.DryBytes > 0 || cfg.Render.WetBytes > 0 || cfg.Render.SpanSegments > 0 || cfg.Render.ForceWetPolyline || cfg.Render.NaiveHighlighterOverlap || cfg.Render.Mode != 0 {
		if cfg.Render.Mode <= myinkui.RenderDirectSeparated {
			rc.Mode = cfg.Render.Mode
		}
		rc.ForceWetPolyline = cfg.Render.ForceWetPolyline
		rc.NaiveHighlighterOverlap = cfg.Render.NaiveHighlighterOverlap
		if cfg.Render.DryBytes > 0 {
			rc.DryBytes = cfg.Render.DryBytes
		}
		if cfg.Render.WetBytes > 0 {
			rc.WetBytes = cfg.Render.WetBytes
		}
		if cfg.Render.TileDIP > 0 {
			rc.TileDIP = cfg.Render.TileDIP
		}
		if cfg.Render.TileGutter > 0 {
			rc.TileGutter = cfg.Render.TileGutter
		}
		if cfg.Render.SpanSegments > 0 {
			rc.SpanSegments = cfg.Render.SpanSegments
		}
		if cfg.Render.MaxDensity > 0 {
			rc.MaxDensity = cfg.Render.MaxDensity
		}
		if cfg.Render.TessellationTolerance > 0 {
			rc.TessellationTolerance = cfg.Render.TessellationTolerance
		}
		if cfg.Render.ScrollZoomSensitivity > 0 {
			rc.ScrollZoomSensitivity = cfg.Render.ScrollZoomSensitivity
		}
	}
	if cfg.RenderMode != nil {
		rc.Mode = *cfg.RenderMode
	}
	if cfg.CacheTargets != nil {
		if cfg.CacheTargets.Dry > 0 {
			rc.DryBytes = cfg.CacheTargets.Dry
		}
		if cfg.CacheTargets.Wet > 0 {
			rc.WetBytes = cfg.CacheTargets.Wet
		}
	}
	a.renderMode.Set(rc.Mode)
	a.forceWetPolyline.Set(rc.ForceWetPolyline)
	a.naiveHighlighterOverlap.Set(rc.NaiveHighlighterOverlap)
	a.tileDIP.Set(rc.TileDIP)
	a.dryMiB.Set(float64(rc.DryBytes >> 20))
	a.wetMiB.Set(float64(rc.WetBytes >> 20))
	for _, c := range a.renderCtrls {
		c.value.Set(c.get(rc))
	}
	a.renderCfg.Set(rc)
	a.stats.Set(myinkui.Stats{})
	a.refresh()
	a.notice.Set("已导入 JSON 配置并应用到编辑器与渲染器。")
	a.report(nil)
	return nil
}

func (a *labApp) importFromClipboard() {
	raw := mygo.Clipboard.ReadText()
	if strings.TrimSpace(raw) == "" {
		a.report(fmt.Errorf("剪贴板为空，请先复制参数 JSON"))
		return
	}
	a.report(a.applyConfigJSON(raw))
}

func (a *labApp) decodeOptions() ink.DecodeOptions {
	return decodeConfig{
		MaxBytesMiB:        a.decMaxBytesMiB.Peek(),
		MaxStrokes:         a.decMaxStrokes.Peek(),
		MaxPoints:          a.decMaxPoints.Peek(),
		MaxPointsPerStroke: a.decMaxPerStroke.Peek(),
		MaxRecordMiB:       a.decMaxRecordMiB.Peek(),
	}.toOptions()
}

var labInkFilters = []mygo.FileFilter{{Name: "Myinkgo ink", Extensions: []string{"myink"}}}

func (a *labApp) saveFile() {
	a.editor.Cancel()
	path := strings.TrimSpace(a.filePath.Peek())
	if path == "" {
		var err error
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.window, Title: "保存墨迹", Filters: labInkFilters})
		if err != nil {
			a.report(err)
			return
		}
		if path == "" {
			return
		}
	}
	if err := saveInk(path, a.editor.Snapshot()); err != nil {
		a.report(err)
		return
	}
	a.filePath.Set(path)
	a.editor.MarkSaved()
	a.notice.Set("已保存 .myink 文件：" + path)
	a.report(nil)
}

func (a *labApp) openFile() {
	a.editor.Cancel()
	path := strings.TrimSpace(a.filePath.Peek())
	if path == "" {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: "打开墨迹", Filters: labInkFilters})
		if err != nil {
			a.report(err)
			return
		}
		if len(paths) == 0 {
			return
		}
		path = paths[0]
	}
	snap, err := loadInk(path, a.decodeOptions())
	if err == nil {
		err = a.editor.Load(snap)
	}
	if err != nil {
		a.report(err)
		return
	}
	a.filePath.Set(path)
	a.notice.Set(fmt.Sprintf("已加载 .myink 文件：%d 笔墨迹。", a.editor.Document().Len()))
	a.report(nil)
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
