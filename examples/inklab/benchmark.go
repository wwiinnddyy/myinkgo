package main

import (
	"fmt"
	"math"
	"time"

	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

type benchLog struct {
	Items [8]benchResult
	Count int
}

type benchResult struct {
	Label       string
	Mode        myinkui.RenderMode
	TileDIP     float64
	SpanSegs    int
	DryStrokes  int
	ElapsedUS   int64
	Samples     uint64
	WetPoints   uint64
	WetSpans    uint64
	WetTiles    uint64
	DryTiles    uint64
	Combined    uint64
	Direct      uint64
	DirectInk   uint64
	Repaints    uint64
	ModelSteps  uint64
	PredSteps   int
	DryBytesMiB float64
}

func (a *labApp) generateDryStrokes(count, pointsPerStroke, mix int) {
	if count <= 0 || pointsPerStroke < 2 {
		return
	}
	a.editor.Cancel()
	w, h := 960.0, 620.0
	if b := a.canvas.LayoutBounds(); b.W >= 120 && b.H >= 120 {
		w, h = float64(b.W), float64(b.H)
	}
	palette := []ink.Color{
		{R: 24, G: 34, B: 52, A: 255},
		{R: 37, G: 99, B: 235, A: 255},
		{R: 220, G: 45, B: 65, A: 255},
		{R: 22, G: 101, B: 52, A: 255},
	}
	existing := a.editor.Snapshot()
	strokes := make([]*ink.Stroke, 0, existing.Len()+count)
	for s := range existing.Strokes() {
		strokes = append(strokes, s)
	}
	var maxID uint64
	for s := range existing.Strokes() {
		if uint64(s.ID()) > maxID {
			maxID = uint64(s.ID())
		}
		if uint64(s.PaintGroup()) > maxID {
			maxID = uint64(s.PaintGroup())
		}
	}
	nextID := ink.StrokeID(maxID + 1)
	seed := uint64(existing.Len()*2654435761 + 17)
	randf := func() float64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return float64(seed%10000) / 10000.0
	}
	model := a.editor.ModelOptions()
	for i := range count {
		id := nextID
		nextID++
		if id == 0 || uint64(id) == math.MaxUint64 {
			a.report(ink.ErrInvalid)
			return
		}
		brush := ink.DefaultPen()
		brush.Color = palette[i%len(palette)]
		brush.Width = 2.0 + randf()*6.0
		if mix == 1 && i%5 == 0 {
			brush = ink.DefaultHighlighter()
			brush.Color = ink.Color{R: 255, G: 205, B: 40, A: 90}
		} else if mix == 2 && i%3 == 0 {
			brush.Tip, brush.NibAngle, brush.NibAspect = ink.ChiselTip, 35+randf()*25, .18
			brush.Width = 8 + randf()*10
		}
		builder, err := ink.NewStrokeBuilder(brush, model)
		if err != nil {
			a.report(err)
			return
		}
		x0 := 24 + randf()*(w-160)
		y0 := 24 + randf()*(h-120)
		amp := 8 + randf()*32
		freq := 0.2 + randf()*0.6
		dx := (80 + randf()*140) / float64(pointsPerStroke-1)
		dy := (randf() - 0.5) * 60 / float64(pointsPerStroke-1)
		for p := range pointsPerStroke {
			fp := float64(p)
			s := ink.Sample{
				Position:      ink.Vec{X: x0 + fp*dx, Y: y0 + fp*dy + math.Sin(fp*freq)*amp},
				Time:          fp * 4.0,
				Pressure:      0.25 + 0.65*(0.5+0.5*math.Sin(fp*0.35)),
				PressureKnown: true,
				TiltX:         math.Sin(fp*0.1) * 20,
				TiltY:         math.Cos(fp*0.1) * 15,
			}
			if err := builder.Add(s); err != nil {
				a.report(err)
				return
			}
		}
		st, err := builder.Finish(id)
		if err != nil {
			a.report(err)
			return
		}
		strokes = append(strokes, st)
	}
	snap, err := ink.NewSnapshot(strokes)
	if err != nil {
		a.report(err)
		return
	}
	if err := a.editor.Load(snap); err != nil {
		a.report(err)
		return
	}
	a.notice.Set(fmt.Sprintf("已生成 %d 条压测干笔迹（当前共 %d 笔，每笔 %d 个采样点）。", count, a.editor.Document().Len(), pointsPerStroke))
	a.report(nil)
}

