package main

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	tinadecui "github.com/wwiinnddyy/myinkgo/examples/inklab/tinadecui"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

const labInspectorWidth float32 = 396

func labButton(label, key string, variant tinadecui.ButtonVariant, onClick func()) ui.Element {
	button := tinadecui.ButtonWith(ui.Current(), label, tinadecui.ButtonOptions{
		Variant: variant, Size: tinadecui.SizeSM, OnClick: onClick,
	})
	if key != "" {
		button.Key(key)
	}
	return button
}

func sectionTitle(t tinadecui.Tokens, text string) {
	ui.Text(text).Style(style.FontSize(t.Type.Compact), style.FontWeight(600), style.TextColor(t.TextPrimary))
}

func sectionHint(t tinadecui.Tokens, text string) {
	ui.Text(text).Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextMuted), style.LineHeight(1.35))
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
	off := a.editor.Observe(func(update ink.Update) {
		if update.State {
			a.refresh()
		}
	})
	ui.OnCleanup(off)
	ui.OnCleanup(func() { tinadecui.ReleaseTheme(c) })

	ui.DynamicOn(a.dark.Get, func(isDark bool) {
		t := tinadecui.LightTokens().WithBodyFont(13)
		if isDark {
			t = tinadecui.DarkTokens().WithBodyFont(13)
		}
		tinadecui.ApplyTheme(c, t)
		ui.Dynamic(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(tinadecui.Space(3)), style.Gap(tinadecui.Space(2)), style.Background(t.Canvas)).Children(func() {
				a.header(c, t, isDark)
				ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(tinadecui.Space(3))).Children(func() {
					a.paperView(c, t)
					a.inspector(c, t)
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(tinadecui.Space(2)), style.Wrap(true)).Children(func() {
					ui.Text(a.notice).Key("notice").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary), style.Grow(1), style.MinWidth(0))
					ui.Text(a.errorText).Role(ui.RoleAlert).Key("error").Hidden(func() bool { return a.errorText.Get() == "" }).Style(style.FontSize(t.Type.Compact), style.TextColor(t.Danger))
				})
			})
		})
	})
}

func (a *labApp) header(c *ui.Context, t tinadecui.Tokens, isDark bool) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(tinadecui.Space(2)), style.Wrap(true)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(180), style.Gap(2)).Children(func() {
			ui.Text("Myinkgo Ink Lab").Style(style.FontSize(t.Type.PageTitle), style.FontWeight(600), style.TextColor(t.TextPrimary))
			ui.Text("全参数墨迹试验台 & #3770 湿/干分离压测 · MyGo").Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextSecondary))
		})
		ui.DynamicOn(a.paper.Get, func(mode paperMode) {
			ui.Dynamic(func() {
				ui.Row().Style(style.Gap(tinadecui.Space(1))).Children(func() {
					for _, item := range []struct {
						label, key string
						mode       paperMode
					}{
						{"纯色", "paper-plain", paperPlain},
						{"网格", "paper-grid", paperGrid},
						{"点阵", "paper-dots", paperDots},
						{"透明", "paper-checker", paperChecker},
					} {
						m := item.mode
						v := tinadecui.ButtonGhost
						if m == mode {
							v = tinadecui.ButtonSecondary
						}
						labButton(item.label, item.key, v, func() { a.paper.Set(m) }).Checked(m == mode)
					}
				})
			})
		})
		themeLabel := "深色"
		if isDark {
			themeLabel = "浅色"
		}
		labButton(themeLabel, "toggle-theme", tinadecui.ButtonGhost, func() { a.dark.Set(!a.dark.Peek()) })
		labButton("导入剪贴板", "import-clipboard", tinadecui.ButtonSecondary, a.importFromClipboard)
		labButton("复制参数", "copy-settings", tinadecui.ButtonSecondary, a.copySettings)
		labButton("恢复默认", "reset-settings", tinadecui.ButtonOutline, a.resetSettings)
	})
}

