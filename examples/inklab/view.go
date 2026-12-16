package main

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	tinadecui "github.com/wwiinnddyy/myinkgo/examples/inklab/tinadecui"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

func labButton(label, key string, variant tinadecui.ButtonVariant, onClick func()) ui.Element {
	button := tinadecui.ButtonWith(ui.Current(), label, tinadecui.ButtonOptions{
		Variant: variant, Size: tinadecui.SizeSM, OnClick: onClick,
	})
	if key != "" {
		button.Key(key)
	}
	return button
}

var labTools = [...]struct {
	label, key string
	tool       ink.Tool
}{
	{"钢笔", "tool-pen", ink.PenTool}, {"荧光笔", "tool-highlighter", ink.HighlighterTool},
	{"整笔擦", "tool-erase", ink.WholeEraserTool}, {"局部擦", "tool-erase-partial", ink.PartialEraserTool},
	{"矩选", "tool-select-box", ink.RectangleTool}, {"套索", "tool-lasso", ink.LassoTool}, {"平移", "tool-pan", ink.PanTool},
}

func (a *labApp) view() {
	c := ui.Current()
	t := tinadecui.LightTokens().WithBodyFont(13)
	tinadecui.ApplyTheme(c, t)
	ui.OnCleanup(func() { tinadecui.ReleaseTheme(c) })
	off := a.editor.Observe(func(update ink.Update) {
		if update.State {
			a.refresh()
		}
	})
	ui.OnCleanup(off)

	ui.Dynamic(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(tinadecui.Space(3)), style.Gap(tinadecui.Space(3)), style.Background(t.Canvas)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(tinadecui.Space(3)), style.Wrap(true)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Gap(tinadecui.Space(1))).Children(func() {
					ui.Text("Myinkgo Ink Lab").Style(style.FontSize(t.Type.PageTitle), style.FontWeight(600), style.TextColor(t.TextPrimary))
					ui.Text("MyGo 墨迹交互与参数试验台 · TinadecUI").Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextSecondary))
				})
				labButton("复制参数", "copy-settings", tinadecui.ButtonSecondary, a.copySettings)
				labButton("恢复默认", "reset-settings", tinadecui.ButtonOutline, a.resetSettings)
			})
			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(tinadecui.Space(3))).Children(func() {
				a.paper(c, t)
				a.inspector(c, t)
			})
			ui.Text(a.notice).Key("notice").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary), style.Width(style.Fill))
			ui.Text(a.errorText).Role(ui.RoleAlert).Key("error").Hidden(func() bool { return a.errorText.Get() == "" }).Style(style.FontSize(t.Type.Compact), style.TextColor(t.Danger))
		})
	})
}

