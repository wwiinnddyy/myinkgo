package myinkgo

import "testing"

// BenchmarkModelUpdates measures steady-state streaming work, not an upstream
// renderer benchmark or hardware latency. Cancel reuses a warmed bounded buffer.
func BenchmarkModelUpdates(b *testing.B) {
	builder, err := NewStrokeBuilder(DefaultPen(), ModelOptions{})
	if err != nil {
		b.Fatal(err)
	}
	feed := func(i int) {
		s := Sample{Position: Vec{float64(i % 512), float64((i % 13) - 6)}, Time: float64(i) * 4, Pressure: .6, PressureKnown: true}
		if err := builder.Add(s); err != nil {
			b.Fatal(err)
		}
	}
	for i := 0; i < 512; i++ {
		feed(i)
	}
	builder.Cancel()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if i%512 == 0 {
			builder.Cancel()
		}
		feed(i)
		i++
	}
	b.ReportMetric(float64(builder.Stats().LastSteps), "last-steps")
}
