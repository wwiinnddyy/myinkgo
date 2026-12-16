package myinkui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	ink "github.com/wwiinnddyy/myinkgo"
)

// BenchmarkWetInput measures the public Tester input/frame path (CPU path-mask
// preparation included), not native GPU presentation or physical pen latency.
func BenchmarkWetInput(b *testing.B) {
	for _, count := range []int{0, 2048} {
		b.Run(fmt.Sprintf("dry-%d", count), func(b *testing.B) {
			strokes := make([]*ink.Stroke, 0, count)
			for i := 0; i < count; i++ {
				p := ink.Point{Sample: ink.Sample{Position: ink.Vec{X: 10000 + float64(i%64)*10, Y: 10000 + float64(i/64)*10}}, Radius: 2}
				s, err := ink.NewStroke(ink.StrokeID(i+1), ink.PaintGroupID(i+1), ink.DefaultPen(), []ink.Point{p}, nil)
				if err != nil {
					b.Fatal(err)
				}
				strokes = append(strokes, s)
			}
			snapshot, err := ink.NewSnapshot(strokes)
			if err != nil {
				b.Fatal(err)
			}
			e, err := ink.NewEditor(snapshot, ink.EditorOptions{})
			if err != nil {
				b.Fatal(err)
			}
			var stats Stats
			clock := 0.0
			tt := ui.NewTester(func() {
				CanvasWithOptions(e, Options{Stats: &stats, Clock: func() float64 { clock += 4; return clock }})
			}, 360, 200)
			b.Cleanup(tt.Close)
			tt.UsePointer(ui.PointerPen, .6)
			tt.PressButton(ui.Point{X: 30, Y: 80}, 0, 1)
			for i := 1; i <= 32; i++ {
				tt.MoveTo(ui.Point{X: 30 + float32(i), Y: 80})
			}
			points, dry := stats.WetInputPoints, stats.DryTileBuilds
			steps := 0
			b.ReportAllocs()
			for b.Loop() {
				if steps > 0 && steps%128 == 0 {
					tt.CancelPress()
					tt.PressButton(ui.Point{X: 62, Y: 80}, 0, 1)
				}
				steps++
				tt.MoveTo(ui.Point{X: 62 + float32(steps%128), Y: 80 + float32(steps%7)})
			}
			b.ReportMetric(float64(stats.WetInputPoints-points)/float64(steps), "wet-points/sample")
			b.ReportMetric(float64(stats.DryTileBuilds-dry), "dry-rebuilds")
		})
	}
}
