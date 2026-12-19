// Command renderbench runs a reproducible, headless comparison of myinkui's
// #3770 rendering modes and key toggles across varying dry-stroke counts.
//
// It reports:
//   - Scene/frame CPU time for initial build, wet pointer moves (p50/p95/max),
//     and pen-up commit (via ui.Tester, which runs layout + myinkui + scene +
//     mask preparation on the CPU without native GPU presentation).
//   - Optional CPU software rasterization time via Tester.Image() (not a proxy
//     for D3D11/Metal GPU frame time, reported separately for completeness).
//   - Exact myinkui.Stats work counters and retained byte estimates.
//   - Highlighter self-overlap pixel correctness across overlap modes.
//
// Usage:
//
//	go run ./cmd/renderbench [-strokes 500,1500,3000] [-samples 60] [-runs 3] [-raster] [-out report.md]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

type scenario struct {
	name      string
	label     string
	mode      myinkui.RenderMode
	tileDIP   float64
	spanSegs  int
	wetPoly   bool
	naiveHL   bool
	tool      ink.Tool
	penPreset string
}

type result struct {
	Scenario    string  `json:"scenario"`
	Label       string  `json:"label"`
	DryStrokes  int     `json:"dry_strokes"`
	Tool        string  `json:"tool"`
	TileDIP     float64 `json:"tile_dip"`
	SpanSegs    int     `json:"span_segs"`
	WetPoly     bool    `json:"force_wet_polyline"`
	NaiveHL     bool    `json:"naive_highlighter_overlap"`
	InitUS      int64   `json:"init_us"`
	WetMoveP50  int64   `json:"wet_move_p50_us"`
	WetMoveP95  int64   `json:"wet_move_p95_us"`
	WetMoveMax  int64   `json:"wet_move_max_us"`
	PenUpUS     int64   `json:"pen_up_us"`
	RasterWetUS int64   `json:"raster_wet_us,omitempty"`
	RasterUpUS  int64   `json:"raster_up_us,omitempty"`
	AllocKiB    float64 `json:"alloc_kib_per_stroke"`
	NodesMade   uint64  `json:"nodes_made_on_wet"`
	Repaints    uint64  `json:"repaints_per_stroke"`
	WetPoints   uint64  `json:"wet_points_per_stroke"`
	WetSpans    uint64  `json:"wet_spans_per_stroke"`
	WetTiles    uint64  `json:"wet_tile_builds_per_stroke"`
	DryTiles    uint64  `json:"dry_tile_builds_per_stroke"`
	Canvases    uint64  `json:"canvas_creations_total"`
	Combined    uint64  `json:"combined_redraws_per_stroke"`
	Direct      uint64  `json:"direct_redraws_per_stroke"`
	DirectInk   uint64  `json:"direct_strokes_painted_per_stroke"`
	DryBytesMiB float64 `json:"dry_bytes_mib"`
	WetBytesMiB float64 `json:"wet_bytes_mib"`
}

type overlapCheck struct {
	Name      string `json:"name"`
	SingleRGB [3]int `json:"single_rgb"`
	CrossRGB  [3]int `json:"cross_rgb"`
	Darkened  bool   `json:"darkened"`
	WetSpans  uint64 `json:"wet_spans"`
	WetTiles  uint64 `json:"wet_tile_builds"`
	WetMoveUS int64  `json:"wet_move_us"`
}

type report struct {
	GeneratedAt string         `json:"generated_at"`
	GoVersion   string         `json:"go_version"`
	GOOS        string         `json:"goos"`
	GOARCH      string         `json:"goarch"`
	NumCPU      int            `json:"num_cpu"`
	Viewport    string         `json:"viewport"`
	Samples     int            `json:"samples_per_stroke"`
	Runs        int            `json:"runs_per_scenario"`
	Raster      bool           `json:"raster_included"`
	Results     []result       `json:"results"`
	Overlap     []overlapCheck `json:"overlap_checks"`
}

const (
	viewW = 800
	viewH = 600
)

