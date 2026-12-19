package model

import (
	"math/rand"
	"reflect"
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
		kept := disjoint(append([]CellRange(nil), ranges...))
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

// touch adds a cell to the place of sh at row and col, unless it has one.
func touch(sh *Sheet, row, col int) {
	if sh.Cell(row, col) == nil {
		sh.SetCell(row, Cell{Col: col, Format: sh.FormatAt(row, col)})
	}
}

func TestTouchCells(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewSource(2))
	for range 100 {
		got, want, each := &Sheet{}, &Sheet{}, &Sheet{}
		for range rnd.Intn(30) {
			row, c := rnd.Intn(12), Cell{Col: rnd.Intn(12), Type: NumberCell, Number: rnd.Float64()}
			format := uint32(rnd.Intn(5))
			for _, sh := range []*Sheet{got, want, each} {
				sh.SetCell(row, c)
				sh.TouchRow(c.Col).Format = format
				sh.TouchColumn(row).Format = format + 5
			}
		}
		ranges := make([]CellRange, rnd.Intn(4))
		for i := range ranges {
			top, left := rnd.Intn(12), rnd.Intn(12)
			ranges[i] = CellRange{top, left, top + rnd.Intn(3), left + rnd.Intn(3)}
			for row := top; row <= ranges[i].Bottom; row++ {
				for col := left; col <= ranges[i].Right; col++ {
					touch(want, row, col)
				}
			}
			var places, wantPlaces []CellRange
			each.TouchEach(ranges[i], func(row int, c *Cell) {
				if c != each.Cell(row, c.Col) {
					t.Fatalf("row %d: the cell %+v is not that of the sheet", row, c)
				}
				places = append(places, CellRange{Top: row, Left: c.Col})
			})
			for row := top; row <= ranges[i].Bottom; row++ {
				for col := left; col <= ranges[i].Right; col++ {
					wantPlaces = append(wantPlaces, CellRange{Top: row, Left: col})
				}
			}
			if !reflect.DeepEqual(places, wantPlaces) {
				t.Fatalf("%v: went through %v", ranges[i], places)
			}
		}
		got.TouchCells(ranges)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%v:\n got %+v\nwant %+v", ranges, got, want)
		}
		if !reflect.DeepEqual(each, want) {
			t.Fatalf("%v:\neach %+v\nwant %+v", ranges, each, want)
		}
	}
}