func (a *labApp) paperBackground(p *ui.Painter, box ui.Rect, mode paperMode, isDark bool) {
	if mode == paperPlain {
		return
	}
	lineColor := style.RGBA(15, 23, 42, 0.08)
	dotColor := style.RGBA(15, 23, 42, 0.16)
	checkA := style.RGBA(241, 245, 249, 1)
	checkB := style.RGBA(226, 232, 240, 1)
	if isDark {
		lineColor = style.RGBA(255, 255, 255, 0.07)
		dotColor = style.RGBA(255, 255, 255, 0.16)
		checkA = style.RGBA(24, 24, 27, 1)
		checkB = style.RGBA(39, 39, 42, 1)
	}
	p.Clip(box, tinadecui.RadiusIsland, func() {
		switch mode {
		case paperGrid:
			const step float32 = 32
			for x := box.X + step; x < box.X+box.W; x += step {
				p.Line(x, box.Y, x, box.Y+box.H, 1, lineColor)
			}
			for y := box.Y + step; y < box.Y+box.H; y += step {
				p.Line(box.X, y, box.X+box.W, y, 1, lineColor)
			}
		case paperDots:
			const step float32 = 28
			for y := box.Y + step; y < box.Y+box.H; y += step {
				for x := box.X + step; x < box.X+box.W; x += step {
					p.Fill(ui.Rect{X: x - 1, Y: y - 1, W: 2, H: 2}, dotColor, 1)
				}
			}
		case paperChecker:
			const step float32 = 20
			row := 0
			for y := box.Y; y < box.Y+box.H; y += step {
				col := 0
				for x := box.X; x < box.X+box.W; x += step {
					c := checkA
					if (row+col)%2 == 1 {
						c = checkB
					}
					p.Fill(ui.Rect{X: x, Y: y, W: step, H: step}, c, 0)
					col++
				}
				row++
			}
		}
	})
}

func (a *labApp) paperView(c *ui.Context, t tinadecui.Tokens) {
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
		ui.DynamicOn(a.renderCfg.Get, func(rc renderConfig) {
			ui.DynamicOn(a.paper.Get, func(pm paperMode) {
				ui.Dynamic(func() {
					paperBG := t.Panel
					if pm == paperChecker {
						paperBG = style.Transparent
					}
					a.liveStats = new(myinkui.Stats)
					a.canvas = ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Radius(tinadecui.RadiusIsland), style.BorderWidth(1), style.BorderColor(t.BorderDefault), style.Overflow(style.Clip)).Children(func() {
						ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Insets(0)).Draw(func(p *ui.Painter, box ui.Rect) {
							a.paperBackground(p, box, pm, t.Dark)
						})
						myinkui.CanvasWithOptions(a.editor, myinkui.Options{
							Stats:                   a.liveStats,
							OnError:                 a.report,
							OnSample:                a.onSample,
							DryCacheBytes:           rc.DryBytes,
							WetCacheBytes:           rc.WetBytes,
							TileDIP:                 rc.TileDIP,
							TileGutter:              rc.TileGutter,
							SpanSegments:            rc.SpanSegments,
							MaxDensity:              rc.MaxDensity,
							TessellationTolerance:   rc.TessellationTolerance,
							ScrollZoomSensitivity:   rc.ScrollZoomSensitivity,
							ForceWetPolyline:        rc.ForceWetPolyline,
							NaiveHighlighterOverlap: rc.NaiveHighlighterOverlap,
							RenderMode:              rc.Mode,
						}, style.Background(paperBG)).Key("ink-canvas").Label("试写画布")
					})
				})
			})
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(tinadecui.Space(2)), style.Wrap(true)).Children(func() {
			ui.Text(a.status).Role(ui.RoleStatus).Key("status").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary))
			ui.Spacer()
			labButton("−", "zoom-out", tinadecui.ButtonGhost, func() { a.zoom(.8) }).Label("缩小")
			labButton("100%", "zoom-reset", tinadecui.ButtonGhost, func() { a.report(a.editor.ResetViewport()) }).Label("重置视图")
			labButton("+", "zoom-in", tinadecui.ButtonGhost, func() { a.zoom(1.25) }).Label("放大")
			labButton("适合画布", "zoom-fit", tinadecui.ButtonGhost, a.fit)
		})
		tinadecui.IslandWith(c, tinadecui.IslandOptions{Padding: tinadecui.Space(2), Gap: tinadecui.Space(1), Background: t.Panel, Border: t.BorderDefault}, func() {
			ui.Text(func() string {
				if !a.hasSample.Get() {
					return "采样遥测：等待输入 · 落笔或移动手写笔/鼠标以显示压感、倾角(TiltX/Y)、旋转(Twist)、时间戳来源与模型步数。"
				}
				si := a.sampleInfo.Get()
				in := si.Input
				dev := "鼠标"
				switch in.Device {
				case ink.Stylus:
					dev = "手写笔"
				case ink.Finger:
					dev = "手指"
				}
				clk := "回退时钟"
				if si.NativeClock {
					clk = "原生时钟"
				}
				pk := "无"
				if in.Sample.PressureKnown {
					pk = fmt.Sprintf("%.3f", in.Sample.Pressure)
				}
				ms := a.modelStats.Get()
				return fmt.Sprintf("%s · (%6.1f, %6.1f) · 压感 %s · Tilt (%.1f°, %.1f°) · Twist %.1f° · %s Δt=%.2fms · 模型 采样%d/步%d/末步%d/预测%d",
					dev, in.Sample.Position.X, in.Sample.Position.Y, pk, in.Sample.TiltX, in.Sample.TiltY, in.Sample.Twist, clk, si.DeltaMS,
					ms.Samples, ms.Steps, ms.LastSteps, ms.PredictionSteps)
			}).Key("sample-hud").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextSecondary), style.LineHeight(1.4))
		})
	})
}