func main() {
	strokesFlag := flag.String("strokes", "500,1500,3000", "comma-separated dry stroke counts")
	samples := flag.Int("samples", 60, "wet move samples per stroke")
	runs := flag.Int("runs", 3, "measured strokes per scenario (after 1 warmup stroke)")
	spanSegs := flag.Int("span", 64, "SpanSegments for tiled modes")
	withRaster := flag.Bool("raster", false, "also time Tester.Image() CPU software rasterization")
	format := flag.String("format", "markdown", "output format: markdown, json")
	outPath := flag.String("out", "", "optional output file path (default stdout)")
	flag.Parse()

	counts, err := parseCounts(*strokesFlag)
	if err != nil {
		fatalf("invalid -strokes: %v", err)
	}
	if *samples < 4 || *runs < 1 {
		fatalf("-samples must be >= 4 and -runs >= 1")
	}

	scenarios := []scenario{
		{name: "wet_dry_sep_t256", label: "Wet/Dry Separated (tile 256, default)", mode: myinkui.RenderWetDrySeparated, tileDIP: 256, spanSegs: *spanSegs, tool: ink.PenTool},
		{name: "wet_dry_sep_t512", label: "Wet/Dry Separated (tile 512, #3770)", mode: myinkui.RenderWetDrySeparated, tileDIP: 512, spanSegs: *spanSegs, tool: ink.PenTool},
		{name: "wet_dry_sep_poly", label: "Wet/Dry Separated (tile 512 + ForceWetPolyline)", mode: myinkui.RenderWetDrySeparated, tileDIP: 512, spanSegs: *spanSegs, wetPoly: true, tool: ink.PenTool},
		{name: "combined_t512", label: "Combined (single layer + tile 512)", mode: myinkui.RenderCombined, tileDIP: 512, spanSegs: *spanSegs, tool: ink.PenTool},
		{name: "direct_sep", label: "Direct Separated (split, no tiles)", mode: myinkui.RenderDirectSeparated, tileDIP: 512, spanSegs: *spanSegs, tool: ink.PenTool},
		{name: "direct_untiled", label: "Direct Untiled (#3770 before baseline)", mode: myinkui.RenderDirectUntiled, tileDIP: 512, spanSegs: *spanSegs, tool: ink.PenTool},
		{name: "hl_wet_dry_sep", label: "Highlighter · Wet/Dry Separated (tile 512)", mode: myinkui.RenderWetDrySeparated, tileDIP: 512, spanSegs: *spanSegs, tool: ink.HighlighterTool},
		{name: "hl_naive_overlap", label: "Highlighter · Naive Overlap (tile 512)", mode: myinkui.RenderWetDrySeparated, tileDIP: 512, spanSegs: *spanSegs, naiveHL: true, tool: ink.HighlighterTool},
		{name: "hl_direct_untiled", label: "Highlighter · Direct Untiled (#3770 before)", mode: myinkui.RenderDirectUntiled, tileDIP: 512, spanSegs: *spanSegs, tool: ink.HighlighterTool},
	}

	rep := report{
		GeneratedAt: time.Now().Format(time.RFC3339),
		GoVersion:   runtime.Version(),
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		NumCPU:      runtime.NumCPU(),
		Viewport:    fmt.Sprintf("%dx%d", viewW, viewH),
		Samples:     *samples,
		Runs:        *runs,
		Raster:      *withRaster,
	}

	for _, count := range counts {
		fmt.Fprintf(os.Stderr, "[renderbench] seeding %d dry strokes...\n", count)
		base := seedSnapshot(count, viewW, viewH)
		for _, sc := range scenarios {
			// Skip extra highlighter dry-count rows on intermediate count to keep runtime crisp?
			// Run all rows for full reproducibility.
			fmt.Fprintf(os.Stderr, "  running %s @ %d strokes...\n", sc.name, count)
			res := runScenario(base, count, sc, *samples, *runs, *withRaster)
			rep.Results = append(rep.Results, res)
		}
	}

	fmt.Fprintf(os.Stderr, "[renderbench] running highlighter self-overlap check...\n")
	rep.Overlap = runOverlapChecks(*spanSegs)

	var out string
	switch *format {
	case "json":
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fatalf("marshal json: %v", err)
		}
		out = string(b) + "\n"
	case "markdown":
		out = formatMarkdown(rep)
	default:
		fatalf("unknown -format %q (want markdown or json)", *format)
	}

	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(out), 0o644); err != nil {
			fatalf("write %s: %v", *outPath, err)
		}
		fmt.Fprintf(os.Stderr, "[renderbench] wrote %s\n", *outPath)
	} else {
		fmt.Print(out)
	}
}

func parseCounts(s string) ([]int, error) {
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%q", p)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty")
	}
	return out, nil
}