func (a *labApp) paper(c *ui.Context, t tinadecui.Tokens) {
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.MinHeight(0), style.Gap(tinadecui.Space(2))).Children(func() {
		tinadecui.IslandWith(c, tinadecui.IslandOptions{Padding: tinadecui.Space(2), Gap: tinadecui.Space(1), Background: t.Panel, Border: t.BorderDefault}, func() {
			ui.Row().Role(ui.RoleToolbar).Label("墨迹工具").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(tinadecui.Space(1)), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(func() ink.Tool { return a.state.Get().Tool }, func(active ink.Tool) {
					ui.Dynamic(func() {
						for _, item := range labTools {
							tool := item.tool
							variant := tinadecui.ButtonGhost
							if tool == active {
								variant = tinadecui.ButtonPrimary
							}
							labButton(item.label, item.key, variant, func() { a.report(a.editor.SetTool(tool)) }).Checked(tool == active)
						}
					})
				})
				ui.Spacer()
				labButton("撤销", "undo", tinadecui.ButtonGhost, a.undo).Disabled(func() bool { return !a.state.Get().CanUndo })
				labButton("重做", "redo", tinadecui.ButtonGhost, a.redo).Disabled(func() bool { return !a.state.Get().CanRedo })
				labButton("删除选中", "delete", tinadecui.ButtonGhost, a.deleteSelection).Disabled(func() bool { return a.state.Get().SelectionCount == 0 })
				labButton("清空", "clear", tinadecui.ButtonOutline, a.clear)
			})
		})
		ui.DynamicOn(a.limits.Get, func(limits cacheLimits) {
			ui.DynamicOn(a.renderMode.Get, func(mode myinkui.RenderMode) {
				a.liveStats = new(myinkui.Stats)
				a.canvas = myinkui.CanvasWithOptions(a.editor, myinkui.Options{
					Stats: a.liveStats, OnError: a.report, DryCacheBytes: limits.Dry, WetCacheBytes: limits.Wet, RenderMode: mode,
				}, style.Background(t.Panel), style.Radius(tinadecui.RadiusIsland), style.BorderWidth(1), style.BorderColor(t.BorderDefault)).Key("ink-canvas").Label("试写画布")
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
			ui.Text(a.status).Role(ui.RoleStatus).Key("status").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
			ui.Spacer()
			labButton("−", "zoom-out", tinadecui.ButtonGhost, func() { a.zoom(.8) }).Label("缩小")
			labButton("100%", "zoom-reset", tinadecui.ButtonGhost, func() { a.report(a.editor.ResetViewport()) }).Label("重置视图")
			labButton("+", "zoom-in", tinadecui.ButtonGhost, func() { a.zoom(1.25) }).Label("放大")
			labButton("适合画布", "zoom-fit", tinadecui.ButtonGhost, a.fit)
		})
		ui.Text("触摸直接绘制（默认开启）；选中“平移”或关闭手指绘制后拖动平移。鼠标中键 / 空格也可平移，Ctrl/Cmd + 滚轮缩放。\n试写内容仅在本次运行中保留；鼠标宽度按速度模拟，真实压感需手写笔。这个窗口使用 TinadecUI 设计系统和 MyGo 公共绘图 API。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextMuted), style.LineHeight(1.45))
	})
}

func (a *labApp) inspector(c *ui.Context, t tinadecui.Tokens) {
	tinadecui.IslandWith(c, tinadecui.IslandOptions{Padding: tinadecui.Space(3), Gap: tinadecui.Space(2), Background: t.Panel, Border: t.BorderDefault}, func() {
		ui.Column().Style(style.Width(tinadecui.InspectorWidth), style.NoShrink(true), style.Height(style.Fill), style.MinHeight(0), style.Gap(tinadecui.Space(2))).Key("inspector").Children(func() {
			ui.Text("参数检查器").Style(style.FontSize(t.Type.Section), style.FontWeight(600), style.TextColor(t.TextPrimary))
			ui.Text("触摸绘制默认开启。笔锋、橡皮和渲染模式都会真实影响后续输入。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
			ui.DynamicOn(a.tab.Get, func(tab int) {
				ui.Dynamic(func() {
					tinadecui.SegmentedTabsControlled(c, tab, []string{"画笔", "平滑", "渲染"}, a.tab.Set).Key("settings-tabs").Style(style.Width(style.Fill))
				})
			})
			ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(3)), style.Padding(tinadecui.Space(1))).Children(func() {
					ui.DynamicOn(a.tab.Get, func(tab int) {
						ui.Dynamic(func() {
							switch tab {
							case 0:
								a.brushControls(c, t)
							case 1:
								a.modelControls(c, t)
							case 2:
								a.renderControls(c, t)
							}
						})
					})
				})
			})
		})
	})
}

func numberControl(c *ui.Context, t tinadecui.Tokens, label, key, format string, value *ui.Signal[float64], lo, hi, step float64, changed func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(tinadecui.Space(1))).Children(func() {
			ui.Text(label).Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextSecondary))
			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf(format, value.Get()) }).Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextPrimary))
		})
		control := ui.StepSlider(value, lo, hi, step).Key(key).Label("调节" + label).Style(style.Width(style.Fill))
		if changed != nil {
			control.OnChange(changed)
		}
	})
}