func (a *labApp) inspector(c *ui.Context, t tinadecui.Tokens) {
	island := tinadecui.IslandWith(c, tinadecui.IslandOptions{Padding: tinadecui.Space(3), Gap: tinadecui.Space(2), Background: t.Panel, Border: t.BorderDefault}, func() {
		ui.Column().Style(style.Width(labInspectorWidth), style.NoShrink(true), style.Height(style.Fill), style.MinHeight(0), style.Gap(tinadecui.Space(2))).Key("inspector").Children(func() {
			ui.Text("参数检查器").Style(style.FontSize(t.Type.Section), style.FontWeight(600), style.TextColor(t.TextPrimary))
			ui.DynamicOn(a.tab.Get, func(tab int) {
				ui.Dynamic(func() {
					tinadecui.SegmentedTabsControlled(c, tab, []string{"画笔", "模型", "渲染", "压测", "文档"}, a.tab.Set).Key("settings-tabs").Style(style.Width(style.Fill))
				})
			})
			ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(2)), style.Padding(tinadecui.Space(1))).Children(func() {
					ui.DynamicOn(a.tab.Get, func(tab int) {
						ui.Dynamic(func() {
							switch tab {
							case 0:
								a.brushControls(c, t)
							case 1:
								a.modelControls(c, t)
							case 2:
								a.renderControls(c, t)
							case 3:
								a.benchControls(c, t)
							case 4:
								a.documentControls(c, t)
							}
						})
					})
				})
			})
		})
	})
	island.Style(style.Height(style.Fill), style.MinHeight(0), style.NoShrink(true))
}