func seedSnapshot(count int, w, h float64) ink.Snapshot {
	if count == 0 {
		return ink.Snapshot{}
	}
	palette := []ink.Color{
		{R: 24, G: 34, B: 52, A: 255},
		{R: 37, G: 99, B: 235, A: 255},
		{R: 220, G: 45, B: 65, A: 255},
		{R: 22, G: 101, B: 52, A: 255},
	}
	var seed uint64 = 0x5eed1234
	next := func() float64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return float64(seed%10000) / 10000.0
	}
	strokes := make([]*ink.Stroke, 0, count)
	model := ink.ModelOptions{}
	for i := range count {
		brush := ink.DefaultPen()
		brush.Color = palette[i%len(palette)]
		brush.Width = 2.0 + next()*4.0
		if i%12 == 0 {
			brush = ink.DefaultHighlighter()
			brush.Color = ink.Color{R: 255, G: 205, B: 40, A: 90}
			brush.Width = 16
		}
		b, err := ink.NewStrokeBuilder(brush, model)
		if err != nil {
			fatalf("NewStrokeBuilder: %v", err)
		}
		x0 := 16 + next()*(w-112)
		y0 := 16 + next()*(h-88)
		dx := 24 + next()*72
		dy := (next() - 0.5) * 48
		amp := 4 + next()*18
		const segs = 10
		for j := range segs {
			u := float64(j) / float64(segs-1)
			err = b.Add(ink.Sample{
				Position:      ink.Vec{X: x0 + dx*u, Y: y0 + dy*u + math.Sin(u*math.Pi*2)*amp},
				Time:          float64(j) * 4,
				Pressure:      0.3 + 0.6*(0.5+0.5*math.Sin(u*math.Pi)),
				PressureKnown: true,
			})
			if err != nil {
				fatalf("Add sample: %v", err)
			}
		}
		st, err := b.Finish(ink.StrokeID(i + 1))
		if err != nil {
			fatalf("Finish: %v", err)
		}
		strokes = append(strokes, st)
	}
	snap, err := ink.NewSnapshot(strokes)
	if err != nil {
		fatalf("NewSnapshot: %v", err)
	}
	return snap
}

