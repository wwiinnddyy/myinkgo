package myinkgo

import "unsafe"

// HistoryOptions sets whole-action retention targets. Zero selects the default.
// The newest action is retained even when it alone exceeds either target.
type HistoryOptions struct {
	MaxActions int
	MaxBytes   int64
}

// HistoryStats reports uniquely retained stroke storage, excluding the current
// document's strokes. Overage is the amount above the byte target.
type HistoryStats struct {
	Actions, UndoActions, RedoActions int
	Bytes, Overage                    int64
}

type strokeSplice struct {
	index         int
	before, after []*Stroke
}

type historyEntry struct {
	splices                 []strokeSplice
	beforeToken, afterToken uint64
}

type documentHistory struct {
	options HistoryOptions
	entries []historyEntry
	cursor  int
	refs    map[*Stroke]int
}

func newDocumentHistory(o HistoryOptions) (documentHistory, error) {
	if o.MaxActions < 0 || o.MaxBytes < 0 {
		return documentHistory{}, ErrInvalid
	}
	if o.MaxActions == 0 {
		o.MaxActions = 100
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 64 << 20
	}
	return documentHistory{options: o, refs: make(map[*Stroke]int)}, nil
}

func strokeStorage(s *Stroke) int64 {
	return int64(unsafe.Sizeof(Stroke{})) + int64(cap(s.points))*int64(unsafe.Sizeof(Point{})) + int64(cap(s.raw))*int64(unsafe.Sizeof(Sample{}))
}

func (h *documentHistory) reference(e historyEntry, delta int) {
	for _, p := range e.splices {
		for _, list := range [][]*Stroke{p.before, p.after} {
			for _, s := range list {
				h.refs[s] += delta
				if h.refs[s] == 0 {
					delete(h.refs, s)
				}
			}
		}
	}
}

func (d *Document) HistoryStats() HistoryStats {
	h := &d.history
	var bytes int64
	for s := range h.refs {
		if d.byID[s.id] != s {
			bytes += strokeStorage(s)
		}
	}
	return HistoryStats{Actions: len(h.entries), UndoActions: h.cursor, RedoActions: len(h.entries) - h.cursor, Bytes: bytes, Overage: max(0, bytes-h.options.MaxBytes)}
}

func (d *Document) HistoryOptions() HistoryOptions { return d.history.options }

// SetHistoryOptions updates retention targets and trims oldest actions above
// the new limits while keeping at least the newest action.
func (d *Document) SetHistoryOptions(o HistoryOptions) error {
	if o.MaxActions < 0 || o.MaxBytes < 0 {
		return ErrInvalid
	}
	if o.MaxActions == 0 {
		o.MaxActions = 100
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 64 << 20
	}
	d.history.options = o
	d.trimHistory()
	return nil
}

func (d *Document) trimHistory() {
	h := &d.history
	for len(h.entries) > 1 && (len(h.entries) > h.options.MaxActions || d.HistoryStats().Bytes > h.options.MaxBytes) {
		h.reference(h.entries[0], -1)
		copy(h.entries, h.entries[1:])
		h.entries[len(h.entries)-1] = historyEntry{}
		h.entries = h.entries[:len(h.entries)-1]
		if h.cursor > 0 {
			h.cursor--
		}
	}
}

func (d *Document) record(e historyEntry) {
	h := &d.history
	for _, old := range h.entries[h.cursor:] {
		h.reference(old, -1)
	}
	clear(h.entries[h.cursor:])
	h.entries = h.entries[:h.cursor]
	h.entries = append(h.entries, e)
	h.reference(e, 1)
	h.cursor++
	d.trimHistory()
}

func (d *Document) CanUndo() bool { return d.history.cursor > 0 }
func (d *Document) CanRedo() bool { return d.history.cursor < len(d.history.entries) }

func (d *Document) Undo() (Change, error) {
	if d.active != nil {
		return Change{}, ErrActive
	}
	if !d.CanUndo() {
		return Change{}, nil
	}
	if d.revision == ^uint64(0) {
		return Change{}, ErrInvalid
	}
	h := &d.history
	e := h.entries[h.cursor-1]
	reverse := make([]strokeSplice, len(e.splices))
	offset := 0
	for i, p := range e.splices {
		reverse[i] = strokeSplice{p.index + offset, p.after, p.before}
		offset += len(p.after) - len(p.before)
	}
	change := d.apply(reverse)
	h.cursor--
	d.token = e.beforeToken
	d.notify(change)
	return change, nil
}

func (d *Document) Redo() (Change, error) {
	if d.active != nil {
		return Change{}, ErrActive
	}
	if !d.CanRedo() {
		return Change{}, nil
	}
	if d.revision == ^uint64(0) {
		return Change{}, ErrInvalid
	}
	h := &d.history
	e := h.entries[h.cursor]
	change := d.apply(e.splices)
	h.cursor++
	d.token = e.afterToken
	d.notify(change)
	return change, nil
}
