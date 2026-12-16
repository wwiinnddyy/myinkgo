package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	ink "github.com/wwiinnddyy/myinkgo"
)

func fileTestSnapshot(t *testing.T) ink.Snapshot {
	t.Helper()
	pen := ink.DefaultPen()
	pen.Width = 6.5
	points := []ink.Point{
		{Sample: ink.Sample{Position: ink.Vec{X: -3.5, Y: 8}, Time: 0, Pressure: 0, PressureKnown: true, TiltX: -15, TiltY: 20, Twist: 359}, Radius: .39},
		{Sample: ink.Sample{Position: ink.Vec{X: 11, Y: 9.5}, Time: 8.25, Pressure: .8, PressureKnown: true, TiltX: 12, TiltY: -4, Twist: 1}, Radius: 2.7},
	}
	raw := []ink.Sample{points[0].Sample, points[1].Sample}
	raw[0].Time, raw[1].Time = 100, 108.25
	stroke, err := ink.NewStroke(3, 3, pen, points, raw)
	if err != nil {
		t.Fatal(err)
	}
	marker := ink.DefaultHighlighter()
	// These fragments retain the paint group of erased original stroke 7.
	// Their radii and elapsed times are stored data, not simulated again.
	left, err := ink.NewStroke(9, 7, marker, []ink.Point{
		{Sample: ink.Sample{Position: ink.Vec{X: 2, Y: 30}, Time: 2, Pressure: .5}, Radius: 10},
		{Sample: ink.Sample{Position: ink.Vec{X: 12, Y: 30}, Time: 6, Pressure: .5}, Radius: 10},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	marker.Width *= 1.5
	right, err := ink.NewStroke(10, 7, marker, []ink.Point{
		{Sample: ink.Sample{Position: ink.Vec{X: 25, Y: -10}, Time: 9, Pressure: .25}, Radius: 15},
		{Sample: ink.Sample{Position: ink.Vec{X: 25, Y: -1}, Time: 12, Pressure: 1}, Radius: 15},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ink.NewSnapshot([]*ink.Stroke{stroke, left, right})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func fileTestEncode(t *testing.T, snapshot ink.Snapshot) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := ink.Encode(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func fileTestRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fileTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func fileTestNoTemps(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".myinkgo-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary ink files remain: %v", matches)
	}
}

func TestInkFilesCanonicalRoundTripAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "drawing.ink")
	snapshot := fileTestSnapshot(t)
	canonical := fileTestEncode(t, snapshot)
	if err := saveInk(path, snapshot); err != nil {
		t.Fatal(err)
	}
	if got := fileTestRead(t, path); !bytes.Equal(got, canonical) {
		t.Fatal("saved file differs from canonical ink encoding")
	}
	fileTestNoTemps(t, dir)
	loaded, err := loadInk(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileTestEncode(t, loaded); !bytes.Equal(got, canonical) {
		t.Fatal("loading changed raw samples, fragment groups, order or authoritative points")
	}
	if loaded.Len() != 3 || loaded.StrokeAt(0).RawCount() != 2 || loaded.StrokeAt(1).PaintGroup() != 7 || loaded.StrokeAt(2).PaintGroup() != 7 {
		t.Fatal("loaded document lost raw provenance or fragment identity")
	}
	// Exercise replacement of an existing document, including an empty save.
	if err := saveInk(path, ink.Snapshot{}); err != nil {
		t.Fatal(err)
	}
	if got := fileTestRead(t, path); !bytes.Equal(got, fileTestEncode(t, ink.Snapshot{})) {
		t.Fatal("overwrite did not replace the complete previous document")
	}
	if err := saveInk(path, loaded); err != nil {
		t.Fatal(err)
	}
	if got := fileTestRead(t, path); !bytes.Equal(got, canonical) {
		t.Fatal("repeated overwrite changed canonical content")
	}
	fileTestNoTemps(t, dir)
}

func TestInkSaveEncodingFailurePreservesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.ink")
	original := fileTestEncode(t, fileTestSnapshot(t))
	fileTestWrite(t, path, original)
	// A publicly valid stroke may exceed the encoder's file budget. This
	// exercises a real Encode error without corrupting private model storage.
	points := make([]ink.Point, 100_001)
	for i := range points {
		points[i] = ink.Point{Sample: ink.Sample{Position: ink.Vec{X: float64(i), Y: 1}, Pressure: .5}, Radius: 1}
	}
	stroke, err := ink.NewStroke(1, 1, ink.DefaultPen(), points, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ink.NewSnapshot([]*ink.Stroke{stroke})
	if err != nil {
		t.Fatal(err)
	}
	if err := saveInk(path, snapshot); !errors.Is(err, ink.ErrInvalid) {
		t.Fatalf("save error = %v, want encoder rejection", err)
	}
	if got := fileTestRead(t, path); !bytes.Equal(got, original) {
		t.Fatal("failed encoding damaged the existing file")
	}
	newPath := filepath.Join(dir, "new.ink")
	if err := saveInk(newPath, snapshot); !errors.Is(err, ink.ErrInvalid) {
		t.Fatalf("new save error = %v, want encoder rejection", err)
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("failed encoding published a new file: %v", err)
	}
	fileTestNoTemps(t, dir)
}

func TestInkSaveReplacementFailureCleansTemp(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "existing-directory")
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(destination, "keep")
	fileTestWrite(t, sentinel, []byte("original directory contents"))
	if err := saveInk(destination, fileTestSnapshot(t)); err == nil {
		t.Fatal("saving over a directory succeeded")
	}
	if got := fileTestRead(t, sentinel); string(got) != "original directory contents" {
		t.Fatal("failed replacement changed destination contents")
	}
	fileTestNoTemps(t, dir)
}

func TestInkReplaceFailurePreservesSourceAndDestination(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.ink")
	fileTestWrite(t, old, []byte("old document"))
	if err := replaceInkFile(filepath.Join(dir, "missing-source"), old); err == nil {
		t.Fatal("replacing from a missing source succeeded")
	}
	if got := fileTestRead(t, old); string(got) != "old document" {
		t.Fatal("missing source damaged the old destination")
	}
	newPath := filepath.Join(dir, "new.ink")
	if err := replaceInkFile(filepath.Join(dir, "missing-source"), newPath); err == nil {
		t.Fatal("moving a missing source succeeded")
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("failed move created a destination: %v", err)
	}
	source := filepath.Join(dir, "source.ink")
	fileTestWrite(t, source, []byte("replacement document"))
	if err := replaceInkFile(source, dir); err == nil {
		t.Fatal("replacing a directory with a file succeeded")
	}
	if got := fileTestRead(t, source); string(got) != "replacement document" {
		t.Fatal("failed replacement consumed or modified the source")
	}
	if got := fileTestRead(t, old); string(got) != "old document" {
		t.Fatal("failed replacement changed existing directory contents")
	}
}

func TestInkLoadErrorsExposeNoPartialDocument(t *testing.T) {
	dir := t.TempDir()
	canonical := fileTestEncode(t, fileTestSnapshot(t))
	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"invalid", []byte("not an ink document")},
		{"truncated-final-record", canonical[:len(canonical)-1]},
		{"trailing-data", append(append([]byte(nil), canonical...), 1)},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(dir, test.name+".ink")
			fileTestWrite(t, path, test.data)
			snapshot, err := loadInk(path)
			if err == nil || snapshot.Len() != 0 {
				t.Fatalf("failed load returned len=%d, err=%v", snapshot.Len(), err)
			}
			if got := fileTestRead(t, path); !bytes.Equal(got, test.data) {
				t.Fatal("failed load changed the source file")
			}
		})
	}
	for _, path := range []string{filepath.Join(dir, "missing.ink"), dir, "", "bad\x00path.ink"} {
		if snapshot, err := loadInk(path); err == nil || snapshot.Len() != 0 {
			t.Errorf("load %q returned len=%d, err=%v", path, snapshot.Len(), err)
		}
	}
	fileTestNoTemps(t, dir)
}

func TestInkSavePathErrorsDoNotCreateOrReplaceFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	old := filepath.Join(dir, "existing.ink")
	fileTestWrite(t, old, []byte("keep this document"))
	snapshot := fileTestSnapshot(t)
	for _, path := range []string{"", "bad\x00path.ink", filepath.Join("missing-parent", "drawing.ink"), filepath.Join(old, "drawing.ink")} {
		if err := saveInk(path, snapshot); err == nil {
			t.Errorf("save %q succeeded", path)
		}
		fileTestNoTemps(t, dir)
	}
	if got := fileTestRead(t, old); string(got) != "keep this document" {
		t.Fatal("path error damaged an existing file")
	}
	if _, err := os.Stat("missing-parent"); !os.IsNotExist(err) {
		t.Fatalf("save unexpectedly created a parent directory: %v", err)
	}
}
