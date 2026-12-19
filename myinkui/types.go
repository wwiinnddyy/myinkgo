// Package myinkui mounts editable myinkgo ink through MyGo's public UI API.
// All view and rendering operations run on the owning MyGo UI thread.
package myinkui

import (
	ink "github.com/wwiinnddyy/myinkgo"
)

// WetOverlay lets an optional platform low-latency layer (such as Android's
// Jetpack Ink InProgressStrokesView in package androidink) render the active
// wet stroke directly above the dry tiles while delivering raw samples back
// to the Editor. When nil (default), myinkui paints wet ink on its MyGo layer.
type WetOverlay interface {
	// Mount creates the overlay element inside Canvas's root container.
	Mount(editor *ink.Editor, onError func(error), onSample func(SampleInfo))
	// SyncBrush updates the native wet layer when brush, tool, or zoom changes.
	SyncBrush(brush ink.Brush, tool ink.Tool, fingerDrawing bool, viewportScale float64)
	// Cancel discards any active native wet stroke.
	Cancel()
	// Dispose releases native overlay resources and event listeners.
	Dispose()
}

// RenderMode chooses between the default #3770 wet/dry separated tiled layers
// and pre-#3770 / comparison baselines. None of the baseline modes claim to be
// faster than RenderWetDrySeparated; they isolate layer separation and tiling
// for honest performance and visual comparisons.
type RenderMode uint8

const (
	RenderWetDrySeparated RenderMode = iota // #3770 after (default): split wet/dry layers + tiled ui.Canvases + sealed spans.
	RenderCombined                          // Comparison only: single draw layer with tiled ui.Canvases (no wet/dry layer split).
	RenderDirectUntiled                     // #3770 before (baseline): single draw layer, no wet/dry split, no tile caches.
	RenderDirectSeparated                   // Intermediate comparison: split wet/dry layers, no tile caches (direct vector draw).
)

// SampleInfo reports normalized pointer metadata delivered to the editor.
type SampleInfo struct {
	Input       ink.PointerInput
	NativeClock bool
	DeltaMS     float64
}

// Options controls arrival-time fallback, error reporting, cache targets,
// tiling geometry, and live telemetry. Clock returns monotonic milliseconds;
// one clock basis is fixed per gesture. Zero values select defaults.
// Visible resources may exceed a target; Stats reports the overage instead of
// dropping visible ink.
type Options struct {
	Clock                        func() float64
	OnError                      func(error)
	OnSample                     func(SampleInfo)
	DryCacheBytes, WetCacheBytes int64
	TileDIP                      float64 // Default 256 DIPs per tile interior (valid 32..2048).
	TileGutter                   int     // Default 2 raster pixels per side (valid 0..16).
	SpanSegments                 int     // Default 64 segments per wet/dry span (valid 8..256).
	MaxDensity                   float64 // Default 4x bucket cap (valid 1..8).
	TessellationTolerance        float64 // Default 0.2 raster pixels (valid 0.05..2).
	ScrollZoomSensitivity        float64 // Default 0.002 per wheel unit (valid 0.0005..0.01).
	ForceWetPolyline             bool    // When true, wet ink renders with constant-width StrokePolyline to avoid path masks.
	NaiveHighlighterOverlap      bool    // Comparison only: when true, translucent highlighters draw directly so overlaps darken.
	WetOverlay                   WetOverlay
	RenderMode                   RenderMode
	Stats                        *Stats
}

// Stats counts adapter work and estimated retained RGBA/dependency bytes.
// These are not total GPU driver allocations, frame timing or pen latency.
// A caller reads this value only on the owning UI thread.
type Stats struct {
	PointerSamples, RepaintRequests                                              uint64
	WetInputPoints, DryTileBuilds, WetTileBuilds, WetSpanBuilds, CanvasCreations uint64
	DryGeometryPoints                                                            uint64
	CombinedRedraws, DirectRedraws, DirectStrokesPainted                         uint64
	DryBytes, WetBytes, DryOverage, WetOverage                                   int64
	DryTiles, WetTiles                                                           int
}
