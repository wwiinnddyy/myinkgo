package myinkgo

import (
	"iter"
	"math"
	"slices"
	"sort"
)

// Change carries immutable strokes for sparse old/new geometry invalidation.
// Preview changes belong to a transaction and are never sent to observers.
type Change struct {
	Before, After []*Stroke
	Revision      uint64
	Preview       bool
}

type documentObserver struct{ callback func(Change) }

// Document owns ordered content and edit history. Its mutable methods require
// one owner; immutable strokes and snapshots may be read independently.
type Document struct {
	strokes                        []*Stroke
	byID                           map[StrokeID]*Stroke
	order                          map[StrokeID]int
	groups                         map[PaintGroupID]int
	index                          strokeIndex
	history                        documentHistory
	active                         *Transaction
	revision, token, serial, saved uint64
	next                           StrokeID
	observers                      []*documentObserver
}

func NewDocument(snapshot Snapshot, options HistoryOptions) (*Document, error) {
	h, err := newDocumentHistory(options)
	if err != nil {
		return nil, err
	}
	if err = validateOrder(snapshot.strokes); err != nil {
		return nil, err
	}
	d := &Document{strokes: slices.Clone(snapshot.strokes), byID: make(map[StrokeID]*Stroke), order: make(map[StrokeID]int), groups: make(map[PaintGroupID]int), index: newStrokeIndex(), history: h, token: 1, serial: 1, saved: 1, next: 1}
	for i, s := range d.strokes {
		d.byID[s.id], d.order[s.id] = s, i
		d.groups[s.group]++
		d.reserve(s)
		d.index.add(s)
	}
	return d, nil
}

func validateOrder(strokes []*Stroke) error {
	ids := make(map[StrokeID]struct{}, len(strokes))
	groups := make(map[PaintGroupID]Brush)
	var previous PaintGroupID
	for _, s := range strokes {
		if !validOwnedStroke(s) {
			return ErrInvalid
		}
		if _, exists := ids[s.id]; exists {
			return ErrInvalid
		}
		ids[s.id] = struct{}{}
		if b, exists := groups[s.group]; exists {
			if previous != s.group || b.Kind != s.brush.Kind || b.Color != s.brush.Color {
				return ErrInvalid
			}
		} else {
			groups[s.group] = s.brush
		}
		previous = s.group
	}
	return nil
}

// Private stroke fields can only be populated by the validating constructors.
func validOwnedStroke(s *Stroke) bool {
	return s != nil && s.id != 0 && uint64(s.id) != math.MaxUint64 && s.group != 0 && uint64(s.group) != math.MaxUint64 && len(s.points) != 0
}