func numberControl(t tinadecui.Tokens, label, key, format string, value *ui.Signal[float64], lo, hi, step float64, changed func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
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
			return "荧光笔 · 等宽圆头；默认单次混合（可在渲染页对照朴素叠画）"
		}
		switch a.tip.Get() {
		case ink.FountainTip:
			return "书法钢笔 · 椭圆方向笔锋 + 速度收细 + 起收笔锋锐"
		case ink.BrushPenTip:
			return "毛笔软笔 · 强压感张弛 + 显著起收锋 + 速度与倾角动态"
		case ink.ChiselTip:
			return "斜锋笔 · 方向/倾斜/旋转改变有效笔宽"
		case ink.PencilTip:
			return "铅笔素描 · 细锋高 Gamma + 倾角侧锋加宽"
		case ink.BallpointTip:
			return "圆珠笔 · 低压感波动的稳定细线"
		case ink.MarkerTip:
			return "马克笔 · 恒定宽度，忽略压感"
		default:
			return "圆头钢笔 · 半径由压感或移动速度决定"
		}
	}).Style(style.FontSize(t.Type.Compact), style.TextColor(t.TextPrimary))
	sectionTitle(t, "笔锋预设")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for i, label := range []string{"圆头钢笔", "书法钢笔", "毛笔软笔", "斜锋书法", "铅笔素描", "圆珠笔", "平头马克", "荧光笔"} {
			preset := i
			labButton(label, fmt.Sprintf("brush-preset-%d", i), tinadecui.ButtonSecondary, func() { a.useBrushPreset(preset) })
		}
	})
	ui.Toggle(a.fingers, "允许手指画墨迹").Key("finger-drawing").OnChange(func() { a.editor.SetFingerDrawing(a.fingers.Peek()) })
	sectionTitle(t, "笔锋形状与端点")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for _, item := range []struct {
			label string
			tip   ink.TipKind
			key   string
		}{
			{"圆头", ink.RoundTip, "tip-round"},
			{"钢笔", ink.FountainTip, "tip-fountain"},
			{"毛笔", ink.BrushPenTip, "tip-brush"},
			{"斜锋", ink.ChiselTip, "tip-chisel"},
			{"铅笔", ink.PencilTip, "tip-pencil"},
			{"圆珠", ink.BallpointTip, "tip-ballpoint"},
			{"马克", ink.MarkerTip, "tip-marker"},
		} {
			item := item
			labButton(item.label, item.key, tinadecui.ButtonGhost, func() { a.setTip(item.tip) }).Checked(func() bool { return a.tip.Get() == item.tip })
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("圆端", "cap-round", tinadecui.ButtonGhost, func() { a.setCapStyle(ink.RoundCap) }).Checked(func() bool { return a.capStyle.Get() == ink.RoundCap })
		labButton("平端", "cap-flat", tinadecui.ButtonGhost, func() { a.setCapStyle(ink.FlatCap) }).Checked(func() bool { return a.capStyle.Get() == ink.FlatCap })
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
	numberControl(t, "笔宽", "brush-width", "%.1f DIP", a.width, .5, 80, .5, a.applyBrush)
	numberControl(t, "不透明度", "brush-opacity", "%.0f / 255", a.opacity, 0, 255, 1, a.applyBrush)
	numberControl(t, "最小压感半径比例", "pressure-minimum", "%.2f", a.minimumPressure, 0, 1, .01, a.applyBrush)
	numberControl(t, "压感 Gamma", "pressure-gamma", "%.2f", a.gamma, .1, 3, .05, a.applyBrush)
	numberControl(t, "起笔收锋 TaperStart", "taper-start", "%.2f", a.taperStart, 0, 1, .05, a.applyBrush)
	numberControl(t, "收笔出锋 TaperEnd", "taper-end", "%.2f", a.taperEnd, 0, 1, .05, a.applyBrush)
	numberControl(t, "速度笔宽调制", "velocity-width", "%+.2f", a.velocityWidth, -.8, .8, .05, a.applyBrush)
	numberControl(t, "斜锋角度", "nib-angle", "%.0f°", a.nibAngle, -180, 180, 5, a.applyBrush)
	numberControl(t, "斜锋窄宽比", "nib-aspect", "%.2f", a.nibAspect, .05, 1, .05, a.applyBrush)
	tinadecui.Divider(c)
	sectionTitle(t, "倾角与旋转动态（#3797）")
	numberControl(t, "倾角笔宽增益", "tilt-width-gain", "%.2f×", a.tiltWidthGain, 0, 3, .05, a.applyBrush)
	numberControl(t, "倾角扁平增益", "tilt-aspect-gain", "%.2f", a.tiltAspectGain, 0, 1, .05, a.applyBrush)
	ui.Toggle(a.tiltAffectsAngle, "倾角驱动斜锋角度").Key("tilt-angle").OnChange(a.applyBrush)
	ui.Toggle(a.twistAffectsAngle, "笔身旋转(Twist)驱动角度").Key("twist-angle").OnChange(a.applyBrush)
	ui.Toggle(a.smoothing, "自然平滑").Key("smoothing").OnChange(a.applyBrush)
	ui.Toggle(a.constantFallback, "无压感时使用等宽").Key("missing-pressure").OnChange(a.applyBrush)
	tinadecui.Divider(c)
	sectionTitle(t, "橡皮选项（整笔/局部 · Inkeys 风格模式与过滤）")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("整笔擦除", "eraser-whole", tinadecui.ButtonGhost, func() { a.report(a.editor.SetTool(ink.WholeEraserTool)) }).Checked(func() bool { return a.state.Get().Tool == ink.WholeEraserTool })
		labButton("局部擦除", "eraser-partial", tinadecui.ButtonGhost, func() { a.report(a.editor.SetTool(ink.PartialEraserTool)) }).Checked(func() bool { return a.state.Get().Tool == ink.PartialEraserTool })
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("固定橡皮", "eraser-fixed", tinadecui.ButtonGhost, func() { a.setEraserBehavior(ink.FixedEraser) }).Checked(func() bool { return a.eraserBehavior.Get() == ink.FixedEraser })
		labButton("速度橡皮", "eraser-speed", tinadecui.ButtonGhost, func() { a.setEraserBehavior(ink.SpeedEraser) }).Checked(func() bool { return a.eraserBehavior.Get() == ink.SpeedEraser })
		labButton("压感橡皮", "eraser-pressure", tinadecui.ButtonGhost, func() { a.setEraserBehavior(ink.PressureEraser) }).Checked(func() bool { return a.eraserBehavior.Get() == ink.PressureEraser })
		labButton("手掌橡皮", "eraser-palm", tinadecui.ButtonGhost, func() { a.setEraserBehavior(ink.PalmEraser) }).Checked(func() bool { return a.eraserBehavior.Get() == ink.PalmEraser })
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("擦除全部", "eraser-filter-all", tinadecui.ButtonGhost, func() { a.setEraserFilter(ink.EraseAll) }).Checked(func() bool { return a.eraserFilter.Get() == ink.EraseAll })
		labButton("仅钢笔", "eraser-filter-pen", tinadecui.ButtonGhost, func() { a.setEraserFilter(ink.ErasePenOnly) }).Checked(func() bool { return a.eraserFilter.Get() == ink.ErasePenOnly })
		labButton("仅荧光笔", "eraser-filter-hl", tinadecui.ButtonGhost, func() { a.setEraserFilter(ink.EraseHighlighterOnly) }).Checked(func() bool { return a.eraserFilter.Get() == ink.EraseHighlighterOnly })
	})
	numberControl(t, "橡皮半径", "eraser-radius", "%.0f DIP", a.eraser, 2, 64, 1, func() { a.setEraserRadius(a.eraser.Peek()) })
	for _, ctrl := range a.eraserCtrls {
		numberControl(t, ctrl.label, ctrl.key, ctrl.format, ctrl.value, ctrl.lo, ctrl.hi, ctrl.step, a.applyEraserOptions)
	}
}

