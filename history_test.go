package myinkgo

import (
	"bytes"
	"slices"
	"testing"
)

func encodedDocument(t *testing.T, d *Document) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Encode(&b, d.Snapshot()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestHistoryExactSplicesSavepointAndBranches(t *testing.T) {
	a := testStroke(t, 1, testPoint(0, 0, 1, 0), testPoint(10, 0, 3, 1))
	b := testStroke(t, 2, testPoint(0, 10, 2, 0))
	c := testStroke(t, 3, testPoint(0, 20, 4, 0))
	d := testDocument(t, a, b, c)
	initial := encodedDocument(t, d)
	initialToken := d.StateToken()
	tx, _ := d.Begin()
	f1 := testStroke(t, 4, testPoint(1, 0, 1, 0))
	f2 := testStroke(t, 5, testPoint(9, 0, 3, 1))
	if err := tx.Replace(1, []*Stroke{f1, f2}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Replace(3, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 4, 5, 2)
	changed := encodedDocument(t, d)
	token := d.StateToken()
	d.MarkSaved()
	if d.Dirty() {
		t.Fatal("savepoint dirty")
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(initial, encodedDocument(t, d)) || d.StateToken() != initialToken || !d.Dirty() {
		t.Fatal("undo did not restore initial content/state")
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(changed, encodedDocument(t, d)) || d.StateToken() != token || d.Dirty() {
		t.Fatal("redo did not restore savepoint")
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, d, testStroke(t, 6, testPoint(50, 0, 1, 0)))
	if d.CanRedo() || d.StateToken() == token || d.StateToken() == initialToken {
		t.Fatal("new branch reused state identity/redo")
	}
}

func TestHistoryNoopCancelPreservesRedoAndNotifications(t *testing.T) {
	a := testStroke(t, 1, testPoint(0, 0, 1, 0))
	d := testDocument(t)
	mustAppend(t, d, a)
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	notifications := 0
	stop := d.Observe(func(Change) { notifications++ })
	defer stop()
	token, rev := d.StateToken(), d.Revision()
	if _, err := d.Remove(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Clear(); err != nil {
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	tx.Cancel()
	tx, _ = d.Begin()
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !d.CanRedo() || notifications != 0 || d.StateToken() != token || d.Revision() != rev {
		t.Fatal("no-op/cancel consumed redo/state")
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	tx, _ = d.Begin()
	if err := tx.Replace(1, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Replace(1, []*Stroke{a}); err != nil {
		t.Fatal(err)
	}
	before := d.HistoryStats()
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if after := d.HistoryStats(); after != before {
		t.Fatalf("same-pointer replacement changed history: %v -> %v", before, after)
	}
	if notifications != 1 {
		t.Fatal("same-pointer no-op notified")
	}
}

func TestHistoryUniqueStorageAccounting(t *testing.T) {
	a := testStroke(t, 1, testPoint(0, 0, 1, 0))
	b := testStroke(t, 1, testPoint(10, 0, 1, 0), testPoint(20, 0, 1, 1))
	c := testStroke(t, 1, testPoint(30, 0, 1, 0))
	d := testDocument(t, a)
	replace := func(s *Stroke) {
		tx, _ := d.Begin()
		if err := tx.Replace(1, []*Stroke{s}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	replace(b)
	replace(c)
	stats := d.HistoryStats()
	if stats.Actions != 2 || stats.Bytes != strokeStorage(a)+strokeStorage(b) {
		t.Fatalf("shared storage counted incorrectly: %+v", stats)
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if stats = d.HistoryStats(); stats.Bytes != strokeStorage(a)+strokeStorage(c) || stats.UndoActions != 1 || stats.RedoActions != 1 {
		t.Fatalf("live storage included: %+v", stats)
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if stats = d.HistoryStats(); stats.Bytes != strokeStorage(b)+strokeStorage(c) {
		t.Fatalf("redo storage accounting: %+v", stats)
	}
}

func TestHistoryWholeActionEvictionAndOversizeRetention(t *testing.T) {
	d, err := NewDocument(Snapshot{}, HistoryOptions{MaxActions: 2, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	for id := StrokeID(1); id <= 3; id++ {
		mustAppend(t, d, testStroke(t, id, testPoint(float64(id), 0, 1, 0)))
	}
	if d.HistoryStats().Actions != 2 {
		t.Fatal("action target ignored")
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1)
	if d.CanUndo() {
		t.Fatal("evicted action still available")
	}
	big := testStroke(t, 10, testPoint(0, 0, 1, 0), testPoint(100, 0, 1, 1))
	snap, _ := NewSnapshot([]*Stroke{big})
	oversized, err := NewDocument(snap, HistoryOptions{MaxBytes: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oversized.Clear(); err != nil {
		t.Fatal(err)
	}
	stats := oversized.HistoryStats()
	if stats.Actions != 1 || stats.Bytes != strokeStorage(big) || stats.Overage != stats.Bytes-1 || !oversized.CanUndo() {
		t.Fatalf("latest oversize action lost: %+v", stats)
	}
	if _, err := oversized.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := slices.Collect(oversized.Strokes()); len(got) != 1 || got[0] != big {
		t.Fatal("oversized undo failed")
	}
	if oversized.HistoryStats().Bytes != 0 {
		t.Fatal("live stroke counted as history-retained")
	}
	// A later action may evict the whole older action to reach the byte target.
	if _, err := oversized.Redo(); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, oversized, testStroke(t, 11, testPoint(200, 0, 1, 0)))
	if stats = oversized.HistoryStats(); stats.Actions != 1 || stats.Bytes != 0 {
		t.Fatalf("byte eviction did not release old stroke: %+v", stats)
	}
}

func TestHistoryInvalidOptions(t *testing.T) {
	for _, options := range []HistoryOptions{{MaxActions: -1}, {MaxBytes: -1}} {
		if _, err := NewDocument(Snapshot{}, options); err == nil {
			t.Fatal("negative history option accepted")
		}
	}
}
