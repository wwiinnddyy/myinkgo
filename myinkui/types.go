// Package myinkui mounts editable myinkgo ink through MyGo's public UI API.
// All view and rendering operations run on the owning MyGo UI thread.
package myinkui

// RenderMode chooses separate wet/dry retained elements or one combined
// redraw surface. Combined mode intentionally redraws all visible dry-tile
// placements on each wet sample as a comparison with split-layer input work.
type RenderMode uint8

const (
	RenderWetDrySeparated RenderMode = iota
	RenderCombined
)

// Options controls arrival-time fallback, error reporting and cache targets.
// Clock returns monotonic milliseconds; one clock basis is fixed per gesture.
// Zero byte targets select 64 MiB dry and 16 MiB wet. Visible resources may
// exceed a target; Stats reports the overage instead of dropping visible ink.
type Options struct {
	Clock                        func() float64
	OnError                      func(error)
	DryCacheBytes, WetCacheBytes int64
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
	CombinedRedraws                                                              uint64
	DryBytes, WetBytes, DryOverage, WetOverage                                   int64
	DryTiles, WetTiles                                                           int
}
