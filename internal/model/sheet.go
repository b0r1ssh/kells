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
}

// Row is a row of a sheet that has cells.
type Row struct {
	Index int // from 0
	Cells []Cell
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

// SetCell sets the cell of sh at row and column c.Col to c.
func (sh *Sheet) SetCell(row int, c Cell) {
	i, ok := sh.findRow(row)
	if !ok {
		sh.Rows = append(sh.Rows, Row{})
		copy(sh.Rows[i+1:], sh.Rows[i:])
		sh.Rows[i] = Row{Index: row}
	}
	r := &sh.Rows[i]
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
