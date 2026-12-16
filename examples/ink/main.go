package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

type inkApp struct {
	editor                     *ink.Editor
	window                     *mygo.Window
	canvas                     ui.Element
	path, status, errorText    *ui.Signal[string]
	state                      *ui.Signal[ink.EditorState]
	width, radius              *ui.Signal[float64]
	smoothing, fingers, asking *ui.Signal[bool]
	currentPath                string
	pending                    func()
	pendingSavePath            string
}

var toolNames = [...]string{"Pen", "Highlighter", "Whole eraser", "Partial eraser", "Rectangle", "Lasso", "Pan"}

func newInkApp() (*inkApp, error) {
	editor, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{FingerDrawing: true})
	if err != nil {
		return nil, err
	}
	a := &inkApp{
		editor: editor,
		path:   ui.NewSignal(""), status: ui.NewSignal(""), errorText: ui.NewSignal(""),
		state: ui.NewSignal(editor.State()),
		width: ui.NewSignal(editor.Brush().Width), radius: ui.NewSignal(editor.EraserRadius()),
		smoothing: ui.NewSignal(editor.Brush().Smoothing == ink.SmoothingNatural),
		fingers:   ui.NewSignal(editor.FingerDrawing()), asking: ui.NewSignal(false),
	}
	a.refresh()
	return a, nil
}

func (a *inkApp) refresh() {
	s := a.editor.State()
	a.state.Set(s)
	a.width.Set(s.Brush.Width)
	a.smoothing.Set(s.Brush.Smoothing == ink.SmoothingNatural)
	a.radius.Set(a.editor.EraserRadius())
	a.fingers.Set(a.editor.FingerDrawing())
	clean := "saved"
	if s.Dirty {
		clean = "unsaved"
	}
	a.status.Set(fmt.Sprintf("%s · %.0f%% · %d selected · %d strokes · Undo: %t · Redo: %t · %s", toolNames[s.Tool], s.Viewport.Scale*100, s.SelectionCount, a.editor.Document().Len(), s.CanUndo, s.CanRedo, clean))
}

func (a *inkApp) report(err error) {
	if err != nil {
		a.errorText.Set(err.Error())
	}
}

func (a *inkApp) editBrush(change func(*ink.Brush)) {
	b := a.editor.Brush()
	change(&b)
	a.report(a.editor.SetBrush(b))
}

func (a *inkApp) undo()            { _, err := a.editor.Undo(); a.report(err) }
func (a *inkApp) redo()            { _, err := a.editor.Redo(); a.report(err) }
func (a *inkApp) deleteSelection() { _, err := a.editor.DeleteSelection(); a.report(err) }

// request settles provisional input before asking to replace committed content.
// The continuation is only called after a successful save, or explicit discard.
func (a *inkApp) request(next func(), savePath string) {
	a.editor.Cancel()
	if a.asking.Peek() {
		return
	}
	if !a.editor.Document().Dirty() {
		next()
		return
	}
	a.pending = next
	a.pendingSavePath = savePath
	a.asking.Set(true)
}

func (a *inkApp) continuePending() {
	next := a.pending
	a.pending = nil
	if next != nil {
		next()
	}
}

func (a *inkApp) newDocument() {
	a.request(func() {
		if err := a.editor.Load(ink.Snapshot{}); err != nil {
			a.report(err)
			return
		}
		a.currentPath = ""
		a.path.Set("")
		a.errorText.Set("")
	}, a.path.Peek())
}

var inkFilters = []mygo.FileFilter{{Name: "Myinkgo ink", Extensions: []string{"myink"}}}

func (a *inkApp) save(saveAs bool) bool {
	a.editor.Cancel()
	path := strings.TrimSpace(a.path.Peek())
	if saveAs || path == "" {
		var err error
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.window, Title: "Save ink", DefaultPath: a.currentPath, Filters: inkFilters})
		if err != nil {
			a.report(err)
			return false
		}
		if path == "" {
			return false
		}
	}
	if err := saveInk(path, a.editor.Snapshot()); err != nil {
		a.report(err)
		return false
	}
	a.currentPath = path
	a.path.Set(path)
	a.editor.MarkSaved()
	a.errorText.Set("")
	return true
}