func (a *labApp) modelControls(c *ui.Context, t tinadecui.Tokens) {
	sectionHint(t, "滤波 / 弹簧时间越大越平滑但跟随越慢；支持调节无压感速度曲线、最大积分步与追赶预测策略。")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for i, label := range []string{"轻度平滑", "默认平滑", "强平滑"} {
			level := i
			labButton(label, fmt.Sprintf("smoothing-preset-%d", i), tinadecui.ButtonSecondary, func() { a.preset(level) })
		}
	})
	for _, ctrl := range a.modelCtrls {
		numberControl(t, ctrl.label, ctrl.key, ctrl.format, ctrl.value, ctrl.lo, ctrl.hi, ctrl.step, a.applyModel)
	}
	ui.Toggle(a.disableNormalProjection, "禁用笔迹法线投影（对照最近点）").Key("disable-normal-proj").OnChange(a.applyModel)
	ui.Toggle(a.disableLoopMitigation, "禁用回环防收缩（对照纯弹簧）").Key("disable-loop-mit").OnChange(a.applyModel)
	ui.Toggle(a.disablePrediction, "关闭追赶预测尾部").Key("disable-prediction").OnChange(a.applyModel)
	ui.Toggle(a.retainRaw, "保留原始输入样本").Key("retain-raw").OnChange(a.applyModel)
	sectionHint(t, "采样率是模型目标，不会丢弃更高频真实输入。追赶尾部仅在最后真实点内收敛，不做未来外推。")
}