func (a *labApp) brushControls(c *ui.Context, t tinadecui.Tokens) {
	ui.Text(func() string {
		if a.state.Get().Tool == ink.HighlighterTool {
			return "荧光笔 · 等宽圆头；整笔仅混合一次"
		}
		switch a.tip.Get() {
		case ink.ChiselTip:
			return "斜锋笔 · 方向和角度改变有效笔宽"
		case ink.MarkerTip:
			return "马克笔 · 恒定宽度圆头"
		default:
			return "圆头钢笔 · 半径由压感或移动速度决定"
		}
	}).Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextPrimary))
	ui.Text("笔锋预设").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for i, label := range []string{"圆头钢笔", "铅笔", "书法斜锋", "马克笔", "荧光笔"} {
			preset := i
			labButton(label, fmt.Sprintf("brush-preset-%d", i), tinadecui.ButtonSecondary, func() { a.useBrushPreset(preset) })
		}
	})
	ui.Text("笔锋形状").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for _, item := range []struct {
			label string
			tip   ink.TipKind
			key   string
		}{{"圆头", ink.RoundTip, "tip-round"}, {"斜锋", ink.ChiselTip, "tip-chisel"}, {"马克", ink.MarkerTip, "tip-marker"}} {
			item := item
			labButton(item.label, item.key, tinadecui.ButtonGhost, func() { a.setTip(item.tip) }).Checked(a.tip.Get() == item.tip)
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for _, item := range []struct{ name, color string }{{"墨黑", "#182234"}, {"蓝", "#2563EB"}, {"朱红", "#DC2D41"}, {"金黄", "#FFCD28"}} {
			text := item.color
			labButton(item.name, "color-"+item.name, tinadecui.ButtonSecondary, func() { a.colorHex.Set(text); a.applyColor() })
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Align(style.Center)).Children(func() {
		ui.TextInput(a.colorHex).Label("RGB 颜色").Key("brush-color").Style(style.Width(style.Fill), style.MinWidth(0))
		labButton("应用", "apply-color", tinadecui.ButtonOutline, a.applyColor).Label("应用颜色")
	})
	numberControl(c, t, "笔宽", "brush-width", "%.1f DIP", a.width, .5, 80, .5, a.applyBrush)
	numberControl(c, t, "不透明度", "brush-opacity", "%.0f / 255", a.opacity, 0, 255, 1, a.applyBrush)
	numberControl(c, t, "最小压感半径比例", "pressure-minimum", "%.2f", a.minimumPressure, 0, 1, .01, a.applyBrush)
	numberControl(c, t, "压感 Gamma", "pressure-gamma", "%.2f", a.gamma, .1, 3, .05, a.applyBrush)
	numberControl(c, t, "斜锋角度", "nib-angle", "%.0f°", a.nibAngle, -180, 180, 5, a.applyBrush)
	numberControl(c, t, "斜锋窄宽比", "nib-aspect", "%.2f", a.nibAspect, .05, 1, .05, a.applyBrush)
	ui.Toggle(a.smoothing, "自然平滑").Key("smoothing").OnChange(a.applyBrush)
	ui.Toggle(a.constantFallback, "无压感时使用等宽").Key("missing-pressure").OnChange(a.applyBrush)
	ui.Text("橡皮行为").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("固定橡皮", "eraser-fixed", tinadecui.ButtonGhost, func() { a.setEraserBehavior(ink.FixedEraser) }).Checked(a.eraserBehavior.Get() == ink.FixedEraser)
		labButton("速度橡皮", "eraser-speed", tinadecui.ButtonGhost, func() { a.setEraserBehavior(ink.SpeedEraser) }).Checked(a.eraserBehavior.Get() == ink.SpeedEraser)
	})
	numberControl(c, t, "橡皮半径", "eraser-radius", "%.0f DIP", a.eraser, 2, 64, 1, func() { a.setEraserRadius(a.eraser.Peek()) })
	ui.Toggle(a.fingers, "允许手指画墨迹").Key("finger-drawing").OnChange(func() { a.editor.SetFingerDrawing(a.fingers.Peek()) })
}

