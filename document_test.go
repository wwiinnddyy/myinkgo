package myinkgo

import (
	"errors"
	"math"
	"slices"
	"testing"
)

func testDocument(t *testing.T, strokes ...*Stroke) *Document {
	t.Helper()
	snapshot, err := NewSnapshot(strokes)
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewDocument(snapshot, HistoryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func documentIDs(strokes []*Stroke) []StrokeID {
	ids := make([]StrokeID, len(strokes))
	for i, s := range strokes {
		ids[i] = s.ID()
	}
	return ids
}
func requireDocumentIDs(t *testing.T, d *Document, ids ...StrokeID) {
	t.Helper()
	if got := documentIDs(slices.Collect(d.Strokes())); !slices.Equal(got, ids) {
		t.Fatalf("ordered IDs %v, want %v", got, ids)
	}
}
func mustAppend(t *testing.T, d *Document, s *Stroke) {
	t.Helper()
	if _, err := d.Append(s); err != nil {
		t.Fatal(err)
	}
}

func TestDocumentOrderingAndAtomicMutation(t *testing.T) {
	a := testStroke(t, 1, testPoint(0, 0, 1, 0))
	b := testStroke(t, 2, testPoint(20, 0, 1, 0))
	c := testStroke(t, 3, testPoint(40, 0, 1, 0))
	d := testDocument(t, a)
	saved := d.Snapshot()
	mustAppend(t, d, b)
	mustAppend(t, d, c)
	requireDocumentIDs(t, d, 1, 2, 3)
	if saved.Len() != 1 || saved.StrokeAt(0) != a {
		t.Fatal("snapshot changed")
	}
	rev := d.Revision()
	if _, err := d.Append(b); !errors.Is(err, ErrInvalid) {
		t.Fatal("duplicate append accepted")
	}
	if _, err := d.Remove([]StrokeID{1, 999}); !errors.Is(err, ErrInvalid) {
		t.Fatal("missing remove accepted")
	}
	if d.Revision() != rev {
		t.Fatal("invalid operation changed revision")
	}
	if _, err := d.Remove([]StrokeID{2, 2}); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1, 3)
	if _, ok := d.Stroke(2); ok {
		t.Fatal("removed ID remains")
	}
	if _, err := d.Clear(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d)
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1, 3)
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1, 2, 3)
}

func TestTransactionOverlayIsolationAndRepeatedReplacement(t *testing.T) {
	a := testStroke(t, 1, testPoint(0, 0, 2, 0), testPoint(10, 0, 2, 1))
	b := testStroke(t, 2, testPoint(100, 0, 2, 0))
	d := testDocument(t, a, b)
	var changes []Change
	unsubscribe := d.Observe(func(c Change) { changes = append(changes, c) })
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	first := testStroke(t, 3, testPoint(200, 0, 2, 0))
	final := testStroke(t, 4, testPoint(300, 0, 2, 0))
	replacements := []*Stroke{first}
	if err := tx.Replace(1, replacements); err != nil {
		t.Fatal(err)
	}
	replacements[0] = b
	if got, ok := d.ViewStroke(3); !ok || got != first {
		t.Fatal("caller changed preview")
	}
	if err := tx.Replace(1, []*Stroke{final}); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.ViewStroke(3); ok {
		t.Fatal("preview compounded")
	}
	if _, ok := d.ViewStroke(1); ok {
		t.Fatal("original visible in overlay")
	}
	if got, _ := d.Stroke(1); got != a || d.Snapshot().StrokeAt(0) != a {
		t.Fatal("preview changed committed content")
	}
	region := Rectangle(Vec{290, -5}, Vec{310, 5})
	if len(d.Query(region)) != 0 {
		t.Fatal("committed query saw preview")
	}
	if got := documentIDs(d.ViewQuery(region)); !slices.Equal(got, []StrokeID{4}) {
		t.Fatalf("preview query %v", got)
	}
	if c := tx.Changes(); !c.Preview || len(c.Before) != 1 || c.Before[0] != a || len(c.After) != 1 || c.After[0] != final {
		t.Fatal("incorrect sparse changes")
	}
	if len(changes) != 0 || d.Dirty() || d.CanUndo() {
		t.Fatal("preview published content")
	}
	if _, err := d.Append(first); !errors.Is(err, ErrActive) {
		t.Fatal("active append accepted")
	}
	if _, err := d.Remove(nil); !errors.Is(err, ErrActive) {
		t.Fatal("active remove accepted")
	}
	if _, err := d.Clear(); !errors.Is(err, ErrActive) {
		t.Fatal("active clear accepted")
	}
	if _, err := d.Begin(); !errors.Is(err, ErrActive) {
		t.Fatal("nested transaction accepted")
	}
	if _, err := d.Undo(); !errors.Is(err, ErrActive) {
		t.Fatal("active undo accepted")
	}
	if _, err := d.Redo(); !errors.Is(err, ErrActive) {
		t.Fatal("active redo accepted")
	}
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 4, 2)
	if len(changes) != 1 || changes[0].Preview || d.HistoryStats().UndoActions != 1 {
		t.Fatal("commit was not one notification/action")
	}
	unsubscribe()
	unsubscribe()
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1, 2)
	if len(changes) != 1 {
		t.Fatal("cancelled subscriber called")
	}
}

