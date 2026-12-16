# Myinkgo

Original MIT-licensed editable ink for [MyGo](https://github.com/egoist/mygo).
The root Go package uses only the standard library; `myinkui` uses MyGo's public
UI and painter APIs. No native SDK, cgo, private scene API, or overlay window is
required.

## Packages

- `myinkgo`: immutable strokes, streaming smoothing/pressure, shared geometry, indexed documents, transactional erase/transforms, selection, history,
  viewport math, and a bounded deterministic binary codec.
- `myinkui`: one retained MyGo ink control with separate dry, wet, and selection
  painting elements by default. An optional combined draw layer makes work-count
  comparisons possible. All view operations stay on MyGo's UI thread.
- `examples/ink`: an editable native consumer with every tool and file storage.
- `examples/inklab`: a standalone TinadecUI-styled playground for brush/nib
  presets, fixed or speed-responsive erasers, smoothing, caches, and rendering.

The pinned MyGo revision requires Go 1.27.3. From this directory:

```sh
go run ./examples/ink
go run ./examples/inklab
go test . ./myinkui ./examples/ink ./examples/inklab
go vet . ./myinkui ./examples/ink ./examples/inklab
```

## Mount a control

```go
editor, err := myinkgo.NewEditor(myinkgo.Snapshot{}, myinkgo.EditorOptions{})
if err != nil {
    return err
}
// Inside a MyGo view:
myinkui.Canvas(editor)
```

`CanvasWithOptions` accepts an injected monotonic arrival clock, an error handler,
cache targets, optional work counters, and `RenderMode`. The default
`RenderWetDrySeparated` retains independent wet, dry, and selection layers.
`RenderCombined` paints wet and dry ink in one MyGo draw element; it remains the
same MyGo canvas/painter path, not the historical full-frame GPU presentation
path or an alternate renderer. Native sample timestamps are retained
when available; one clock basis is fixed for each gesture. Mouse pressure fallback
is not advertised as a pressure sensor. `Editor.Observe` provides cancellable
state/content updates for a toolbar; a mounted control unsubscribes on cleanup.

`Editor.ModelOptions` and `SetModelOptions` expose validated streaming-model tuning
for interactive playgrounds. Updates affect future strokes only: an active
builder retains its captured options, and existing content, selection, viewport,
and undo/redo history are not replaced. The editor derives `WorldUnitsPerDIP`
from the viewport when a gesture starts.

In both runnable examples, finger drawing is enabled initially so a touchscreen
drag writes ink. Select the pan tool (or disable the finger-drawing toggle) to
drag the canvas instead. The library's `EditorOptions` default remains
navigation-first for apps that do not opt into finger drawing.

## Ownership and coordinates

Mutable builders, documents, transactions, editors, and UI objects have one owner;
they are not implicitly goroutine-safe. `Stroke` and `Snapshot` are immutable.
`NewStroke` copies caller data once. `StrokeBuilder.Finish` transfers its owned
points without copying the prefix. Getters and value iterators do not expose
writable backing arrays.

World units are document DIPs at viewport scale 1. `float64` positions, radii, and
millisecond sample times are retained; only clipped tile-local drawing positions
become `float32`. DPI and viewport navigation never rewrite stored points.
`Editor.Pointer` accepts element-local positions and maps them once. A standalone
`StrokeBuilder` instead accepts already-world-space samples.

A `Sample` carries `PressureKnown`: pressure zero is a real input, not the missing
value. Tilt is in degrees from -90 to 90; twist is clockwise from 0 to below 360.
Stored points carry final radius. Editing and loading never rerun the pressure
model or taper new fragment endpoints.

## Tools and editing

`SetTool` selects pen, highlighter, whole/partial eraser, rectangle, lasso, or pan.
`SetBrush` captures future brush settings; changing settings does not reshape an
active stroke. Highlighter defaults to a constant-width round nib. Rectangle and
lasso select crossing visible ink, not just bounding boxes. Shift toggles selected
IDs. Selected ink supports move, uniform corner scaling, and rotation.

Erase and transform gestures preview through a sparse transaction view. Committed
snapshots, dirty state, external content observers, and history change only on
commit. Escape, capture/focus loss, tool changes, and disposal cancel the gesture.
Use editor commands while a control is mounted; do not interleave direct document
mutations with a gesture's before-image.

One completed gesture is one undo action. History retains immutable before/after
splices, not whole-document deep copies. Defaults: 100 actions and a 64 MiB target
for unique history-retained stroke storage, excluding live document storage.
The newest action remains undoable even above the target; `HistoryStats` reports
the overage. Undo/redo restores content-state identities, so undo back to a saved
state is clean. Selection and viewport changes do not dirty a document.

Partial erase creates independently editable fragments with new stroke IDs and
the original `PaintGroupID`. All fragments of one original stroke form one paint
coat. Their self-overlap stays single-opacity, including after a fragment moves;
separate original strokes still blend in document paint order.

## Modeling and rendering

`SmoothingOff` keeps valid input positions. The default natural mode uses an
original speed-adaptive exponential wobble filter and analytically integrated
critically damped spring. Defaults use input DIPs and milliseconds, not physical
centimeters. The streaming architecture is inspired by
[Google ink-stroke-modeler](https://github.com/google/ink-stroke-modeler), but this
implementation does not incorporate or claim numerical equivalence with its C++
code, Kalman prediction, or third-party tail reconstructors.

Updates emit at most 64 steps. A separate replaceable catch-up tail holds the last
real anchor fixed, with at most 24 steps. It is not future-position extrapolation,
document content, history, or serialized data. Finish uses the same operation and
includes the exact endpoint. There is no asynchronous post-commit beauty pass.

Wet and dry use the same authoritative variable-radius disc/capsule union.
Retained dry tiles are world-aligned 256-DIP regions; rasters use power-of-two
resolution buckets, at most 1024 interior pixels per side and a two-pixel gutter.
Only touched/visible ink needs rebuilding. Cached sealed wet spans isolate the
active stroke from unrelated dry content. A translucent stroke's geometry is
unioned before applying its opacity once.

`ui.Canvas.Draw` replaces its scene; it does not append. Pressure geometry still
uses MyGo path masks. Tile/span caches bound changing geometry and mask area;
they are not a new mask-free tapered-capsule GPU API. Defaults are 64 MiB dry and
16 MiB wet cache targets. Required visible resources can exceed a target, with
reported overage. Counters estimate retained RGBA/dependencies, not total driver
or atlas allocation. Under cache pressure long/dense visible strokes can require
replay. No sample or visible ink is dropped to meet a cache target.

Release finalizes the shared geometry, commits one edit, dirties affected dry
tiles, and clears wet state in the same handler. The next MyGo frame draws the
new dry ink before an empty wet layer: one scene, one ordinary opaque window,
no retirement timer, separate ink thread, second swapchain, or immediate-present
loop. Idle ink schedules no timer or frame loop.

## Persistence

```go
snapshot := editor.Snapshot()
err := myinkgo.Encode(writer, snapshot)
loaded, err := myinkgo.Decode(reader, myinkgo.DecodeOptions{})
if err == nil {
    err = editor.Load(loaded)
}
```

The original `MYINKGO` version-1 format preserves ordered IDs, paint groups,
brushes, and exact authoritative point attributes/radii; raw provenance is opt-in.
It does not store viewport, selection, history, prediction, cached geometry, or
renderer objects. The layout is documented in `codec.go`. It is not compatible
with reference projects' file formats.

Defaults limit input to 64 MiB, 100,000 strokes, 1,000,000 combined modeled/raw
points, and 100,000 combined points per stroke. `DecodeOptions` can set independent
budgets. Invalid, unsupported mandatory, truncated, or trailing data returns no
partial snapshot. Failed decode leaves the editor unchanged. Successful load
starts clean with empty history/selection and a default viewport.

`Encode` validates the entire snapshot against default read budgets before writing.
Writer errors can still leave partial output; callers own storage transactions.
The native example syncs/closes a same-directory temporary file and replaces the
destination without pre-deleting it. Savepoint advancement happens only after a
successful replacement. Reader/writer core APIs also support browser-provided
storage without filesystem dependencies in the codec.

## Pinned MyGo input boundaries

The pinned framework's `ui.pointerOf` substitutes pressure 0.5 for an in-contact
zero-pressure platform sample. Core `Sample`, `StrokeBuilder`, and adapter
normalization preserve real zero, but they cannot reconstruct a zero already
changed by MyGo. This requires an upstream input correction, not a fabricated
pressure sensor or a private API in this library.

MyGo also synthesizes a final pointer move before a release at a new position.
The control observes the public input capture phase to exclude release-state
pressure from that synthetic move when the release is over the control. Captured
releases outside the control still finish and retain the final position, but the
public API cannot distinguish an outside release-generated zero-pressure move
from a real in-contact zero-pressure move. That edge can affect terminal width.
The library deliberately does not discard all zero-pressure moves or install a
non-composable window-root observer. No MyGo core modification is included.

`ui.Tester.FingerDown/FingerMove/FingerUp` in this revision omit the pointer-device
field. Adapter touch tests use public `UsePointer(PointerTouch, ...)` plus pointer
press/move/release and `Pinch`, rather than pretend the incomplete helpers report
a typed finger. Native touch/pen hardware remains separate validation.

## Scope and evidence

Tests use original deterministic fixtures and public `ui.Tester`/`apptest` APIs.
Tester screenshots prove CPU rendering only. Native automation sends mouse input;
it does not validate hardware pressure/tilt or pen-to-photon latency. Cross-builds
are not proof of native mobile execution or renderer timing.

Reference projects informed contracts/failure cases, not reused implementations:
Dusk and Inkeys are GPL-3.0; Maxhub's supplied decompiled source has no established
reusable-code license; DotNetCampus has MIT/WPF notices; Google's modeler is
Apache-2.0. No reference code, assets, SDK binaries, or file compatibility ships
here. This independent library does not replace the separate upstream ink
benchmark or justify unmeasured renderer changes.