func (a *inkApp) openDocument() {
	// Capture the requested input path before a dirty-prompt save can change it.
	target := strings.TrimSpace(a.path.Peek())
	a.request(func() {
		path := target
		if path == "" {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: "Open ink", Filters: inkFilters})
			if err != nil {
				a.report(err)
				return
			}
			if len(paths) == 0 {
				return
			}
			path = paths[0]
		}
		snapshot, err := loadInk(path)
		if err == nil {
			err = a.editor.Load(snapshot)
		}
		if err != nil {
			a.path.Set(a.currentPath)
			a.report(err)
			return
		}
		a.currentPath = path
		a.path.Set(path)
		a.errorText.Set("")
	}, a.currentPath)
}

func (a *inkApp) zoom(factor float64) {
	b := a.canvas.LayoutBounds()
	a.report(a.editor.Zoom(ink.Vec{X: float64(b.W) / 2, Y: float64(b.H) / 2}, factor))
}

func (a *inkApp) fit() {
	b := a.canvas.LayoutBounds()
	a.report(a.editor.Fit(ink.Vec{X: float64(b.W), Y: float64(b.H)}))
}

func (a *inkApp) view() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(242, 244, 248))).Children(func() {
		off := a.editor.Observe(func(update ink.Update) {
			if update.State {
				a.refresh()
			}
		})
		ui.OnCleanup(off)
		ui.Row().Role(ui.RoleToolbar).Label("Ink tools").Style(style.Gap(4), style.Padding(6), style.Wrap(true)).Children(func() {
			keys := [...]string{"tool-pen", "tool-highlighter", "tool-eraser-whole", "tool-eraser-partial", "tool-rectangle", "tool-lasso", "tool-pan"}
			for i, name := range toolNames {
				tool := ink.Tool(i)
				ui.Button(name).Key(keys[i]).Checked(func() bool { return a.state.Get().Tool == tool }).OnClick(func() { a.report(a.editor.SetTool(tool)) })
			}
			ui.Button("Undo").Key("undo").Disabled(func() bool { return !a.state.Get().CanUndo }).OnClick(a.undo)
			ui.Button("Redo").Key("redo").Disabled(func() bool { return !a.state.Get().CanRedo }).OnClick(a.redo)
			ui.Button("Delete").Key("delete").Disabled(func() bool { return a.state.Get().SelectionCount == 0 }).OnClick(a.deleteSelection)
		})
		ui.Row().Role(ui.RoleToolbar).Label("Brush and navigation").Style(style.Gap(6), style.Padding(0, 6, 6), style.Wrap(true), style.Align(style.Center)).Children(func() {
			for _, color := range []struct {
				name  string
				value ink.Color
			}{
				{"Black", ink.Color{R: 24, G: 34, B: 52, A: 255}}, {"Blue", ink.Color{R: 30, G: 100, B: 220, A: 255}},
				{"Red", ink.Color{R: 220, G: 45, B: 65, A: 255}}, {"Yellow", ink.Color{R: 255, G: 205, B: 40, A: 255}},
			} {
				ui.Button(color.name).Label(color.name + " ink").Key("color-" + strings.ToLower(color.name)).Checked(func() bool {
					selected := a.state.Get().Brush.Color
					return selected.R == color.value.R && selected.G == color.value.G && selected.B == color.value.B
				}).OnClick(func() {
					a.editBrush(func(b *ink.Brush) { alpha := b.Color.A; b.Color = color.value; b.Color.A = alpha })
				})
			}
			ui.Text("Width")
			ui.StepSlider(a.width, 1, 60, 1).Label("Brush width").Key("brush-width").Style(style.Width(90)).OnChange(func() { a.editBrush(func(b *ink.Brush) { b.Width = a.width.Peek() }) })
			ui.Toggle(a.smoothing, "Smooth").Label("Smoothing").Key("smoothing").OnChange(func() {
				a.editBrush(func(b *ink.Brush) {
					b.Smoothing = ink.SmoothingOff
					if a.smoothing.Peek() {
						b.Smoothing = ink.SmoothingNatural
					}
				})
			})
			ui.Text("Eraser")
			ui.StepSlider(a.radius, 2, 64, 1).Label("Eraser radius").Key("eraser-radius").Style(style.Width(90)).OnChange(func() { a.report(a.editor.SetEraserRadius(a.radius.Peek())) })
			ui.Toggle(a.fingers, "Finger ink").Label("Finger drawing").Key("finger-drawing").OnChange(func() { a.editor.SetFingerDrawing(a.fingers.Peek()) })
			ui.Button("Zoom +").Label("Zoom in").Key("zoom-in").OnClick(func() { a.zoom(1.25) })
			ui.Button("Zoom −").Label("Zoom out").Key("zoom-out").OnClick(func() { a.zoom(.8) })
			ui.Button("Reset").Label("Reset zoom").Key("zoom-reset").OnClick(func() { a.report(a.editor.ResetViewport()) })
			ui.Button("Fit").Label("Fit ink").Key("zoom-fit").OnClick(a.fit)
		})
		ui.Row().Role(ui.RoleToolbar).Label("Ink files").Style(style.Gap(6), style.Padding(0, 6, 6), style.Align(style.Center)).Children(func() {
			ui.Button("New").Key("new").OnClick(a.newDocument)
			ui.Button("Open").Key("open").OnClick(a.openDocument)
			ui.Button("Save").Key("save").OnClick(func() { a.save(false) })
			ui.Button("Save as…").Label("Save as").Key("save-as").OnClick(func() { a.save(true) })
			ui.TextInput(a.path).Label("File path").Key("file-path").Style(style.Width(style.Fill), style.MinWidth(120))
		})
		a.canvas = myinkui.CanvasWithOptions(a.editor, myinkui.Options{OnError: a.report}).Key("ink-canvas")
		ui.Text(a.status).Role(ui.RoleStatus).Key("status").Style(style.Padding(4, 8), style.FontSize(12))
		ui.Text(a.errorText).Role(ui.RoleAlert).Key("error").Hidden(func() bool { return a.errorText.Get() == "" }).Style(style.Padding(4, 8), style.TextColor(style.RGB(180, 25, 35)))
		ui.AlertDialog(a.asking, "Save changes?", "Save your ink before continuing?",
			ui.AlertButton{Label: "Cancel", OnClick: func() { a.pending = nil }},
			ui.AlertButton{Label: "Discard", Destructive: true, OnClick: a.continuePending},
			ui.AlertButton{Label: "Save", OnClick: func() {
				// Opening a different path must save the current document to its
				// own path, not overwrite the file about to be opened.
				originalPath := a.path.Peek()
				a.path.Set(a.pendingSavePath)
				if a.save(false) {
					a.continuePending()
				} else {
					a.path.Set(originalPath)
					a.pending = nil
				}
			}},
		)
		ui.Shortcut(ui.Cmd, ui.KeyN, a.newDocument)
		ui.Shortcut(ui.Cmd, ui.KeyO, a.openDocument)
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.save(false) })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { a.save(true) })
		ui.Shortcut(ui.Cmd, ui.KeyZ, a.undo)
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, a.redo)
		ui.Shortcut(ui.Ctrl, ui.KeyY, a.redo)
		ui.Shortcut(0, ui.KeyDelete, a.deleteSelection)
		ui.Shortcut(0, ui.KeyBackspace, a.deleteSelection)
		ui.Shortcut(0, ui.KeyEscape, a.editor.Cancel)
	})
}

func main() {
	a, err := newInkApp()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.SetName("Myinkgo")
	mygo.App.WhenReady(func() {
		a.window = mygo.NewWindow(mygo.WindowOptions{Title: "Myinkgo — editable ink", Width: 1280, Height: 800, BackgroundColor: "#f2f4f8", Content: ui.View(a.view)})
		a.window.OnClose(func(ev *mygo.CloseEvent) {
			a.editor.Cancel()
			if a.editor.Document().Dirty() {
				ev.PreventDefault()
				a.request(func() { a.window.Destroy() }, a.path.Peek())
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
