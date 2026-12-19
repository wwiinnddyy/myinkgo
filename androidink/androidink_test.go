package androidink

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	ink "github.com/wwiinnddyy/myinkgo"
	"github.com/wwiinnddyy/myinkgo/myinkui"
)

func TestPluginManifestMatchesMyGoContract(t *testing.T) {
	data, err := os.ReadFile("mygo-plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Mobile struct {
			ID      string `json:"id"`
			Android struct {
				Sources      []string `json:"sources"`
				Class        string   `json:"class"`
				Dependencies []string `json:"dependencies"`
			} `json:"android"`
		} `json:"mobile"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`).MatchString(m.Mobile.ID) {
		t.Fatalf("invalid mobile.id %q", m.Mobile.ID)
	}
	if m.Mobile.Android.Class != "AndroidInkPlugin" || len(m.Mobile.Android.Sources) == 0 {
		t.Fatalf("incomplete android plugin manifest: %+v", m.Mobile.Android)
	}
	// All androidx.ink modules must share an identical version number.
	inkVer := ""
	for _, dep := range m.Mobile.Android.Dependencies {
		if strings.HasPrefix(dep, "androidx.ink:") {
			parts := strings.Split(dep, ":")
			if len(parts) != 3 {
				t.Fatalf("bad dependency %q", dep)
			}
			if inkVer == "" {
				inkVer = parts[2]
			} else if inkVer != parts[2] {
				t.Fatalf("mismatched androidx.ink version: %q vs %q", inkVer, parts[2])
			}
		}
	}
	if inkVer == "" {
		t.Fatal("missing androidx.ink dependencies")
	}
}

func TestHandleSamplesCommitsStrokeAndTelemetry(t *testing.T) {
	e, err := ink.NewEditor(ink.Snapshot{}, ink.EditorOptions{FingerDrawing: true})
	if err != nil {
		t.Fatal(err)
	}
	var gotSamples []myinkui.SampleInfo
	var gotErr error
	o := &Overlay{
		editor:   e,
		onError:  func(err error) { gotErr = err },
		onSample: func(s myinkui.SampleInfo) { gotSamples = append(gotSamples, s) },
	}
	o.handleSamples([]samplePayload{
		{Kind: "press", Device: "stylus", X: 10, Y: 20, Time: 100, Pressure: 0.4, PressureKnown: true, TiltX: 12, TiltY: -8},
		{Kind: "move", Device: "stylus", X: 40, Y: 24, Time: 108, Pressure: 0.6, PressureKnown: true, TiltX: 12, TiltY: -8},
		{Kind: "release", Device: "stylus", X: 80, Y: 30, Time: 116, Pressure: 0, PressureKnown: true, TiltX: 12, TiltY: -8},
	})
	if gotErr != nil {
		t.Fatalf("unexpected sample error: %v", gotErr)
	}
	if e.Document().Len() != 1 {
		t.Fatalf("expected 1 committed stroke, got %d", e.Document().Len())
	}
	if len(gotSamples) != 3 || !gotSamples[1].NativeClock || gotSamples[1].DeltaMS != 8 {
		t.Fatalf("unexpected telemetry samples: %+v", gotSamples)
	}
	st := e.Snapshot().StrokeAt(0)
	if st.PointAt(0).TiltX != 12 || st.PointAt(0).TiltY != -8 {
		t.Fatalf("tilt metadata lost: %+v", st.PointAt(0))
	}

	// Verify Cancel clears active gesture cleanly without committing.
	o.handleSamples([]samplePayload{
		{Kind: "press", Device: "finger", X: 5, Y: 5, Time: 200, ContactWidth: 10, ContactHeight: 10},
		{Kind: "cancel"},
	})
	if e.Active() || e.Document().Len() != 1 {
		t.Fatalf("cancel failed: active=%v len=%d", e.Active(), e.Document().Len())
	}
}
