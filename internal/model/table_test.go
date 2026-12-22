package model

import "testing"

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
