package model

import (
	"reflect"
	"testing"
)

// grid returns a table of empty cells, rows by columns.
func grid(rows, columns int) *Table {
	t := &Table{Cells: make([][]TableCell, rows)}
	for r := range t.Cells {
		t.Cells[r] = make([]TableCell, columns)
	}
	return t
}

func TestTableColumns(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		table *Table
		want  int
	}{
		{&Table{}, 0},
		{grid(0, 0), 0},
		{grid(1, 0), 0},
		{grid(1, 4), 4},
		{grid(3, 2), 2},
	} {
		if got := tt.table.Columns(); got != tt.want {
			t.Errorf("a table of %d rows has %d columns, want %d", len(tt.table.Cells), got, tt.want)
		}
	}
}

func TestTableMerge(t *testing.T) {
	t.Parallel()

	// A table of 3 by 3 cells: A1:B2 merged, then B3:C3.
	merges := []CellRange{{Top: 0, Left: 0, Bottom: 1, Right: 1}, {Top: 2, Left: 1, Bottom: 2, Right: 2}}
	tb := grid(3, 3)
	tb.Merges = merges
	// The merged range of each cell, from 1; 0 for none.
	want := [3][3]int{
		{1, 1, 0},
		{1, 1, 0},
		{0, 2, 2},
	}
	for r := range want {
		for c, i := range want[r] {
			m, ok := tb.Merge(r, c)
			switch {
			case i == 0 && (ok || m != CellRange{}):
				t.Errorf("cell %d, %d in %v, %v, want in none", r, c, m, ok)
			case i != 0 && (!ok || m != merges[i-1]):
				t.Errorf("cell %d, %d in %v, %v, want in %v", r, c, m, ok, merges[i-1])
			}
		}
	}

	for _, rc := range [][2]int{{-1, 0}, {0, -1}, {3, 1}, {2, 3}} {
		if m, ok := tb.Merge(rc[0], rc[1]); ok {
			t.Errorf("cell %d, %d out of the table in %v", rc[0], rc[1], m)
		}
	}
	if m, ok := grid(2, 2).Merge(0, 0); ok {
		t.Errorf("cell 0, 0 of a table that merges none in %v", m)
	}
}

// The side of a merged range is that of the cells along it, each of which may
// have its own.
func TestTableSides(t *testing.T) {
	t.Parallel()

	tb, m := grid(3, 3), CellRange{Top: 0, Left: 1, Bottom: 1, Right: 2}
	sides := [4]Opt[Border]{Some(line(1)), Some(line(2)), Some(line(3)), Some(line(4))}
	for side, b := range sides {
		tb.SetSide(m, side, b)
	}
	want := grid(3, 3)
	want.Cells[0][1] = TableCell{Top: sides[TopLine], Left: sides[LeftLine]}
	want.Cells[0][2] = TableCell{Top: sides[TopLine], Right: sides[RightLine]}
	want.Cells[1][1] = TableCell{Bottom: sides[BottomLine], Left: sides[LeftLine]}
	want.Cells[1][2] = TableCell{Bottom: sides[BottomLine], Right: sides[RightLine]}
	if !reflect.DeepEqual(tb, want) {
		t.Errorf("cells\n%+v\nwant\n%+v", tb.Cells, want.Cells)
	}
	for side, want := range sides {
		if b, alike := tb.Side(m, side); b != want || !alike {
			t.Errorf("side %d is %+v, alike %v; want %+v", side, b, alike, want)
		}
	}
	tb.Cells[1][2].Bottom = Some(line(9))
	if b, alike := tb.Side(m, BottomLine); b.Set || alike {
		t.Errorf("the bottom of two cells that differ is %+v, alike %v", b, alike)
	}
	if b, alike := tb.Side(m.along(RightLine), BottomLine); b != Some(line(9)) || !alike {
		t.Errorf("the bottom of one of them is %+v, alike %v", b, alike)
	}
}

// A format may have all the look of a merged range on its first cell, and any
// on those it covers.
func TestSpreadMerges(t *testing.T) {
	t.Parallel()

	first, covered := []*Paragraph{para("first", nil)}, []*Paragraph{para("covered", nil)}
	stale := TableCell{Paragraphs: covered, Fill: fill(8), Top: Some(line(8)), Bottom: Some(line(8)), Left: Some(line(8)), Right: Some(line(8))}
	tb := grid(4, 2)
	tb.Merges = []CellRange{{Top: 0, Left: 0, Bottom: 2, Right: 1}}
	tb.Cells[0][0] = TableCell{Paragraphs: first, Fill: fill(9), Top: Some(line(1)), Left: Some(line(2)), Bottom: Some(line(3)), Right: Some(Border{})}
	tb.Cells[0][1], tb.Cells[1][0], tb.Cells[1][1], tb.Cells[2][0], tb.Cells[2][1] = stale, stale, stale, stale, stale
	tb.Cells[3][0] = stale // under the range
	tb.SpreadMerges()

	top, left, bottom, right := Some(line(1)), Some(line(2)), Some(line(3)), Some(Border{})
	want := [][]TableCell{
		{{Paragraphs: first, Fill: fill(9), Top: top, Left: left}, {Paragraphs: covered, Top: top, Right: right}},
		{{Paragraphs: covered, Left: left}, {Paragraphs: covered, Right: right}},
		{{Paragraphs: covered, Bottom: bottom, Left: left}, {Paragraphs: covered, Bottom: bottom, Right: right}},
		{stale, {}},
	}
	if !reflect.DeepEqual(tb.Cells, want) {
		t.Errorf("cells\n%+v\nwant\n%+v", tb.Cells, want)
	}
}

func TestCellFill(t *testing.T) {
	t.Parallel()

	of := func(c Color, transparency float64) CellFill {
		return CellFill{Filled: true, Color: c, Transparency: transparency}
	}
	for _, tt := range []struct {
		name string
		f    Filling
		want CellFill
	}{
		{"no fill", Filling{Fill: 1, FillTransparency: 0.5}, CellFill{}},
		{"a color", Filling{HasFill: true, Fill: 1, FillTransparency: 0.25}, of(1, 0.25)},
		{"a gradient", Filling{HasFill: true, Fill: 1, Gradient: &Gradient{Stops: []GradientStop{{Color: 1, Transparency: 0.5}, {Position: 1, Color: 2}}}}, of(1, 0.5)},
		{"a picture", Filling{HasFill: true, Fill: 1, FillPicture: &PictureFill{}}, CellFill{}},
	} {
		if got := tt.f.OfCell(); got != tt.want {
			t.Errorf("%s fills a cell with %+v, want %+v", tt.name, got, tt.want)
		}
	}

	for _, tt := range []struct {
		name             string
		f, back, visible CellFill
	}{
		{"over nothing", of(1, 0.5), CellFill{}, of(1, 0.5)},
		{"nothing", CellFill{}, of(2, 0.5), of(2, 0.5)},
		{"an opaque fill", of(1, 0), of(2, 0), of(1, 0)},
		{"half a black over a white", of(0, 0.5), of(0xFFFFFF, 0), of(0x808080, 0)},
		// The black is two thirds of what shows, three quarters in all.
		{"half a black over half a white", of(0, 0.5), of(0xFFFFFF, 0.5), of(0x555555, 0.25)},
		{"an invisible fill", of(1, 1), of(2, 1), of(1, 1)},
	} {
		if got := tt.f.Over(tt.back); got != tt.visible {
			t.Errorf("%s shows as %+v, want %+v", tt.name, got, tt.visible)
		}
	}
}