func runScenario(base ink.Snapshot, count int, sc scenario, samples, runs int, withRaster bool) result {
	runtime.GC()
	e, err := ink.NewEditor(base, ink.EditorOptions{})
	if err != nil {
		fatalf("NewEditor: %v", err)
	}
	if err := e.SetTool(sc.tool); err != nil {
		fatalf("SetTool: %v", err)
	}
	if sc.tool == ink.HighlighterTool {
		hl := ink.DefaultHighlighter()
		hl.Color = ink.Color{R: 255, G: 205, B: 40, A: 110}
		hl.Width = 18
		if err := e.SetBrush(hl); err != nil {
			fatalf("SetBrush: %v", err)
		}
	} else {
		pen := ink.DefaultPen()
		pen.Color = ink.Color{R: 24, G: 34, B: 52, A: 255}
		pen.Width = 4
		if err := e.SetBrush(pen); err != nil {
			fatalf("SetBrush: %v", err)
		}
	}

	var stats myinkui.Stats
	clock := 0.0
	opts := myinkui.Options{
		RenderMode:              sc.mode,
		TileDIP:                 sc.tileDIP,
		SpanSegments:            sc.spanSegs,
		ForceWetPolyline:        sc.wetPoly,
		NaiveHighlighterOverlap: sc.naiveHL,
		Stats:                   &stats,
		Clock: func() float64 {
			clock += 4
			return clock
		},
	}

	initStart := time.Now()
	tt := ui.NewTester(func() {
		myinkui.CanvasWithOptions(e, opts, style.Background(style.RGB(255, 255, 255)))
	}, viewW, viewH)
	defer tt.Close()
	tt.Frame()
	if withRaster {
		_ = tt.Image()
	}
	initDur := time.Since(initStart)

	drawOne := func(strokeIdx int) ([]time.Duration, time.Duration, time.Duration, time.Duration) {
		y0 := float32(80 + (strokeIdx*67)%420)
		tt.UsePointer(ui.PointerPen, 0.7)
		tt.PressButton(ui.Point{X: 60, Y: y0}, 0, 1)
		moves := make([]time.Duration, 0, samples-2)
		var rasterWet time.Duration
		for i := 1; i < samples-1; i++ {
			u := float64(i) / float64(samples-1)
			x := float32(60 + u*680)
			y := y0 + float32(math.Sin(u*math.Pi*4)*38)
			tt.UsePointer(ui.PointerPen, float32(0.25+0.65*math.Sin(u*math.Pi)))
			t0 := time.Now()
			tt.MoveTo(ui.Point{X: x, Y: y})
			moves = append(moves, time.Since(t0))
			if withRaster && i == samples/2 {
				r0 := time.Now()
				_ = tt.Image()
				rasterWet = time.Since(r0)
			}
		}
		tUp := time.Now()
		tt.ReleaseButton(ui.Point{X: 740, Y: y0}, 0)
		upDur := time.Since(tUp)
		var rasterUp time.Duration
		if withRaster {
			r0 := time.Now()
			_ = tt.Image()
			rasterUp = time.Since(r0)
		}
		return moves, upDur, rasterWet, rasterUp
	}

	// Warmup stroke so lazy caches/buffers are populated before measurement.
	drawOne(0)

	beforeStats := stats
	beforeUI := tt.Stats()
	var msBefore, msAfter runtime.MemStats
	runtime.ReadMemStats(&msBefore)

	var allMoves []time.Duration
	var sumUp, sumRWet, sumRUp time.Duration
	for r := 1; r <= runs; r++ {
		moves, up, rWet, rUp := drawOne(r)
		allMoves = append(allMoves, moves...)
		sumUp += up
		sumRWet += rWet
		sumRUp += rUp
	}
	runtime.ReadMemStats(&msAfter)
	afterUI := tt.Stats()

	slices.Sort(allMoves)
	p := func(pct float64) int64 {
		if len(allMoves) == 0 {
			return 0
		}
		idx := int(math.Ceil(pct*float64(len(allMoves)))) - 1
		idx = max(0, min(idx, len(allMoves)-1))
		return allMoves[idx].Microseconds()
	}

	ru := uint64(runs)
	return result{
		Scenario:    sc.name,
		Label:       sc.label,
		DryStrokes:  count,
		Tool:        toolName(sc.tool),
		TileDIP:     sc.tileDIP,
		SpanSegs:    sc.spanSegs,
		WetPoly:     sc.wetPoly,
		NaiveHL:     sc.naiveHL,
		InitUS:      initDur.Microseconds(),
		WetMoveP50:  p(0.50),
		WetMoveP95:  p(0.95),
		WetMoveMax:  p(1.00),
		PenUpUS:     (sumUp / time.Duration(runs)).Microseconds(),
		RasterWetUS: (sumRWet / time.Duration(runs)).Microseconds(),
		RasterUpUS:  (sumRUp / time.Duration(runs)).Microseconds(),
		AllocKiB:    float64(msAfter.TotalAlloc-msBefore.TotalAlloc) / float64(runs) / 1024.0,
		NodesMade:   uint64(afterUI.Made-beforeUI.Made) / ru,
		Repaints:    (stats.RepaintRequests - beforeStats.RepaintRequests) / ru,
		WetPoints:   (stats.WetInputPoints - beforeStats.WetInputPoints) / ru,
		WetSpans:    (stats.WetSpanBuilds - beforeStats.WetSpanBuilds) / ru,
		WetTiles:    (stats.WetTileBuilds - beforeStats.WetTileBuilds) / ru,
		DryTiles:    (stats.DryTileBuilds - beforeStats.DryTileBuilds) / ru,
		Canvases:    stats.CanvasCreations,
		Combined:    (stats.CombinedRedraws - beforeStats.CombinedRedraws) / ru,
		Direct:      (stats.DirectRedraws - beforeStats.DirectRedraws) / ru,
		DirectInk:   (stats.DirectStrokesPainted - beforeStats.DirectStrokesPainted) / ru,
		DryBytesMiB: float64(stats.DryBytes) / (1 << 20),
		WetBytesMiB: float64(stats.WetBytes) / (1 << 20),
	}
}