func (a *labApp) renderControls(c *ui.Context, t tinadecui.Tokens) {
	sectionTitle(t, "渲染实现对照（#3770 前 / 对照 / #3770 后）")
	sectionHint(t, "默认为「湿/干分离 + 瓦片（#3770 后）」。其余三种模式用于拆解“图层分离”和“瓦片缓存”各自的代价对照，不声称更快。")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("湿/干分离（#3770后·默认）", "render-separated", tinadecui.ButtonGhost, func() { a.setRenderMode(myinkui.RenderWetDrySeparated) }).Checked(func() bool { return a.renderMode.Get() == myinkui.RenderWetDrySeparated })
		labButton("单层直绘（#3770前）", "render-direct", tinadecui.ButtonGhost, func() { a.setRenderMode(myinkui.RenderDirectUntiled) }).Checked(func() bool { return a.renderMode.Get() == myinkui.RenderDirectUntiled })
		labButton("合并重绘（有瓦片无分离）", "render-combined", tinadecui.ButtonGhost, func() { a.setRenderMode(myinkui.RenderCombined) }).Checked(func() bool { return a.renderMode.Get() == myinkui.RenderCombined })
		labButton("分离直绘（有分离无瓦片）", "render-direct-sep", tinadecui.ButtonGhost, func() { a.setRenderMode(myinkui.RenderDirectSeparated) }).Checked(func() bool { return a.renderMode.Get() == myinkui.RenderDirectSeparated })
	})
	ui.Toggle(a.forceWetPolyline, "强制折线绘制（绕开掩码溢出对照）").Key("force-wet-polyline").OnChange(a.applyRender)
	ui.Toggle(a.naiveHighlighterOverlap, "荧光笔朴素叠画对照（禁用单次混合）").Key("naive-highlighter").OnChange(a.applyRender)
	sectionTitle(t, "瓦片尺寸（#3770 建议对比 256 / 512）")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for _, size := range []float64{128, 256, 512, 1024} {
			sz := size
			labButton(fmt.Sprintf("%.0f", sz), fmt.Sprintf("tile-size-%.0f", sz), tinadecui.ButtonGhost, func() { a.setTileDIP(sz) }).Checked(a.tileDIP.Get() == sz)
		}
	})
	for _, ctrl := range a.renderCtrls {
		numberControl(t, ctrl.label, ctrl.key, ctrl.format, ctrl.value, ctrl.lo, ctrl.hi, ctrl.step, nil)
	}
	numberControl(t, "干墨迹缓存目标", "dry-cache", "%.0f MiB", a.dryMiB, 1, 256, 1, nil)
	numberControl(t, "湿墨迹缓存目标", "wet-cache", "%.0f MiB", a.wetMiB, 1, 128, 1, nil)
	labButton("应用渲染与缓存参数", "apply-caches", tinadecui.ButtonPrimary, a.applyRender)
	sectionHint(t, "应用时重建视图缓存，不清空墨迹与历史。可见资源可超过目标。")
	tinadecui.Divider(c)
	labButton("读取统计", "refresh-stats", tinadecui.ButtonOutline, a.readStats)
	ui.Text(func() string {
		s := a.stats.Get()
		ms := a.modelStats.Get()
		hs := a.historyStats.Get()
		return fmt.Sprintf(
			"输入样本 / 重绘请求  %d / %d\n湿墨迹点 / Span / 瓦片  %d / %d / %d\n干瓦片构建 / 几何点  %d / %d\nCanvas / 合并 / 直绘(笔数)  %d / %d / %d(%d)\n干缓存  %.2f MiB / %d 瓦片（超额 %.2f）\n湿缓存  %.2f MiB / %d 瓦片（超额 %.2f）\n模型统计  采样 %d / 步 %d / 末步 %d / 预测 %d\n历史占用  %d 动作 (撤销 %d / 重做 %d) · %.2f MiB",
			s.PointerSamples, s.RepaintRequests,
			s.WetInputPoints, s.WetSpanBuilds, s.WetTileBuilds,
			s.DryTileBuilds, s.DryGeometryPoints,
			s.CanvasCreations, s.CombinedRedraws, s.DirectRedraws, s.DirectStrokesPainted,
			float64(s.DryBytes)/(1<<20), s.DryTiles, float64(s.DryOverage)/(1<<20),
			float64(s.WetBytes)/(1<<20), s.WetTiles, float64(s.WetOverage)/(1<<20),
			ms.Samples, ms.Steps, ms.LastSteps, ms.PredictionSteps,
			hs.Actions, hs.UndoActions, hs.RedoActions, float64(hs.Bytes)/(1<<20),
		)
	}).Key("render-stats").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextPrimary), style.LineHeight(1.7))
	sectionHint(t, "统计按需读取，不运行计时器；不含 GPU 驱动呈现耗时或笔到屏延迟。")
}