func (a *labApp) modelControls(c *ui.Context, t tinadecui.Tokens) {
	ui.Text("滤波 / 弹簧响应时间越大，平滑越强，跟随也越慢。单位为输入 DIP 和毫秒。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for i, label := range []string{"轻度平滑", "默认平滑", "强平滑"} {
			level := i
			labButton(label, fmt.Sprintf("smoothing-preset-%d", i), tinadecui.ButtonSecondary, func() { a.preset(level) })
		}
	})
	for _, control := range a.model {
		numberControl(c, t, control.label, control.key, control.format, control.value, control.lo, control.hi, control.step, a.applyModel)
	}
	ui.Toggle(a.retainRaw, "保留原始输入样本").Key("retain-raw").OnChange(a.applyModel)
	ui.Text("采样率是模型目标，不会丢弃更高频的真实输入。追赶尾部不是对未来位置的预测。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextMuted))
}

func (a *labApp) renderControls(c *ui.Context, t tinadecui.Tokens) {
	ui.Text("渲染路径对照").Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextPrimary))
	ui.Text("分离模式是 #3770 的湿墨迹 / 干瓦片路径；合并重绘把两者放到同一个 MyGo 绘制层，用于比较重绘代价，不承诺更快。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("湿/干分离", "render-separated", tinadecui.ButtonGhost, func() { a.setRenderMode(myinkui.RenderWetDrySeparated) }).Checked(a.renderMode.Get() == myinkui.RenderWetDrySeparated)
		labButton("合并重绘", "render-combined", tinadecui.ButtonGhost, func() { a.setRenderMode(myinkui.RenderCombined) }).Checked(a.renderMode.Get() == myinkui.RenderCombined)
	})
	numberControl(c, t, "干墨迹缓存目标", "dry-cache", "%.0f MiB", a.dryMiB, 1, 128, 1, nil)
	numberControl(c, t, "湿墨迹缓存目标", "wet-cache", "%.0f MiB", a.wetMiB, 1, 64, 1, nil)
	labButton("应用缓存目标", "apply-caches", tinadecui.ButtonSecondary, a.applyCaches)
	ui.Text("应用时重建视图缓存，不清空墨迹与历史。可见资源可超过目标；这些不是 GPU 驱动总显存上限。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
	tinadecui.Divider(c)
	labButton("读取统计", "refresh-stats", tinadecui.ButtonOutline, func() {
		if a.liveStats != nil {
			a.stats.Set(*a.liveStats)
		}
	})
	ui.Text(func() string {
		s := a.stats.Get()
		return fmt.Sprintf("输入样本  %d\n湿墨迹点  %d\n湿跨度构建  %d\n干瓦片重建  %d\n合并重绘  %d\n干缓存  %.2f MiB / %d 瓦片\n湿缓存  %.2f MiB / %d 瓦片\n超额（干 / 湿）  %.2f / %.2f MiB", s.PointerSamples, s.WetInputPoints, s.WetSpanBuilds, s.DryTileBuilds, s.CombinedRedraws, float64(s.DryBytes)/(1<<20), s.DryTiles, float64(s.WetBytes)/(1<<20), s.WetTiles, float64(s.DryOverage)/(1<<20), float64(s.WetOverage)/(1<<20))
	}).Key("render-stats").Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextPrimary), style.LineHeight(1.8))
	ui.Text("统计按需读取，不运行计时器。这里只显示资源估算与工作计数，不是 GPU 呈现耗时或笔到屏延迟。").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextMuted))
}