func TestTransactionInvalidCommitRemainsCorrectable(t *testing.T) {
	a := testStroke(t, 1, testPoint(0, 0, 1, 0))
	b := testStroke(t, 2, testPoint(10, 0, 1, 0))
	d := testDocument(t, a, b)
	tx, _ := d.Begin()
	if err := tx.Replace(1, []*Stroke{b}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Commit(); !errors.Is(err, ErrInvalid) {
		t.Fatal("duplicate commit accepted")
	}
	requireDocumentIDs(t, d, 1, 2)
	if d.Dirty() || d.Revision() != 0 {
		t.Fatal("failed commit changed document")
	}
	if err := tx.Replace(1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 2)
	if err := tx.Replace(2, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("closed transaction accepted edit")
	}
}

func TestDocumentPaintGroupContiguityAndFragmentOrder(t *testing.T) {
	brush := DefaultHighlighter()
	groupStroke := func(id StrokeID, group PaintGroupID, b Brush) *Stroke {
		s, err := NewStroke(id, group, b, []Point{testPoint(float64(id), 0, 2, 0)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := groupStroke(1, 1, brush), groupStroke(2, 2, brush)
	d := testDocument(t, a)
	fragment := groupStroke(3, 1, brush)
	mustAppend(t, d, fragment)
	mustAppend(t, d, b)
	if _, err := d.Append(groupStroke(4, 1, brush)); err == nil {
		t.Fatal("noncontiguous group appended")
	}
	incompatible := brush
	incompatible.Color.A--
	if _, err := d.Append(groupStroke(5, 2, incompatible)); err == nil {
		t.Fatal("incompatible group appended")
	}
	tx, _ := d.Begin()
	f1, f2 := groupStroke(6, 1, brush), groupStroke(7, 1, brush)
	if err := tx.Replace(1, []*Stroke{f1, f2}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 6, 7, 3, 2)
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1, 3, 2)
	tx, _ = d.Begin()
	if err := tx.Replace(2, []*Stroke{groupStroke(8, 1, brush)}); err != nil {
		t.Fatal(err)
	}
	// Adjacent compatible fragments may merge their group after a replacement.
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	requireDocumentIDs(t, d, 1, 3, 8)
}

func TestDocumentIDsNeverRewind(t *testing.T) {
	s, err := NewStroke(4, 100, DefaultPen(), []Point{testPoint(0, 0, 1, 0)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := testDocument(t, s)
	id, _ := d.NextID()
	if id != 101 {
		t.Fatalf("next ID %d", id)
	}
	tx, _ := d.Begin()
	discarded, _ := d.NextID()
	if err := tx.Replace(4, []*Stroke{testStroke(t, 200, testPoint(0, 0, 1, 0))}); err != nil {
		t.Fatal(err)
	}
	tx.Cancel()
	next, _ := d.NextID()
	if next <= discarded || next <= 200 {
		t.Fatal("cancel rewound IDs")
	}
	mustAppend(t, d, testStroke(t, next, testPoint(1, 1, 1, 0)))
	revision := d.Revision()
	if _, err := d.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Redo(); err != nil {
		t.Fatal(err)
	}
	after, _ := d.NextID()
	if after <= next || d.Revision() <= revision {
		t.Fatal("history rewound allocator/revision")
	}
	edge := testStroke(t, StrokeID(math.MaxUint64-1), testPoint(0, 0, 1, 0))
	exhausted := testDocument(t, edge)
	if _, err := exhausted.NextID(); !errors.Is(err, ErrInvalid) {
		t.Fatal("exhausted ID accepted")
	}
}