func (d *Document) reserve(s *Stroke) {
	n := max(uint64(s.id), uint64(s.group))
	if n >= uint64(d.next) {
		d.next = StrokeID(n + 1)
	}
}
func (d *Document) Snapshot() Snapshot                 { return Snapshot{slices.Clone(d.strokes)} }
func (d *Document) Len() int                           { return len(d.strokes) }
func (d *Document) LastStroke() *Stroke {
	if len(d.strokes) == 0 {
		return nil
	}
	return d.strokes[len(d.strokes)-1]
}
func (d *Document) Stroke(id StrokeID) (*Stroke, bool) { s, ok := d.byID[id]; return s, ok }
func (d *Document) Strokes() iter.Seq[*Stroke]         { return slices.Values(d.strokes) }
func (d *Document) Query(r Rect) []*Stroke             { return d.index.query(r, d.strokes, d.order) }
func (d *Document) ViewQuery(r Rect) []*Stroke {
	if d.active != nil {
		return d.active.Query(r)
	}
	return d.Query(r)
}
func (d *Document) ViewStroke(id StrokeID) (*Stroke, bool) {
	if d.active != nil {
		for _, list := range d.active.replacements {
			for _, s := range list {
				if s.id == id {
					return s, true
				}
			}
		}
		if _, replaced := d.active.replacements[id]; replaced {
			return nil, false
		}
	}
	return d.Stroke(id)
}
func (d *Document) Revision() uint64   { return d.revision }
func (d *Document) StateToken() uint64 { return d.token }
func (d *Document) Dirty() bool        { return d.token != d.saved }
func (d *Document) MarkSaved()         { d.saved = d.token }
func (d *Document) NextID() (StrokeID, error) {
	if uint64(d.next) == math.MaxUint64 {
		return 0, ErrInvalid
	}
	id := d.next
	d.next++
	return id, nil
}
func (d *Document) Observe(callback func(Change)) func() {
	if callback == nil {
		return func() {}
	}
	observer := &documentObserver{callback}
	d.observers = append(d.observers, observer)
	return func() {
		observer.callback = nil
		for i, o := range d.observers {
			if o == observer {
				d.observers = slices.Delete(d.observers, i, i+1)
				break
			}
		}
	}
}
func (d *Document) notify(c Change) {
	// A subscriber may cancel another subscriber, or register a new one, while
	// being called. Copy observer references, not stroke data or callback state.
	for _, o := range slices.Clone(d.observers) {
		if o.callback != nil {
			o.callback(c)
		}
	}
}
func (d *Document) mutable() error {
	if d.active != nil {
		return ErrActive
	}
	if d.revision == math.MaxUint64 || d.serial == math.MaxUint64 {
		return ErrInvalid
	}
	return nil
}
func (d *Document) Append(s *Stroke) (Change, error) {
	if err := d.mutable(); err != nil {
		return Change{}, err
	}
	if !validOwnedStroke(s) || d.byID[s.id] != nil {
		return Change{}, ErrInvalid
	}
	if d.groups[s.group] != 0 {
		last := d.strokes[len(d.strokes)-1]
		if last.group != s.group || last.brush.Kind != s.brush.Kind || last.brush.Color != s.brush.Color {
			return Change{}, ErrInvalid
		}
	}
	return d.commit([]strokeSplice{{index: len(d.strokes), after: []*Stroke{s}}}, nil), nil
}
func (d *Document) Remove(ids []StrokeID) (Change, error) {
	if err := d.mutable(); err != nil {
		return Change{}, err
	}
	unique := make(map[StrokeID]struct{}, len(ids))
	for _, id := range ids {
		if d.byID[id] == nil {
			return Change{}, ErrInvalid
		}
		unique[id] = struct{}{}
	}
	positions := make([]int, 0, len(unique))
	for id := range unique {
		positions = append(positions, d.order[id])
	}
	sort.Ints(positions)
	splices := make([]strokeSplice, 0, len(positions))
	for _, i := range positions {
		splices = append(splices, strokeSplice{index: i, before: []*Stroke{d.strokes[i]}})
	}
	if len(splices) == 0 {
		return Change{}, nil
	}
	return d.commit(splices, nil), nil
}
func (d *Document) Clear() (Change, error) {
	if err := d.mutable(); err != nil {
		return Change{}, err
	}
	if len(d.strokes) == 0 {
		return Change{}, nil
	}
	return d.commit([]strokeSplice{{before: slices.Clone(d.strokes)}}, nil), nil
}

func spliceOrder(original []*Stroke, splices []strokeSplice) []*Stroke {
	n := len(original)
	for _, p := range splices {
		n += len(p.after) - len(p.before)
	}
	out := make([]*Stroke, 0, n)
	cursor := 0
	for _, p := range splices {
		out = append(out, original[cursor:p.index]...)
		out = append(out, p.after...)
		cursor = p.index + len(p.before)
	}
	return append(out, original[cursor:]...)
}
func (d *Document) apply(splices []strokeSplice) Change { return d.applyOrder(splices, nil) }
func (d *Document) applyOrder(splices []strokeSplice, ordered []*Stroke) Change {
	c := Change{Revision: d.revision + 1}
	if ordered == nil {
		if len(splices) == 1 && splices[0].index == len(d.strokes) && len(splices[0].before) == 0 {
			ordered = append(d.strokes, splices[0].after...)
		} else {
			ordered = spliceOrder(d.strokes, splices)
		}
	}
	for _, p := range splices {
		c.Before = append(c.Before, p.before...)
		c.After = append(c.After, p.after...)
		for _, s := range p.before {
			d.index.remove(s)
			delete(d.byID, s.id)
			delete(d.order, s.id)
			d.groups[s.group]--
			if d.groups[s.group] == 0 {
				delete(d.groups, s.group)
			}
		}
	}
	for _, p := range splices {
		for _, s := range p.after {
			d.byID[s.id] = s
			d.groups[s.group]++
			d.reserve(s)
			d.index.add(s)
		}
	}
	d.strokes = ordered
	// Only positions at/after the first splice can have changed.
	for i := splices[0].index; i < len(ordered); i++ {
		d.order[ordered[i].id] = i
	}
	d.revision++
	return c
}
func (d *Document) commit(splices []strokeSplice, ordered []*Stroke) Change {
	before := d.token
	c := d.applyOrder(splices, ordered)
	d.serial++
	d.token = d.serial
	d.record(historyEntry{splices: splices, beforeToken: before, afterToken: d.token})
	d.notify(c)
	return c
}

