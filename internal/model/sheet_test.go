package model

import (
	"math/rand"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestSettle(t *testing.T) {
	t.Parallel()

	sh := &Sheet{
		Merges: []CellRange{{4, 0, 4, 3}, {0, 2, 9, 2}, {0, 0, 1, 1}, {1, 1, 3, 1}, {2, 0, 3, 1}, {4, 0, 5, 1}},
		Arrays: []CellRange{{1, 0, 2, 1}, {2, 1, 2, 1}},
	}
	for row := range 4 {
		for col := range 3 {
			sh.SetCell(row, Cell{Col: col, Type: NumberCell, Number: float64(10*row + col), Format: 1})
		}
	}
	f := Cell{Col: 0, Type: FormulaCell, Text: "A9:B10"}
	f.SetResult(Cell{Type: BoolCell, Bool: true})
	sh.SetCell(1, f)
	g := Cell{Col: 1, Type: FormulaCell, Text: "A9", Format: 2}
	g.SetResult(Cell{Type: TextCell, Text: "g"})
	sh.SetCell(2, g)
	sh.Settle()
	if want := []CellRange{{0, 0, 1, 1}, {0, 2, 9, 2}, {2, 0, 3, 1}, {4, 0, 5, 1}}; !reflect.DeepEqual(sh.Merges, want) {
		t.Errorf("merged ranges %v, want %v", sh.Merges, want)
	}
	if want := []CellRange{{1, 0, 2, 1}}; !reflect.DeepEqual(sh.Arrays, want) {
		t.Errorf("array formulas %v, want %v", sh.Arrays, want)
	}
	for _, c := range []struct {
		row, col int
		want     Cell
	}{
		{1, 0, f},
		{1, 1, Cell{Col: 1, Format: 1, Result: NumberCell, Number: 11}},
		{2, 1, Cell{Col: 1, Format: 2, Result: TextCell, Link: "g"}},
		{2, 2, Cell{Col: 2, Format: 1, Type: NumberCell, Number: 22}},
		{3, 0, Cell{Col: 0, Format: 1, Type: NumberCell, Number: 30}},
	} {
		if got := sh.Cell(c.row, c.col); got == nil || *got != c.want {
			t.Errorf("cell %d, %d: %+v, want %+v", c.row, c.col, got, c.want)
		}
	}
	if _, ok := sh.ArrayAt(1, 1); ok {
		t.Error("an array formula at one of its results")
	}
	if a, ok := sh.ArrayAt(1, 0); !ok || a != sh.Arrays[0] {
		t.Errorf("array formula %v, %v", a, ok)
	}
}

// TestDisjoint checks the ranges kept against each other, one by one.
func TestDisjoint(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewSource(1))
	for range 200 {
		ranges := make([]CellRange, 60)
		for i := range ranges {
			top, left := rnd.Intn(40), rnd.Intn(40)
			ranges[i] = CellRange{top, left, top + rnd.Intn(6), left + rnd.Intn(6)}
		}
		kept := disjoint(append([]CellRange(nil), ranges...), func(r CellRange) CellRange { return r })
		for i, a := range kept {
			if i > 0 && !kept[i-1].Before(a) {
				t.Fatalf("%v after %v", a, kept[i-1])
			}
			for _, b := range kept[:i] {
				if a.Overlaps(b) {
					t.Fatalf("%v overlaps %v", a, b)
				}
			}
		}
		for _, r := range ranges {
			overlaps := false
			for _, k := range kept {
				overlaps = overlaps || r.Overlaps(k)
			}
			if !overlaps {
				t.Fatalf("%v left out, which overlaps none of %v", r, kept)
			}
		}
	}
}

func TestResultValue(t *testing.T) {
	t.Parallel()

	for _, v := range []Cell{
		{}, {Type: TextCell, Text: "x"}, {Type: NumberCell, Number: 2}, {Type: BoolCell, Bool: true},
		{Type: DateCell, Time: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)},
	} {
		c := Cell{Col: 3, Format: 4, Type: FormulaCell, Text: "A1"}
		c.SetResult(v)
		if v.Col, v.Format = 3, 4; c.ResultValue() != v || c.Text != "A1" {
			t.Errorf("%+v: %+v", v, c.ResultValue())
		}
	}
}

