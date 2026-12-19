package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

func newInkLabTester(t *testing.T) (*labApp, *ui.Tester) {
	t.Helper()
	a, err := newLabApp()
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(a.view, 1440, 940)
	t.Cleanup(func() {
		if got := tester.Untracked(); len(got) != 0 {
			t.Errorf("untracked reads: %v", got)
		}
		if got := tester.OwnedWrites(); len(got) != 0 {
			t.Errorf("owned writes: %v", got)
		}
		tester.Close()
	})
	return a, tester
}

func clickLab(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		r, ok := tester.Find(label)
		t.Fatalf("click %q (found=%v rect=%+v): %v", label, ok, r, err)
	}
}

func labKey(t *testing.T, tester *ui.Tester, label string, key ui.Key) {
	t.Helper()
	if err := tester.Focus(label); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(0, key)
	tester.KeyRelease(0, key)
}

func TestInkLabTouchDrawingDefaultAndPanToggle(t *testing.T) {
	a, tester := newInkLabTester(t)
	if !a.editor.FingerDrawing() {
		t.Fatal("touch writing is disabled by default")
	}
	canvas, ok := tester.Find("试写画布")
	if !ok {
		t.Fatal("canvas is not accessible")
	}
	from := ui.Point{X: canvas.X + 40, Y: canvas.Y + 80}
	to := ui.Point{X: canvas.X + 200, Y: canvas.Y + 120}
	tester.UsePointer(ui.PointerTouch, .5)
	tester.Drag(from, to)
	tester.UsePointer(ui.PointerMouse, 0)
	if a.editor.Document().Len() != 1 {
		t.Fatalf("touch drag wrote %d strokes, want 1", a.editor.Document().Len())
	}
	if !a.hasSample.Peek() {
		t.Fatal("sample telemetry HUD did not receive pointer sample")
	}

	clickLab(t, tester, "允许手指画墨迹")
	if a.editor.FingerDrawing() {
		t.Fatal("finger toggle did not switch to navigation")
	}
	viewport := a.editor.Viewport()
	canvas, ok = tester.Find("试写画布")
	if !ok {
		t.Fatal("canvas disappeared after changing finger behavior")
	}
	tester.UsePointer(ui.PointerTouch, .5)
	tester.Drag(ui.Point{X: canvas.X + 250, Y: canvas.Y + 90}, ui.Point{X: canvas.X + 280, Y: canvas.Y + 130})
	tester.UsePointer(ui.PointerMouse, 0)
	if a.editor.Document().Len() != 1 || a.editor.Viewport() == viewport {
		t.Fatal("disabled finger drawing should pan without adding a stroke")
	}
}

func labStroke(t *testing.T, tester *ui.Tester) {
	t.Helper()
	canvas, ok := tester.Find("试写画布")
	if !ok || canvas.W < 200 || canvas.H < 200 {
		t.Fatalf("canvas missing or too small: %+v", canvas)
	}
	tester.Drag(ui.Point{X: canvas.X + 40, Y: canvas.Y + 80}, ui.Point{X: canvas.X + 200, Y: canvas.Y + 120})
}

func labBytes(t *testing.T, a *labApp) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := ink.Encode(&data, a.editor.Snapshot()); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestInkLabBrushChangesOnlyFutureInkAndTiltPreset(t *testing.T) {
	a, tester := newInkLabTester(t)
	labStroke(t, tester)
	original := a.editor.Snapshot().StrokeAt(0)
	clickLab(t, tester, "荧光笔")
	labKey(t, tester, "调节笔宽", ui.KeyEnd)
	if got := a.editor.Brush().Width; got != 80 {
		t.Fatalf("width=%v, want 80", got)
	}
	labKey(t, tester, "调节不透明度", ui.KeyHome)
	if got := a.editor.Brush().Color.A; got != 0 {
		t.Fatalf("zero opacity=%v", got)
	}
	labKey(t, tester, "调节不透明度", ui.KeyEnd)
	labStroke(t, tester)
	if a.editor.Document().Len() != 2 {
		t.Fatalf("strokes=%d", a.editor.Document().Len())
	}
	if a.editor.Snapshot().StrokeAt(0) != original {
		t.Fatal("tuning replaced existing ink")
	}
	second := a.editor.Snapshot().StrokeAt(1)
	if second.Brush().Width != 80 || second.Brush().Color.A != 255 || second.Brush().Kind != ink.Highlighter {
		t.Fatalf("new stroke brush=%+v", second.Brush())
	}
	clickLab(t, tester, "毛笔软笔")
	brushPen := a.editor.Brush()
	if brushPen.Tip != ink.BrushPenTip || brushPen.TaperEnd <= 0 {
		t.Fatalf("brush pen preset did not configure BrushPenTip/taper: %+v", brushPen)
	}
	clickLab(t, tester, "清空")
	clickLab(t, tester, "撤销")
	if a.editor.Document().Len() != 2 {
		t.Fatal("clear/undo did not retain both strokes")
	}
}