func (a *labApp) benchControls(c *ui.Context, t tinadecui.Tokens) {
	sectionTitle(t, "#3770 干笔迹压测场景")
	sectionHint(t, "生成大量确定性干笔迹，然后模拟一笔 120 采样的手写笔拖动，对比湿/干分离、合并重绘与 256/512 瓦片的工作计数。")
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for _, n := range []float64{200, 1000, 3000, 5000} {
			val := n
			labButton(fmt.Sprintf("%.0f笔", val), fmt.Sprintf("bench-preset-%.0f", val), tinadecui.ButtonGhost, func() { a.benchCount.Set(val) }).Checked(func() bool { return a.benchCount.Get() == val })
		}
	})
	numberControl(t, "干笔迹数量", "bench-count", "%.0f 笔", a.benchCount, 50, 5000, 50, nil)
	numberControl(t, "每笔采样点", "bench-points", "%.0f 点", a.benchPoints, 8, 64, 4, nil)
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		for i, label := range []string{"纯钢笔", "含荧光笔", "含斜锋"} {
			idx := i
			labButton(label, fmt.Sprintf("bench-mix-%d", i), tinadecui.ButtonGhost, func() { a.benchMix.Set(idx) }).Checked(func() bool { return a.benchMix.Get() == idx })
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("生成干笔迹", "bench-generate", tinadecui.ButtonSecondary, func() {
			a.generateDryStrokes(int(a.benchCount.Peek()), int(a.benchPoints.Peek()), a.benchMix.Peek())
		})
		labButton("运行模拟压测", "bench-run", tinadecui.ButtonPrimary, a.runBenchmark)
	})
	tinadecui.Divider(c)
	sectionTitle(t, "近期压测记录（最多 8 条）")
	ui.Text(func() string {
		log := a.benchHistory.Get()
		n := min(log.Count, len(log.Items))
		if n == 0 {
			return "尚未运行压测。"
		}
		out := ""
		for _, r := range log.Items[:n] {
			mode := "#3770后·分离瓦片"
			switch r.Mode {
			case myinkui.RenderCombined:
				mode = "合并瓦片"
			case myinkui.RenderDirectUntiled:
				mode = "#3770前·单层直绘"
			case myinkui.RenderDirectSeparated:
				mode = "分离直绘"
			}
			out += fmt.Sprintf("%s [%s·T%.0f·S%d] 干%d笔 · %.2fms\n  重绘%d 湿Span%d 干瓦片%d 合并%d 直绘%d(%d) 干%.1fMiB\n",
				r.Label, mode, r.TileDIP, r.SpanSegs, r.DryStrokes, float64(r.ElapsedUS)/1000,
				r.Repaints, r.WetSpans, r.DryTiles, r.Combined, r.Direct, r.DirectInk, r.DryBytesMiB)
		}
		return out
	}).Key("bench-results").Style(style.FontSize(t.Type.Meta), style.TextColor(t.TextPrimary), style.LineHeight(1.55))
}