func runOverlapChecks(spanSegs int) []overlapCheck {
	cases := []struct {
		name     string
		mode     myinkui.RenderMode
		wetPoly  bool
		naiveHL  bool
		variable bool
	}{
		{name: "const · default (Wet/Dry Separated)", mode: myinkui.RenderWetDrySeparated},
		{name: "const · NaiveHighlighterOverlap=true", mode: myinkui.RenderWetDrySeparated, naiveHL: true},
		{name: "const · ForceWetPolyline=true", mode: myinkui.RenderWetDrySeparated, wetPoly: true},
		{name: "const · Direct Untiled (#3770 before)", mode: myinkui.RenderDirectUntiled},
		{name: "var-width · default (Wet/Dry Separated)", mode: myinkui.RenderWetDrySeparated, variable: true},
		{name: "var-width · NaiveHighlighterOverlap=true", mode: myinkui.RenderWetDrySeparated, naiveHL: true, variable: true},
		{name: "var-width · Direct Untiled (#3770 before)", mode: myinkui.RenderDirectUntiled, variable: true},
	}
	out := make([]overlapCheck, 0, len(cases))
	for _, c := range cases {
		e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{})
		if err != nil {
			fatalf("NewEditor: %v", err)
		}
		if err := e.SetTool(ink.HighlighterTool); err != nil {
			fatalf("SetTool: %v", err)
		}
		hl := ink.DefaultHighlighter()
		hl.Smoothing = ink.SmoothingOff
		hl.Color = ink.Color{R: 200, G: 80, B: 20, A: 128}
		hl.Width = 22
		if c.variable {
			hl.MinFraction = 0.5
		}
		if err := e.SetBrush(hl); err != nil {
			fatalf("SetBrush: %v", err)
		}
		var stats myinkui.Stats
		clock := 0.0
		segLimit := spanSegs
		if c.variable {
			segLimit = 8
		}
		tt := ui.NewTester(func() {
			myinkui.CanvasWithOptions(e, myinkui.Options{
				RenderMode:              c.mode,
				SpanSegments:            segLimit,
				ForceWetPolyline:        c.wetPoly,
				NaiveHighlighterOverlap: c.naiveHL,
				Stats:                   &stats,
				Clock:                   func() float64 { clock += 4; return clock },
			}, style.Background(style.RGB(255, 255, 255)))
		}, 240, 240)
		if c.variable {
			tt.UsePointer(ui.PointerPen, 0.35)
			tt.PressButton(ui.Point{X: 40, Y: 40}, 0, 1)
			for i := 1; i <= 6; i++ {
				f := float32(i) / 6
				tt.UsePointer(ui.PointerPen, 0.35+0.55*f)
				tt.MoveTo(ui.Point{X: 40 + 160*f, Y: 40 + 160*f})
			}
			for i := 1; i <= 4; i++ {
				f := float32(i) / 4
				tt.UsePointer(ui.PointerPen, 0.9-0.5*f)
				tt.MoveTo(ui.Point{X: 200 - 160*f, Y: 200})
			}
			for i := 1; i <= 5; i++ {
				f := float32(i) / 5
				tt.UsePointer(ui.PointerPen, 0.4+0.5*f)
				tt.MoveTo(ui.Point{X: 40 + 160*f, Y: 200 - 160*f})
			}
			tt.UsePointer(ui.PointerPen, 0.9)
		} else {
			tt.UsePointer(ui.PointerPen, 0.8)
			tt.PressButton(ui.Point{X: 40, Y: 40}, 0, 1)
			tt.MoveTo(ui.Point{X: 200, Y: 200})
			tt.MoveTo(ui.Point{X: 40, Y: 200})
		}
		t0 := time.Now()
		tt.MoveTo(ui.Point{X: 200, Y: 40})
		moveUS := time.Since(t0).Microseconds()
		img := tt.Image()
		// Single-pass point on the first diagonal vs intersection at center (120,120).
		s := img.RGBAAt(72, 72)
		x := img.RGBAAt(120, 120)
		single := [3]int{int(s.R), int(s.G), int(s.B)}
		cross := [3]int{int(x.R), int(x.G), int(x.B)}
		darkened := absInt(cross[0]-single[0]) > 4 || absInt(cross[1]-single[1]) > 4 || absInt(cross[2]-single[2]) > 4
		out = append(out, overlapCheck{
			Name:      c.name,
			SingleRGB: single,
			CrossRGB:  cross,
			Darkened:  darkened,
			WetSpans:  stats.WetSpanBuilds,
			WetTiles:  stats.WetTileBuilds,
			WetMoveUS: moveUS,
		})
		tt.Close()
	}
	return out
}