func TestTouchCells(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewSource(2))
	for range 100 {
		got, want := &Sheet{}, &Sheet{}
		for range rnd.Intn(30) {
			row, c := rnd.Intn(12), Cell{Col: rnd.Intn(12), Type: NumberCell, Number: rnd.Float64()}
			got.SetCell(row, c)
			want.SetCell(row, c)
		}
		ranges := make([]CellRange, rnd.Intn(4))
		for i := range ranges {
			top, left := rnd.Intn(12), rnd.Intn(12)
			ranges[i] = CellRange{top, left, top + rnd.Intn(3), left + rnd.Intn(3)}
			for row := top; row <= ranges[i].Bottom; row++ {
				for col := left; col <= ranges[i].Right; col++ {
					want.Touch(row, col)
				}
			}
		}
		got.TouchCells(ranges)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%v:\n got %+v\nwant %+v", ranges, got, want)
		}
	}
}

// TestSettleSizes checks which columns take the width a file gives those
// that state none, those that hold cells, merged ranges or drawings, and
// that the drawings take the frames their cells give them.
func TestSettleSizes(t *testing.T) {
	t.Parallel()

	sheet := func() *Sheet {
		return &Sheet{Columns: []Column{{Index: 1, Width: 5}, {Index: 2, Hidden: true}, {Index: 9, Format: 3}}}
	}
	spread := []Column{{Index: 1, Width: 5}, {Index: 2, Hidden: true, Width: 7}, {Index: 9, Format: 3, Width: 7}}
	with := func(cols ...int) []Column {
		var out []Column
		for i, next := 0, spread; i < 12; i++ {
			switch {
			case len(next) > 0 && next[0].Index == i:
				out, next = append(out, next[0]), next[1:]
			case slices.Contains(cols, i):
				out = append(out, Column{Index: i, Width: 7})
			}
		}
		return out
	}
	for name, c := range map[string]struct {
		fill   func(sh *Sheet)
		budget int
		want   []Column
	}{
		"nothing":    {func(*Sheet) {}, 100, with()},
		"a cell":     {func(sh *Sheet) { sh.SetCell(3, Cell{Col: 4, Type: BoolCell}) }, 100, with(0, 3, 4)},
		"a merge":    {func(sh *Sheet) { sh.Merges = []CellRange{{Right: 3}} }, 100, with(0, 3)},
		"a drawing":  {func(sh *Sheet) { sh.Drawings = []*Shape{{Cells: CellAnchor{To: CellPoint{Col: 11}}}} }, 100, with(0, 3, 4, 5, 6, 7, 8, 10, 11)},
		"no budget":  {func(sh *Sheet) { sh.SetCell(3, Cell{Col: 4, Type: BoolCell}) }, 0, with()},
		"budget cut": {func(sh *Sheet) { sh.SetCell(3, Cell{Col: 4, Type: BoolCell}) }, 2, with(0, 3)},
	} {
		sh, budget := sheet(), c.budget
		c.fill(sh)
		sh.SettleSizes(7, &budget)
		if !reflect.DeepEqual(sh.Columns, c.want) || budget != c.budget-(len(c.want)-len(spread)) {
			t.Errorf("%s: columns %+v, want %+v; %d left", name, sh.Columns, c.want, budget)
		}
	}
	sh, budget := sheet(), 100
	sh.SetCell(0, Cell{Col: 4, Type: BoolCell})
	if sh.SettleSizes(0, &budget); !reflect.DeepEqual(sh.Columns, sheet().Columns) {
		t.Errorf("of no width, columns %+v", sh.Columns)
	}

	const col, row = ExcelColumnWidth, ExcelRowHeight
	from, to := CellPoint{Col: 1, Row: 2, X: 9}, CellPoint{Col: 3, Row: 4, Y: 9}
	sh = &Sheet{Drawings: []*Shape{
		{Cells: CellAnchor{From: from, To: to}},
		{Cells: CellAnchor{From: from, To: to, Move: MoveOnly}, Frame: Rect{Width: 77, Height: 88}},
	}}
	sh.SettleSizes(0, &budget)
	want := []Rect{{X: col + 9, Y: 2 * row, Width: 2*col - 9, Height: 2*row + 9}, {X: col + 9, Y: 2 * row, Width: 77, Height: 88}}
	for i, s := range sh.Drawings {
		if s.Frame != want[i] {
			t.Errorf("drawing %d at %+v, want %+v", i, s.Frame, want[i])
		}
		if a, b := sh.CornersOf(want[0]); a != from || b != to {
			t.Errorf("corners at %+v and %+v, want %+v and %+v", a, b, from, to)
		}
	}
}
