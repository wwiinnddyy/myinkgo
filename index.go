package myinkgo

import (
	"math"
	"sort"
)

const indexCellSize = 256.0
const indexCellLimit = 16384

// strokeIndex is a conservative geometry index. Exceptionally large footprints
// live in overflow rather than expanding a document-sized bounding rectangle.
type strokeIndex struct {
	cells      map[Cell]map[StrokeID]*Stroke
	footprints map[StrokeID][]Cell
	overflow   map[StrokeID]*Stroke
	seen       map[StrokeID]uint64
	generation uint64
}

func newStrokeIndex() strokeIndex {
	return strokeIndex{cells: make(map[Cell]map[StrokeID]*Stroke), footprints: make(map[StrokeID][]Cell), overflow: make(map[StrokeID]*Stroke), seen: make(map[StrokeID]uint64)}
}

func (x *strokeIndex) add(s *Stroke) {
	footprint := make(map[Cell]struct{})
	large := false
	visit := func(c Cell) {
		if large {
			return
		}
		footprint[c] = struct{}{}
		if len(footprint) > indexCellLimit {
			large = true
		}
	}
	for i, p := range s.points {
		q := p
		if i > 0 {
			q = s.points[i-1]
		}
		if !VisitSegmentCells(q, p, indexCellSize, visit) {
			large = true
		}
		if large {
			x.overflow[s.id] = s
			return
		}
	}
	refs := make([]Cell, 0, len(footprint))
	for c := range footprint {
		bucket := x.cells[c]
		if bucket == nil {
			bucket = make(map[StrokeID]*Stroke)
			x.cells[c] = bucket
		}
		bucket[s.id] = s
		refs = append(refs, c)
	}
	x.footprints[s.id] = refs
}

func (x *strokeIndex) remove(s *Stroke) {
	for _, c := range x.footprints[s.id] {
		bucket := x.cells[c]
		delete(bucket, s.id)
		if len(bucket) == 0 {
			delete(x.cells, c)
		}
	}
	delete(x.footprints, s.id)
	delete(x.overflow, s.id)
	delete(x.seen, s.id)
}

func queryCells(r Rect) (Cell, Cell, bool) {
	if !r.Valid() {
		return Cell{}, Cell{}, false
	}
	for _, v := range [...]float64{r.Min.X, r.Min.Y, r.Max.X, r.Max.Y} {
		if math.Abs(v/indexCellSize) > 1e15 {
			return Cell{}, Cell{}, false
		}
	}
	a, b := CellAt(r.Min, indexCellSize), CellAt(r.Max, indexCellSize)
	w, h := b.X-a.X+1, b.Y-a.Y+1
	return a, b, w > 0 && h > 0 && w <= indexCellLimit && h <= indexCellLimit/w
}

func (x *strokeIndex) query(r Rect, strokes []*Stroke, order map[StrokeID]int) []*Stroke {
	if !r.Valid() {
		return nil
	}
	a, b, bounded := queryCells(r)
	if !bounded {
		var out []*Stroke
		for _, s := range strokes {
			if s.bounds.Intersects(r) {
				out = append(out, s)
			}
		}
		return out
	}
	x.generation++
	if x.generation == 0 {
		clear(x.seen)
		x.generation = 1
	}
	var out []*Stroke
	add := func(s *Stroke) {
		if x.seen[s.id] == x.generation {
			return
		}
		x.seen[s.id] = x.generation
		if s.bounds.Intersects(r) {
			out = append(out, s)
		}
	}
	for y := a.Y; y <= b.Y; y++ {
		for cx := a.X; cx <= b.X; cx++ {
			for _, s := range x.cells[Cell{cx, y}] {
				add(s)
			}
		}
	}
	for _, s := range x.overflow {
		add(s)
	}
	sort.Slice(out, func(i, j int) bool { return order[out[i].id] < order[out[j].id] })
	return out
}