// Transaction is a sparse overlay on the committed document. Replacing the
// same original ID updates its preview, never transforms an earlier preview.
type Transaction struct {
	document     *Document
	replacements map[StrokeID][]*Stroke
	closed       bool
}

func (d *Document) Begin() (*Transaction, error) {
	if err := d.mutable(); err != nil {
		return nil, err
	}
	t := &Transaction{document: d, replacements: make(map[StrokeID][]*Stroke)}
	d.active = t
	return t, nil
}
func (t *Transaction) Replace(id StrokeID, replacements []*Stroke) error {
	if t.closed {
		return ErrInvalid
	}
	original := t.document.byID[id]
	if original == nil {
		return ErrInvalid
	}
	seen := make(map[StrokeID]struct{}, len(replacements))
	for _, s := range replacements {
		if !validOwnedStroke(s) {
			return ErrInvalid
		}
		if _, exists := seen[s.id]; exists {
			return ErrInvalid
		}
		seen[s.id] = struct{}{}
	}
	if len(replacements) == 1 && replacements[0] == original {
		delete(t.replacements, id)
		return nil
	}
	t.replacements[id] = slices.Clone(replacements)
	// Accepted preview identities are never recycled, even after cancellation.
	for _, s := range replacements {
		t.document.reserve(s)
	}
	return nil
}
func (t *Transaction) splices() []strokeSplice {
	d := t.document
	out := make([]strokeSplice, 0, len(t.replacements))
	for id, after := range t.replacements {
		out = append(out, strokeSplice{d.order[id], []*Stroke{d.byID[id]}, after})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].index < out[j].index })
	return out
}
func (t *Transaction) Changes() Change {
	c := Change{Revision: t.document.revision, Preview: true}
	if t.closed {
		return c
	}
	for _, p := range t.splices() {
		c.Before = append(c.Before, p.before...)
		c.After = append(c.After, p.after...)
	}
	return c
}
func (t *Transaction) Query(r Rect) []*Stroke {
	if t.closed {
		return t.document.Query(r)
	}
	if !r.Valid() {
		return nil
	}
	d := t.document
	type ranked struct {
		stroke          *Stroke
		order, fragment int
	}
	var candidates []ranked
	for _, s := range d.Query(r) {
		if _, replaced := t.replacements[s.id]; !replaced {
			candidates = append(candidates, ranked{s, d.order[s.id], 0})
		}
	}
	for id, list := range t.replacements {
		for i, s := range list {
			if s.bounds.Intersects(r) {
				candidates = append(candidates, ranked{s, d.order[id], i})
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		return a.order < b.order || a.order == b.order && a.fragment < b.fragment
	})
	out := make([]*Stroke, len(candidates))
	for i, c := range candidates {
		out[i] = c.stroke
	}
	return out
}
func (t *Transaction) Commit() (Change, error) {
	if t.closed {
		return Change{}, ErrInvalid
	}
	d := t.document
	splices := t.splices()
	if len(splices) == 0 {
		t.Cancel()
		return Change{}, nil
	}
	if d.revision == math.MaxUint64 || d.serial == math.MaxUint64 {
		return Change{}, ErrInvalid
	}
	ordered := spliceOrder(d.strokes, splices)
	if err := validateOrder(ordered); err != nil {
		return Change{}, err
	}
	t.closed = true
	d.active = nil
	t.replacements = nil
	return d.commit(splices, ordered), nil
}
func (t *Transaction) Cancel() {
	if t.closed {
		return
	}
	t.closed = true
	t.document.active = nil
	t.replacements = nil
}