func TestInkLabModelControlsPredictionAndRawRetention(t *testing.T) {
	a, tester := newInkLabTester(t)
	labStroke(t, tester)
	before := labBytes(t, a)
	clickLab(t, tester, "模型")
	labKey(t, tester, "调节低速抖动滤波", ui.KeyEnd)
	if got := a.editor.ModelOptions().WobbleSlowMS; got != 40 {
		t.Fatalf("wobble=%v", got)
	}
	labKey(t, tester, "关闭追赶预测尾部", ui.KeySpace)
	if !a.editor.ModelOptions().DisablePrediction {
		t.Fatal("prediction disable toggle not applied")
	}
	labKey(t, tester, "保留原始输入样本", ui.KeySpace)
	if !a.editor.ModelOptions().RetainRaw {
		t.Fatal("raw retention not enabled")
	}
	if !bytes.Equal(before, labBytes(t, a)) || !a.editor.Document().CanUndo() {
		t.Fatal("model tuning changed old content/history")
	}
	labStroke(t, tester)
	if a.editor.Snapshot().StrokeAt(0).RawCount() != 0 || a.editor.Snapshot().StrokeAt(1).RawCount() == 0 {
		t.Fatal("raw retention did not apply to future ink only")
	}
}

func TestInkLabPresetsRenderModesAndTileSize(t *testing.T) {
	a, tester := newInkLabTester(t)
	for preset, want := range []struct {
		tip  ink.TipKind
		kind ink.BrushKind
	}{
		{ink.RoundTip, ink.Pen},
		{ink.FountainTip, ink.Pen},
		{ink.BrushPenTip, ink.Pen},
		{ink.ChiselTip, ink.Pen},
		{ink.PencilTip, ink.Pen},
		{ink.BallpointTip, ink.Pen},
		{ink.MarkerTip, ink.Pen},
		{ink.RoundTip, ink.Highlighter},
	} {
		a.useBrushPreset(preset)
		brush := a.editor.Brush()
		if brush.Tip != want.tip || brush.Kind != want.kind {
			t.Fatalf("preset %d selected brush %+v", preset, brush)
		}
		labStroke(t, tester)
	}
	if a.editor.Document().Len() != 8 || a.editor.Snapshot().StrokeAt(3).Brush().NibAspect != .14 {
		t.Fatal("presets did not produce distinct persistent strokes")
	}
	clickLab(t, tester, "渲染")
	clickLab(t, tester, "512")
	if a.renderCfg.Peek().TileDIP != 512 {
		t.Fatalf("tile size=%v, want 512", a.renderCfg.Peek().TileDIP)
	}
	document := labBytes(t, a)
	clickLab(t, tester, "合并重绘（有瓦片无分离）")
	if a.renderMode.Peek() != myinkui.RenderCombined || !bytes.Equal(document, labBytes(t, a)) {
		t.Fatal("combined redraw changed content or was not applied")
	}
	clickLab(t, tester, "读取统计")
	if a.stats.Peek().CombinedRedraws == 0 {
		t.Fatal("combined rendering counter remained zero")
	}
	clickLab(t, tester, "单层直绘（#3770前）")
	if a.renderMode.Peek() != myinkui.RenderDirectUntiled || !bytes.Equal(document, labBytes(t, a)) {
		t.Fatal("direct untiled mode changed content or was not applied")
	}
	clickLab(t, tester, "读取统计")
	if a.stats.Peek().DirectRedraws == 0 {
		t.Fatal("direct redraw counter remained zero")
	}
	clickLab(t, tester, "分离直绘（有分离无瓦片）")
	if a.renderMode.Peek() != myinkui.RenderDirectSeparated || !bytes.Equal(document, labBytes(t, a)) {
		t.Fatal("direct separated mode changed content or was not applied")
	}
	clickLab(t, tester, "读取统计")
	if a.stats.Peek().DirectRedraws == 0 {
		t.Fatal("direct separated redraw counter remained zero")
	}
	clickLab(t, tester, "湿/干分离（#3770后·默认）")
	if a.renderMode.Peek() != myinkui.RenderWetDrySeparated {
		t.Fatal("separated render mode was not restored")
	}
}

func TestInkLabBenchmarkGenerateAndRun(t *testing.T) {
	a, tester := newInkLabTester(t)
	clickLab(t, tester, "压测")
	a.benchCount.Set(100)
	a.benchPoints.Set(16)
	clickLab(t, tester, "生成干笔迹")
	if a.editor.Document().Len() != 100 {
		t.Fatalf("generated %d strokes, want 100", a.editor.Document().Len())
	}
	clickLab(t, tester, "运行模拟压测")
	log := a.benchHistory.Peek()
	if log.Count != 1 || log.Items[0].DryStrokes != 100 || log.Items[0].Samples != 120 {
		t.Fatalf("unexpected benchmark result: %+v", log)
	}
	if !strings.Contains(a.notice.Peek(), "压测完成") {
		t.Fatalf("unexpected notice: %q", a.notice.Peek())
	}
}