func (a *labApp) documentControls(c *ui.Context, t tinadecui.Tokens) {
	sectionTitle(t, ".myink 编解码与 DecodeOptions")
	ui.TextInput(a.filePath).Label("文件路径").Key("file-path").Style(style.Width(style.Fill))
	ui.Row().Style(style.Width(style.Fill), style.Gap(tinadecui.Space(1)), style.Wrap(true)).Children(func() {
		labButton("保存 .myink", "save-file", tinadecui.ButtonSecondary, a.saveFile)
		labButton("打开 .myink", "open-file", tinadecui.ButtonOutline, a.openFile)
	})
	tinadecui.Divider(c)
	sectionTitle(t, "选中墨迹数值变换")
	numberControl(t, "水平位移 DX", "tx-dx", "%.0f DIP", a.txDX, -400, 400, 5, nil)
	numberControl(t, "垂直位移 DY", "tx-dy", "%.0f DIP", a.txDY, -400, 400, 5, nil)
	numberControl(t, "缩放比例", "tx-scale", "%.2f×", a.txScale, .2, 4, .05, nil)
	numberControl(t, "旋转角度", "tx-rot", "%.0f°", a.txRotDeg, -180, 180, 5, nil)
	labButton("应用变换到选中", "apply-transform", tinadecui.ButtonSecondary, a.applyTransform)
	tinadecui.Divider(c)
	sectionTitle(t, "历史保留上限")
	numberControl(t, "最大动作数", "hist-max-actions", "%.0f", a.histMaxActions, 1, 500, 5, nil)
	numberControl(t, "历史内存目标", "hist-max-mib", "%.0f MiB", a.histMaxMiB, 1, 256, 1, nil)
	labButton("应用历史上限", "apply-history", tinadecui.ButtonSecondary, a.applyHistoryOptions)
	tinadecui.Divider(c)
	sectionTitle(t, "视口参数")
	for _, ctrl := range a.viewportCtrls {
		numberControl(t, ctrl.label, ctrl.key, ctrl.format, ctrl.value, ctrl.lo, ctrl.hi, ctrl.step, a.applyViewportOptions)
	}
	tinadecui.Divider(c)
	sectionTitle(t, "交互与命中容差")
	for _, ctrl := range a.interactionCtrls {
		numberControl(t, ctrl.label, ctrl.key, ctrl.format, ctrl.value, ctrl.lo, ctrl.hi, ctrl.step, a.applyInteractionOptions)
	}
	tinadecui.Divider(c)
	sectionTitle(t, "解码预算上限 (DecodeOptions)")
	numberControl(t, "最大文件大小", "dec-max-bytes", "%.0f MiB", a.decMaxBytesMiB, 1, 256, 1, nil)
	numberControl(t, "最大笔数", "dec-max-strokes", "%.0f", a.decMaxStrokes, 100, 200000, 500, nil)
	numberControl(t, "最大总点数", "dec-max-points", "%.0f", a.decMaxPoints, 1000, 2000000, 5000, nil)
	numberControl(t, "单笔最大点数", "dec-max-per-stroke", "%.0f", a.decMaxPerStroke, 100, 200000, 500, nil)
	numberControl(t, "最大单记录", "dec-max-record", "%.0f MiB", a.decMaxRecordMiB, 1, 256, 1, nil)
}
