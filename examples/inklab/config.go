package main

import (
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

type paperMode uint8

const (
	paperPlain paperMode = iota
	paperGrid
	paperDots
	paperChecker
)

type renderConfig struct {
	Mode                    myinkui.RenderMode `json:"render_mode"`
	DryBytes                int64              `json:"dry_cache_bytes"`
	WetBytes                int64              `json:"wet_cache_bytes"`
	TileDIP                 float64            `json:"tile_dip"`
	TileGutter              int                `json:"tile_gutter"`
	SpanSegments            int                `json:"span_segments"`
	MaxDensity              float64            `json:"max_density"`
	TessellationTolerance   float64            `json:"tessellation_tolerance"`
	ScrollZoomSensitivity   float64            `json:"scroll_zoom_sensitivity"`
	ForceWetPolyline        bool               `json:"force_wet_polyline"`
	NaiveHighlighterOverlap bool               `json:"naive_highlighter_overlap"`
}

func defaultRenderConfig() renderConfig {
	return renderConfig{
		Mode:                  myinkui.RenderWetDrySeparated,
		DryBytes:              64 << 20,
		WetBytes:              16 << 20,
		TileDIP:               256,
		TileGutter:            2,
		SpanSegments:          64,
		MaxDensity:            4,
		TessellationTolerance: 0.2,
		ScrollZoomSensitivity: 0.002,
	}
}

type decodeConfig struct {
	MaxBytesMiB        float64 `json:"max_bytes_mib"`
	MaxStrokes         float64 `json:"max_strokes"`
	MaxPoints          float64 `json:"max_points"`
	MaxPointsPerStroke float64 `json:"max_points_per_stroke"`
	MaxRecordMiB       float64 `json:"max_record_mib"`
}

func defaultDecodeConfig() decodeConfig {
	return decodeConfig{
		MaxBytesMiB:        64,
		MaxStrokes:         100000,
		MaxPoints:          1000000,
		MaxPointsPerStroke: 100000,
		MaxRecordMiB:       64,
	}
}

func (c decodeConfig) toOptions() ink.DecodeOptions {
	return ink.DecodeOptions{
		MaxBytes:           uint64(c.MaxBytesMiB) << 20,
		MaxStrokes:         uint64(c.MaxStrokes),
		MaxPoints:          uint64(c.MaxPoints),
		MaxPointsPerStroke: uint64(c.MaxPointsPerStroke),
		MaxRecordBytes:     uint64(c.MaxRecordMiB) << 20,
	}
}

type labConfig struct {
	Tool           ink.Tool               `json:"tool"`
	Brush          ink.Brush              `json:"brush"`
	Model          ink.ModelOptions       `json:"model"`
	EraserRadius   float64                `json:"eraser_radius_dip"`
	EraserBehavior ink.EraserBehavior     `json:"eraser_behavior"`
	EraserFilter   ink.EraserFilter       `json:"eraser_filter"`
	Eraser         ink.EraserOptions      `json:"eraser"`
	Viewport       ink.ViewportOptions    `json:"viewport"`
	Interaction    ink.InteractionOptions `json:"interaction"`
	History        ink.HistoryOptions     `json:"history"`
	FingerDrawing  bool                   `json:"finger_drawing"`
	Render         renderConfig           `json:"render"`
	// Legacy top-level fields kept for backwards compatibility on import.
	RenderMode   *myinkui.RenderMode `json:"render_mode,omitempty"`
	CacheTargets *cacheLimits        `json:"cache_target_bytes,omitempty"`
}

type cacheLimits struct{ Dry, Wet int64 }

type floatField[T any] struct {
	key, label, format string
	lo, hi, step       float64
	get                func(T) float64
	set                func(*T, float64)
}

type floatControl[T any] struct {
	floatField[T]
	value *ui.Signal[float64]
}

func newControls[T any](fields []floatField[T], init T) []floatControl[T] {
	out := make([]floatControl[T], len(fields))
	for i, f := range fields {
		out[i] = floatControl[T]{floatField: f, value: ui.NewSignal(f.get(init))}
	}
	return out
}

func defaultModelOptions() ink.ModelOptions {
	return ink.ModelOptions{
		WobbleSlowMS:               12,
		WobbleFastMS:               2,
		SpringSlowMS:               12,
		SpringFastMS:               6,
		AdaptiveSpeed:              300,
		SampleRate:                 240,
		MissingPressureResponseMS:  24,
		MissingPressureMinFraction: 0.4,
		MissingPressureSpeed:       1000,
		MaxIntegrationSteps:        64,
		DisablePrediction:          false,
		MaxPredictionSteps:         24,
		PredictionSnapDIP:          0.05,
		SpeedSmoothingMS:           28,
		MaxAngleStepRad:            0.18,
		LoopMitigationStrength:     0.25,
	}
}

var modelFields = []floatField[ink.ModelOptions]{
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
	{"missing-min", "无压感高速最小比例", "%.2f", .1, 1, .05,
		func(m ink.ModelOptions) float64 { return m.MissingPressureMinFraction }, func(m *ink.ModelOptions, v float64) { m.MissingPressureMinFraction = v }},
	{"missing-speed", "无压感参考速度", "%.0f DIP/s", 200, 3000, 50,
		func(m ink.ModelOptions) float64 { return m.MissingPressureSpeed }, func(m *ink.ModelOptions, v float64) { m.MissingPressureSpeed = v }},
	{"max-int-steps", "单采样最大积分步", "%.0f", 8, 128, 4,
		func(m ink.ModelOptions) float64 { return float64(m.MaxIntegrationSteps) }, func(m *ink.ModelOptions, v float64) { m.MaxIntegrationSteps = int(v) }},
	{"max-pred-steps", "最大追赶预测步", "%.0f", 1, 64, 1,
		func(m ink.ModelOptions) float64 { return float64(m.MaxPredictionSteps) }, func(m *ink.ModelOptions, v float64) { m.MaxPredictionSteps = int(v) }},
	{"pred-snap", "追赶吸附阈值", "%.2f DIP", .01, 1, .01,
		func(m ink.ModelOptions) float64 { return m.PredictionSnapDIP }, func(m *ink.ModelOptions, v float64) { m.PredictionSnapDIP = v }},
	{"speed-smooth-ms", "速度平滑窗口", "%.0f ms", 4, 120, 4,
		func(m ink.ModelOptions) float64 { return m.SpeedSmoothingMS }, func(m *ink.ModelOptions, v float64) { m.SpeedSmoothingMS = v }},
	{"max-angle-step", "曲线转角细分阈值", "%.2f rad", .05, .8, .01,
		func(m ink.ModelOptions) float64 { return m.MaxAngleStepRad }, func(m *ink.ModelOptions, v float64) { m.MaxAngleStepRad = v }},
	{"loop-mitigation", "回环防收缩强度", "%.2f", .05, 1, .05,
		func(m ink.ModelOptions) float64 { return m.LoopMitigationStrength }, func(m *ink.ModelOptions, v float64) { m.LoopMitigationStrength = v }},
}

var eraserFields = []floatField[ink.EraserOptions]{
	{"eraser-ref-speed", "速度橡皮参考速度", "%.0f DIP/s", 200, 3000, 50,
		func(o ink.EraserOptions) float64 { return o.RefSpeed }, func(o *ink.EraserOptions, v float64) { o.RefSpeed = v }},
	{"eraser-min-scale", "慢速/轻压倍率", "%.2f×", .1, 2, .05,
		func(o ink.EraserOptions) float64 { return o.MinScale }, func(o *ink.EraserOptions, v float64) { o.MinScale = v }},
	{"eraser-max-scale", "高速/重压倍率", "%.2f×", .5, 6, .1,
		func(o ink.EraserOptions) float64 { return o.MaxScale }, func(o *ink.EraserOptions, v float64) { o.MaxScale = v }},
	{"eraser-palm-min", "手掌接触阈值", "%.0f DIP", 8, 80, 2,
		func(o ink.EraserOptions) float64 { return o.PalmMinSize }, func(o *ink.EraserOptions, v float64) { o.PalmMinSize = v }},
	{"eraser-palm-scale", "手掌最大倍率", "%.1f×", 1, 8, .5,
		func(o ink.EraserOptions) float64 { return o.PalmScale }, func(o *ink.EraserOptions, v float64) { o.PalmScale = v }},
}

var viewportFields = []floatField[ink.ViewportOptions]{
	{"vp-min-scale", "最小缩放", "%.2f×", .05, 1, .05,
		func(o ink.ViewportOptions) float64 { return o.MinScale }, func(o *ink.ViewportOptions, v float64) { o.MinScale = v }},
	{"vp-max-scale", "最大缩放", "%.1f×", 2, 32, .5,
		func(o ink.ViewportOptions) float64 { return o.MaxScale }, func(o *ink.ViewportOptions, v float64) { o.MaxScale = v }},
	{"vp-fit-margin", "适合画布边距", "%.0f DIP", 0, 128, 4,
		func(o ink.ViewportOptions) float64 { return o.FitMargin }, func(o *ink.ViewportOptions, v float64) { o.FitMargin = v }},
}

var interactionFields = []floatField[ink.InteractionOptions]{
	{"ix-click-tol", "点选容差", "%.1f DIP", 1, 16, .5,
		func(o ink.InteractionOptions) float64 { return o.ClickTolerance }, func(o *ink.InteractionOptions, v float64) { o.ClickTolerance = v }},
	{"ix-handle-hit", "句柄命中半径", "%.1f DIP", 4, 24, 1,
		func(o ink.InteractionOptions) float64 { return o.HandleHitRadius }, func(o *ink.InteractionOptions, v float64) { o.HandleHitRadius = v }},
	{"ix-rot-offset", "旋转句柄偏移", "%.0f DIP", 12, 64, 2,
		func(o ink.InteractionOptions) float64 { return o.RotationHandleOffset }, func(o *ink.InteractionOptions, v float64) { o.RotationHandleOffset = v }},
	{"ix-lasso-step", "套索采样间距", "%.1f DIP", .5, 12, .5,
		func(o ink.InteractionOptions) float64 { return o.LassoMinSpacing }, func(o *ink.InteractionOptions, v float64) { o.LassoMinSpacing = v }},
}

var renderFields = []floatField[renderConfig]{
	{"tile-gutter", "瓦片 Gutter", "%.0f px", 0, 16, 1,
		func(r renderConfig) float64 { return float64(r.TileGutter) }, func(r *renderConfig, v float64) { r.TileGutter = int(v) }},
	{"span-segments", "Span 段数", "%.0f", 8, 256, 8,
		func(r renderConfig) float64 { return float64(r.SpanSegments) }, func(r *renderConfig, v float64) { r.SpanSegments = int(v) }},
	{"max-density", "最大密度分桶", "%.0f×", 1, 8, 1,
		func(r renderConfig) float64 { return r.MaxDensity }, func(r *renderConfig, v float64) { r.MaxDensity = v }},
	{"tess-tol", "曲线细分容差", "%.2f px", .05, 2, .05,
		func(r renderConfig) float64 { return r.TessellationTolerance }, func(r *renderConfig, v float64) { r.TessellationTolerance = v }},
	{"scroll-sens", "滚轮缩放灵敏度", "%.4f", .0005, .01, .0005,
		func(r renderConfig) float64 { return r.ScrollZoomSensitivity }, func(r *renderConfig, v float64) { r.ScrollZoomSensitivity = v }},
}
