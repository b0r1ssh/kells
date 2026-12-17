package model

import (
	"sort"
	"time"
)

// Sheet is a sheet of a workbook. Its rows are in order, each with its
// cells in order: a sheet filled row by row, cell by cell, only appends.
type Sheet struct {
	Name string
	Rows []Row
	// Columns are the columns of a width of their own or hidden, in order.
	Columns []Column
	// Merges are the merged ranges of cells, none overlapping another.
	Merges []CellRange
	// Arrays are the ranges of array formulas, none overlapping another:
	// the first cell of each holds the formula, the others its results.
	Arrays []CellRange
	// FrozenRows and FrozenCols are the rows at the top and the columns at
	// the left that stay in view when the rest scrolls.
	FrozenRows, FrozenCols int
	TabColor               Opt[Color]
	Hidden                 bool
}

// Row is a row of a sheet that has cells, a height of its own, or is
// hidden.
type Row struct {
	Index  int // from 0
	Cells  []Cell
	Height int64 // in EMU, 0 for the default height
	Hidden bool
}

// Column is a column of a sheet of a width of its own, or hidden.
type Column struct {
	Index  int   // from 0
	Width  int64 // in EMU, 0 for the default width
	Hidden bool
}

// CellRange is a rectangle of cells, from its top left to its bottom
// right cell, from 0.
type CellRange struct {
	Top, Left, Bottom, Right int
}

// Overlaps reports whether r and o share a cell.
func (r CellRange) Overlaps(o CellRange) bool {
	return r.Top <= o.Bottom && o.Top <= r.Bottom && r.Left <= o.Right && o.Left <= r.Right
}

// CellType is the type of the value of a cell.
type CellType uint8

// The types of cell values. A cell of NoValue has a format alone.
const (
	NoValue CellType = iota
	TextCell
	NumberCell
	BoolCell
	DateCell
	FormulaCell // its Text the formula, in the syntax of Excel, without "="
)

// Cell is a cell of a row that has a value, a format, or both. It holds
// the place of its format in the formats of its workbook, which keeps
// each once, so that a sheet of many cells stays small.
type Cell struct {
	Col    int // from 0
	Text   string
	Number float64
	Time   time.Time // the date of a DateCell, as its clock shows it, in UTC
	Link   string    // the target of the hyperlink of a TextCell
	Format uint32    // see Workbook.Format, 0 for the default format
	Type   CellType
	Bool   bool
}

// Cell returns the cell of sh at row and col, nil when it has neither
// value nor format.
func (sh *Sheet) Cell(row, col int) *Cell {
	i, ok := sh.findRow(row)
	if !ok {
		return nil
	}
	cells := sh.Rows[i].Cells
	j := sort.Search(len(cells), func(j int) bool { return cells[j].Col >= col })
	if j == len(cells) || cells[j].Col != col {
		return nil
	}
	return &cells[j]
}

// Touch returns the cell of sh at row and col, adding a cell of NoValue
// when it has none.
func (sh *Sheet) Touch(row, col int) *Cell {
	if c := sh.Cell(row, col); c != nil {
		return c
	}
	sh.SetCell(row, Cell{Col: col})
	return sh.Cell(row, col)
}

// Row returns row of sh, nil when it has no entry.
func (sh *Sheet) Row(row int) *Row {
	if i, ok := sh.findRow(row); ok {
		return &sh.Rows[i]
	}
	return nil
}

// TouchRow returns row of sh, adding an empty entry when it has none.
func (sh *Sheet) TouchRow(row int) *Row {
	i, ok := sh.findRow(row)
	if !ok {
		sh.Rows = append(sh.Rows, Row{})
		copy(sh.Rows[i+1:], sh.Rows[i:])
		sh.Rows[i] = Row{Index: row}
	}
	return &sh.Rows[i]
}

// Column returns column col of sh, nil when it has no entry.
func (sh *Sheet) Column(col int) *Column {
	i := sort.Search(len(sh.Columns), func(i int) bool { return sh.Columns[i].Index >= col })
	if i < len(sh.Columns) && sh.Columns[i].Index == col {
		return &sh.Columns[i]
	}
	return nil
}

// TouchColumn returns column col of sh, adding an entry when it has none.
func (sh *Sheet) TouchColumn(col int) *Column {
	i := sort.Search(len(sh.Columns), func(i int) bool { return sh.Columns[i].Index >= col })
	if i == len(sh.Columns) || sh.Columns[i].Index != col {
		sh.Columns = append(sh.Columns, Column{})
		copy(sh.Columns[i+1:], sh.Columns[i:])
		sh.Columns[i] = Column{Index: col}
	}
	return &sh.Columns[i]
}

// SetCell sets the cell of sh at row and column c.Col to c.
func (sh *Sheet) SetCell(row int, c Cell) {
	r := sh.TouchRow(row)
	n := len(r.Cells)
	if n == 0 || r.Cells[n-1].Col < c.Col { // filled in order
		r.Cells = append(r.Cells, c)
		return
	}
	j := sort.Search(n, func(j int) bool { return r.Cells[j].Col >= c.Col })
	if r.Cells[j].Col == c.Col {
		r.Cells[j] = c
		return
	}
	r.Cells = append(r.Cells, Cell{})
	copy(r.Cells[j+1:], r.Cells[j:])
	r.Cells[j] = c
}

// findRow returns the place of row in sh.Rows, and whether it is there.
func (sh *Sheet) findRow(row int) (int, bool) {
	n := len(sh.Rows)
	if n == 0 || sh.Rows[n-1].Index < row { // filled in order
		return n, false
	}
	i := sort.Search(n, func(i int) bool { return sh.Rows[i].Index >= row })
	return i, sh.Rows[i].Index == row
}

// Array returns the range of the array formula of sh that holds the cell
// at row and col, and whether one does.
func (sh *Sheet) Array(row, col int) (CellRange, bool) {
	for _, a := range sh.Arrays {
		if a.Top <= row && row <= a.Bottom && a.Left <= col && col <= a.Right {
			return a, true
		}
	}
	return CellRange{}, false
}