func TestInkLabCacheApplyResetAndConfigRoundTrip(t *testing.T) {
	a, tester := newInkLabTester(t)
	labStroke(t, tester)
	before := labBytes(t, a)
	stroke := a.editor.Snapshot().StrokeAt(0)
	if err := a.editor.SetSelection([]ink.StrokeID{stroke.ID()}, false); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	clickLab(t, tester, "渲染")
	labKey(t, tester, "调节干墨迹缓存目标", ui.KeyEnd)
	labKey(t, tester, "调节湿墨迹缓存目标", ui.KeyEnd)
	clickLab(t, tester, "应用渲染与缓存参数")
	if rc := a.renderCfg.Peek(); rc.DryBytes != 256<<20 || rc.WetBytes != 128<<20 {
		t.Fatalf("cache targets=%+v", rc)
	}
	if !bytes.Equal(before, labBytes(t, a)) || a.editor.State().SelectionCount != 1 {
		t.Fatal("cache rebuild changed content or selection")
	}
	clickLab(t, tester, "复制参数")
	var cfg labConfig
	raw := mygo.Clipboard.ReadText()
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Render.DryBytes != 256<<20 {
		t.Fatalf("copied render config mismatch: %+v", cfg.Render)
	}
	clickLab(t, tester, "恢复默认")
	if a.renderCfg.Peek().DryBytes != 64<<20 || !bytes.Equal(before, labBytes(t, a)) {
		t.Fatal("reset settings failed or erased ink")
	}
	clickLab(t, tester, "导入剪贴板")
	if a.renderCfg.Peek().DryBytes != 256<<20 {
		t.Fatalf("clipboard import did not restore render config: %+v", a.renderCfg.Peek())
	}
	clickLab(t, tester, "撤销")
	if a.editor.Document().Len() != 0 {
		t.Fatal("cache/reset/import lost the original undo record")
	}
	clickLab(t, tester, "重做")
	if !bytes.Equal(before, labBytes(t, a)) {
		t.Fatal("redo after cache/reset/import changed ink")
	}
}

func TestInkLabDocumentFileAndTransform(t *testing.T) {
	a, tester := newInkLabTester(t)
	labStroke(t, tester)
	stroke := a.editor.Snapshot().StrokeAt(0)
	if err := a.editor.SetSelection([]ink.StrokeID{stroke.ID()}, false); err != nil {
		t.Fatal(err)
	}
	origBounds := a.editor.SelectionBounds()
	clickLab(t, tester, "文档")
	a.txDX.Set(25)
	clickLab(t, tester, "应用变换到选中")
	if a.editor.SelectionBounds().Min.X <= origBounds.Min.X {
		t.Fatal("numeric transform did not move selected stroke")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.myink")
	a.filePath.Set(path)
	clickLab(t, tester, "保存 .myink")
	if a.errorText.Peek() != "" {
		t.Fatalf("save failed: %s", a.errorText.Peek())
	}
	clickLab(t, tester, "清空")
	if a.editor.Document().Len() != 0 {
		t.Fatal("clear failed")
	}
	clickLab(t, tester, "打开 .myink")
	if a.errorText.Peek() != "" || a.editor.Document().Len() != 1 {
		t.Fatalf("open failed: len=%d err=%q", a.editor.Document().Len(), a.errorText.Peek())
	}
}

func TestInkLabInvalidColor(t *testing.T) {
	a, tester := newInkLabTester(t)
	original := a.editor.Brush().Color
	if err := tester.Focus("RGB 颜色"); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(ui.Cmd, ui.KeyA)
	tester.KeyRelease(ui.Cmd, ui.KeyA)
	tester.Type("#GG0000")
	clickLab(t, tester, "应用颜色")
	if a.editor.Brush().Color != original || a.errorText.Peek() == "" {
		t.Fatal("invalid color changed ink or produced no visible error")
	}
	if err := tester.Focus("RGB 颜色"); err != nil {
		t.Fatal(err)
	}
	tester.KeyPress(ui.Cmd, ui.KeyA)
	tester.KeyRelease(ui.Cmd, ui.KeyA)
	tester.Type("#2563EB")
	clickLab(t, tester, "应用颜色")
	want := ink.Color{R: 37, G: 99, B: 235, A: original.A}
	if a.editor.Brush().Color != want || a.errorText.Peek() != "" {
		t.Fatalf("valid color=%+v error=%q", a.editor.Brush().Color, a.errorText.Peek())
	}
}