func formatMarkdown(rep report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# myinkgo `#3770` Rendering Mode Comparison Report\n\n")
	fmt.Fprintf(&b, "- **Generated:** `%s`\n", rep.GeneratedAt)
	fmt.Fprintf(&b, "- **Host:** `%s/%s`, `%d` CPUs, `%s`\n", rep.GOOS, rep.GOARCH, rep.NumCPU, rep.GoVersion)
	fmt.Fprintf(&b, "- **Viewport:** `%s` · **Wet samples/stroke:** `%d` · **Measured runs/scenario:** `%d` (+1 warmup)\n", rep.Viewport, rep.Samples, rep.Runs)
	fmt.Fprintf(&b, "- **Scope caveat:** Measured headlessly via `ui.Tester` (CPU layout + `myinkui` + scene + mask preparation). These numbers **do not** measure D3D11/Metal GPU rasterization, swap-chain present latency, or physical pen-to-photon latency.\n\n")

	// Group by dry stroke count
	seen := map[int]bool{}
	var counts []int
	for _, r := range rep.Results {
		if !seen[r.DryStrokes] {
			seen[r.DryStrokes] = true
			counts = append(counts, r.DryStrokes)
		}
	}
	for _, c := range counts {
		fmt.Fprintf(&b, "## Dry strokes: %d\n\n", c)
		if rep.Raster {
			fmt.Fprintf(&b, "| Mode | Init (ms) | Wet p50 (µs) | Wet p95 (µs) | Wet max (µs) | Pen-Up (ms) | Raster Wet (ms) | Raster Up (ms) | Dry Tiles | Wet Tiles | Wet Spans | Combined | Direct | Direct Ink | Dry MiB | Wet MiB | Alloc/stroke (KiB) | Nodes |\n")
			fmt.Fprintf(&b, "| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
		} else {
			fmt.Fprintf(&b, "| Mode | Init (ms) | Wet p50 (µs) | Wet p95 (µs) | Wet max (µs) | Pen-Up (ms) | Dry Tiles | Wet Tiles | Wet Spans | Combined | Direct | Direct Ink | Dry MiB | Wet MiB | Alloc/stroke (KiB) | Nodes |\n")
			fmt.Fprintf(&b, "| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
		}
		for _, r := range rep.Results {
			if r.DryStrokes != c {
				continue
			}
			if rep.Raster {
				fmt.Fprintf(&b, "| %s | %.2f | %d | %d | %d | %.2f | %.2f | %.2f | %d | %d | %d | %d | %d | %d | %.2f | %.2f | %.0f | %d |\n",
					r.Label, float64(r.InitUS)/1000, r.WetMoveP50, r.WetMoveP95, r.WetMoveMax, float64(r.PenUpUS)/1000,
					float64(r.RasterWetUS)/1000, float64(r.RasterUpUS)/1000,
					r.DryTiles, r.WetTiles, r.WetSpans, r.Combined, r.Direct, r.DirectInk, r.DryBytesMiB, r.WetBytesMiB, r.AllocKiB, r.NodesMade)
			} else {
				fmt.Fprintf(&b, "| %s | %.2f | %d | %d | %d | %.2f | %d | %d | %d | %d | %d | %d | %.2f | %.2f | %.0f | %d |\n",
					r.Label, float64(r.InitUS)/1000, r.WetMoveP50, r.WetMoveP95, r.WetMoveMax, float64(r.PenUpUS)/1000,
					r.DryTiles, r.WetTiles, r.WetSpans, r.Combined, r.Direct, r.DirectInk, r.DryBytesMiB, r.WetBytesMiB, r.AllocKiB, r.NodesMade)
			}
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "## Highlighter Self-Overlap Correctness (Wet Crossing Stroke)\n\n")
	fmt.Fprintf(&b, "| Configuration | Single-pass RGB | Crossing RGB | Double-darkened? | Wet Spans | Wet Tiles | Wet Move (µs) |\n")
	fmt.Fprintf(&b, "| :--- | :--- | :--- | :---: | ---: | ---: | ---: |\n")
	for _, o := range rep.Overlap {
		d := "No"
		if o.Darkened {
			d = "**Yes**"
		}
		fmt.Fprintf(&b, "| %s | `%v` | `%v` | %s | %d | %d | %d |\n",
			o.Name, o.SingleRGB, o.CrossRGB, d, o.WetSpans, o.WetTiles, o.WetMoveUS)
	}
	b.WriteString("\n")
	return b.String()
}

func toolName(t ink.Tool) string {
	if t == ink.HighlighterTool {
		return "highlighter"
	}
	return "pen"
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "renderbench: "+format+"\n", args...)
	os.Exit(1)
}