func (a *labApp) runBenchmark() {
	a.editor.Cancel()
	if a.liveStats == nil {
		a.report(fmt.Errorf("画布尚未初始化"))
		return
	}
	prevTool := a.editor.Tool()
	if prevTool != ink.PenTool && prevTool != ink.HighlighterTool {
		if err := a.editor.SetTool(ink.PenTool); err != nil {
			a.report(err)
			return
		}
	}
	before := *a.liveStats
	w, h := 800.0, 520.0
	if b := a.canvas.LayoutBounds(); b.W >= 120 && b.H >= 120 {
		w, h = float64(b.W), float64(b.H)
	}
	const samples = 120
	start := time.Now()
	var peakPred int
	for i := range samples {
		t := float64(i) / float64(samples-1)
		x := w*0.12 + t*(w*0.76)
		y := h*0.5 + math.Sin(t*math.Pi*4)*h*0.22
		kind := ink.Move
		if i == 0 {
			kind = ink.Press
		} else if i == samples-1 {
			kind = ink.Release
		}
		in := ink.PointerInput{
			Kind:   kind,
			Device: ink.Stylus,
			Sample: ink.Sample{
				Position:      ink.Vec{X: x, Y: y},
				Time:          float64(i) * 4.0,
				Pressure:      0.2 + 0.75*math.Sin(t*math.Pi),
				PressureKnown: true,
				TiltX:         math.Sin(t*math.Pi*2) * 30,
				TiltY:         math.Cos(t*math.Pi*2) * 20,
				Twist:         math.Mod(t*360, 360),
			},
		}
		if err := a.editor.Pointer(in); err != nil {
			a.report(err)
			return
		}
		if p := a.editor.ModelStats().PredictionSteps; p > peakPred {
			peakPred = p
		}
	}
	elapsed := time.Since(start)
	after := *a.liveStats
	rc := a.renderCfg.Peek()
	ms := a.editor.ModelStats()
	res := benchResult{
		Mode:        rc.Mode,
		TileDIP:     rc.TileDIP,
		SpanSegs:    rc.SpanSegments,
		DryStrokes:  a.editor.Document().Len() - 1,
		ElapsedUS:   elapsed.Microseconds(),
		Samples:     samples,
		WetPoints:   after.WetInputPoints - before.WetInputPoints,
		WetSpans:    after.WetSpanBuilds - before.WetSpanBuilds,
		WetTiles:    after.WetTileBuilds - before.WetTileBuilds,
		DryTiles:    after.DryTileBuilds - before.DryTileBuilds,
		Combined:    after.CombinedRedraws - before.CombinedRedraws,
		Direct:      after.DirectRedraws - before.DirectRedraws,
		DirectInk:   after.DirectStrokesPainted - before.DirectStrokesPainted,
		Repaints:    after.RepaintRequests - before.RepaintRequests,
		ModelSteps:  ms.Steps,
		PredSteps:   peakPred,
		DryBytesMiB: float64(after.DryBytes) / (1 << 20),
	}
	a.stats.Set(after)
	a.modelStats.Set(ms)
	a.historyStats.Set(a.editor.Document().HistoryStats())
	log := a.benchHistory.Peek()
	res.Label = fmt.Sprintf("#%d", log.Count+1)
	copy(log.Items[1:], log.Items[:7])
	log.Items[0] = res
	log.Count++
	a.benchHistory.Set(log)
	a.notice.Set(fmt.Sprintf("压测完成：%.2f ms（输入阶段）· 干底 %d 笔 · Tile %.0f · Span %d · 重绘请求 %d（不含 GPU 帧呈现耗时）。",
		float64(res.ElapsedUS)/1000, res.DryStrokes, res.TileDIP, res.SpanSegs, res.Repaints))
	a.report(nil)
}
