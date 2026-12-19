package model

import (
	"cmp"
	"slices"
	"sort"
	"time"
)

// Sheet is a sheet of a workbook. Its rows are in order, each with its
// cells in order: a sheet filled row by row, cell by cell, only appends.
type Sheet struct {
	Name string
	Rows []Row
	// Columns are the columns of a width or a format of their own, or hidden,
	// in order.
	Columns []Column
	// Merges are the merged ranges of cells, in order, from top to bottom
	// then left to right, none overlapping another.
	Merges []CellRange
	// Arrays are the ranges of array formulas, in the same order, none
	// overlapping another: the first cell of each holds the formula, the
	// others, of NoValue, its results.
	Arrays []CellRange
	// FrozenRows and FrozenCols are the rows at the top and the columns at
	// the left that stay in view when the rest scrolls.
	FrozenRows, FrozenCols int
	TabColor               Opt[Color]
	Hidden                 bool
	// Original holds what the sheet keeps of its file: elements by name, and
	// one part, the sheet itself, for its relationships to the parts the
	// workbook keeps.
	Original *Original
}

// Row is a row of a sheet that has cells, a height or a format of its own,
// or is hidden.
type Row struct {
	Index  int // from 0
	Cells  []Cell
	Height int64  // in EMU, 0 for the default height
	Format uint32 // of the cells it does not hold, 0 for that of their column
	Hidden bool
}

// Column is a column of a sheet of a width or a format of its own, or
// hidden.
type Column struct {
	Index  int    // from 0
	Width  int64  // in EMU, 0 for the default width
	Format uint32 // of the cells its sheet does not hold, 0 for the default one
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

// Before reports whether r comes before o in a sheet: from top to bottom,
// then left to right.
func (r CellRange) Before(o CellRange) bool {
	return r.Top < o.Top || r.Top == o.Top && r.Left < o.Left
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
// each once, so that a sheet of many cells stays small. Its format is its
// own: the default one, 0, stands in a row or a column of another.
type Cell struct {
	Col    int // from 0
	Text   string
	Number float64
	Time   time.Time // the date of a DateCell, as its clock shows it, in UTC
	Link   string    // the target of the hyperlink of a TextCell
	Format uint32    // see Workbook.Format, 0 for the default format
	Type   CellType
	Bool   bool
	// Result is the type of the value that the formula of a FormulaCell, or
	// the array formula whose results a cell of NoValue shows, gave when its
	// file was saved, NoValue when unknown: see SetResult. The writers leave
	// it out, as office suites compute the formulas again.
	Result CellType
}

// SetResult makes the value of v the result of c, a formula or a cell an
// array formula shows its results in. c holds it in its own fields, the
// text in Link, which only a TextCell uses, as Text holds the formula: a
// cell stays small.
func (c *Cell) SetResult(v Cell) {
	c.Result, c.Link, c.Number, c.Bool, c.Time = v.Type, v.Text, v.Number, v.Bool, v.Time
}

// ResultValue returns the result of c, a formula or a cell an array
// formula shows its results in, as a cell of that value: of NoValue when
// unknown.
func (c *Cell) ResultValue() Cell {
	if c.Result == NoValue {
		return Cell{Col: c.Col, Format: c.Format}
	}
	return Cell{Col: c.Col, Format: c.Format, Type: c.Result, Text: c.Link, Number: c.Number, Bool: c.Bool, Time: c.Time}
}

// Cell returns the cell of sh at row and col, nil when it has neither
// value nor format.
func (sh *Sheet) Cell(row, col int) *Cell {
	i, ok := sh.findRow(row)
	if !ok {
		return nil
	}
	cells := sh.Rows[i].Cells
	if n := len(cells); n == 0 || cells[n-1].Col < col { // filled in order
		return nil
	}
	j := sort.Search(len(cells), func(j int) bool { return cells[j].Col >= col })
	if cells[j].Col != col {
		return nil
	}
	return &cells[j]
}

// FormatAt returns the format of the cell of sh at row and col: its own, or,
// for one sh does not hold, that of its row, or else of its column.
func (sh *Sheet) FormatAt(row, col int) uint32 {
	if c := sh.Cell(row, col); c != nil {
		return c.Format
	}
	return sh.Inherited(sh.Row(row), col)
}

// Inherited returns the format a cell that sh does not hold takes in r, nil
// for a row without entry, at col: that of the row, or else of the column.
func (sh *Sheet) Inherited(r *Row, col int) uint32 {
	if r != nil && r.Format != 0 {
		return r.Format
	}
	if c := sh.Column(col); c != nil {
		return c.Format
	}
	return 0
}

// TouchEach calls fn with each place of r, row by row: its row and its cell,
// added when sh holds none there, of NoValue and of the format of the place.
func (sh *Sheet) TouchEach(r CellRange, fn func(row int, c *Cell)) {
	width := r.Right - r.Left + 1
	for row := r.Top; row <= r.Bottom; row++ {
		line := sh.TouchRow(row)
		old := len(line.Cells)
		from := sort.Search(old, func(j int) bool { return line.Cells[j].Col >= r.Left })
		to := from + sort.Search(old-from, func(j int) bool { return line.Cells[from+j].Col > r.Right })
		if missing := width - (to - from); missing > 0 {
			cells := slices.Grow(line.Cells, missing)[:old+missing]
			copy(cells[from+width:], cells[to:old])
			// From the last one, so that none is written over before it moves.
			for k, col := to-1, r.Right; col >= r.Left; col-- {
				if k >= from && cells[k].Col == col {
					cells[from+col-r.Left] = cells[k]
					k--
				} else {
					cells[from+col-r.Left] = Cell{Col: col, Format: sh.Inherited(line, col)}
				}
			}
			line.Cells = cells
		}
		for j := from; j < from+width; j++ {
			fn(row, &line.Cells[j])
		}
	}
}

// TouchCells adds a cell, as TouchEach does, to each place of ranges that
// has none.
// It goes through the rows of sh once, however many cells it adds.
func (sh *Sheet) TouchCells(ranges []CellRange) {
	type place struct{ row, col int }
	var places []place
	for _, r := range ranges {
		for row := r.Top; row <= r.Bottom; row++ {
			for col := r.Left; col <= r.Right; col++ {
				if sh.Cell(row, col) == nil {
					places = append(places, place{row, col})
				}
			}
		}
	}
	if len(places) == 0 {
		return
	}
	slices.SortFunc(places, func(a, b place) int { return cmp.Or(cmp.Compare(a.row, b.row), cmp.Compare(a.col, b.col)) })
	places = slices.Compact(places)
	old := sh.Rows
	sh.Rows = make([]Row, 0, len(old)+len(places))
	for len(places) > 0 {
		row := places[0].row
		n := sort.Search(len(old), func(i int) bool { return old[i].Index >= row })
		sh.Rows, old = append(sh.Rows, old[:n]...), old[n:]
		r := Row{Index: row}
		if len(old) > 0 && old[0].Index == row {
			r, old = old[0], old[1:]
		}
		k := 1
		for k < len(places) && places[k].row == row {
			k++
		}
		cells, from := make([]Cell, 0, len(r.Cells)+k), r.Cells
		for _, p := range places[:k] {
			n := sort.Search(len(from), func(i int) bool { return from[i].Col > p.col })
			cells, from = append(append(cells, from[:n]...), Cell{Col: p.col, Format: sh.Inherited(&r, p.col)}), from[n:]
		}
		r.Cells, places = append(cells, from...), places[k:]
		sh.Rows = append(sh.Rows, r)
	}
	sh.Rows = append(sh.Rows, old...)
}

// Row returns row of sh, nil when it has no entry.
func (sh *Sheet) Row(row int) *Row {
	if i, ok := sh.findRow(row); ok {
		return &sh.Rows[i]
	}
	return nil
}

// TouchRow returns row of sh, adding an empty entry when it has none.
func (sh *Sheet) TouchRow(row int) *Row { return &sh.Rows[sh.touchRow(row)] }

// touchRow returns the place of the entry TouchRow returns in sh.Rows.
func (sh *Sheet) touchRow(row int) int {
	i, ok := sh.findRow(row)
	if !ok {
		sh.Rows = append(sh.Rows, Row{})
		copy(sh.Rows[i+1:], sh.Rows[i:])
		sh.Rows[i] = Row{Index: row}
	}
	return i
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
	i := sh.touchRow(row)
	r := &sh.Rows[i]
	n := len(r.Cells)
	if n == 0 || r.Cells[n-1].Col < c.Col { // filled in order
		if cap(r.Cells) == 0 && i > 0 {
			// Rows often have as many cells as the one above.
			r.Cells = make([]Cell, 0, max(1, len(sh.Rows[i-1].Cells)))
		}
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
	if sh.Rows[n-1].Index == row {
		return n - 1, true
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

// ArrayAt returns the range of the array formula that the cell at row and
// col holds, and whether it holds one.
func (sh *Sheet) ArrayAt(row, col int) (CellRange, bool) {
	at := CellRange{Top: row, Left: col}
	i := sort.Search(len(sh.Arrays), func(i int) bool { return !sh.Arrays[i].Before(at) })
	if i < len(sh.Arrays) && sh.Arrays[i].Top == row && sh.Arrays[i].Left == col {
		return sh.Arrays[i], true
	}
	return CellRange{}, false
}

// EachCell calls fn with each cell of sh in r that has a value or a format,
// and its row.
func (sh *Sheet) EachCell(r CellRange, fn func(row int, c *Cell)) {
	sh.EachPlace(r, func(i, j int) { fn(sh.Rows[i].Index, &sh.Rows[i].Cells[j]) })
}

// EachPlace calls fn with the place of each such cell: sh.Rows[i].Cells[j].
func (sh *Sheet) EachPlace(r CellRange, fn func(i, j int)) {
	i := sort.Search(len(sh.Rows), func(i int) bool { return sh.Rows[i].Index >= r.Top })
	for ; i < len(sh.Rows) && sh.Rows[i].Index <= r.Bottom; i++ {
		cells := sh.Rows[i].Cells
		j := sort.Search(len(cells), func(j int) bool { return cells[j].Col >= r.Left })
		for ; j < len(cells) && cells[j].Col <= r.Right; j++ {
			fn(i, j)
		}
	}
}

// Settle puts what a reader gathered in sh in the order of the model: its
// merged ranges and array formulas sorted, those that overlap one before
// them left out, and the cells an array formula shows its results in
// without value, but for the results.
func (sh *Sheet) Settle() {
	sh.Merges, sh.Arrays = disjoint(sh.Merges), disjoint(sh.Arrays)
	for _, a := range sh.Arrays {
		sh.EachCell(a, func(row int, c *Cell) {
			if row == a.Top && c.Col == a.Left || c.Type == NoValue {
				return
			}
			v := *c
			if c.Type == FormulaCell {
				v = c.ResultValue()
			}
			*c = Cell{Col: c.Col, Format: c.Format}
			c.SetResult(v)
		})
	}
}

// disjoint sorts ranges and leaves out those that overlap one before them.
func disjoint(ranges []CellRange) []CellRange {
	sort.SliceStable(ranges, func(i, j int) bool { return ranges[i].Before(ranges[j]) })
	out := ranges[:0]
	// The ranges kept that reach the row of the next one, by column: no two
	// of them share one.
	var across []CellRange
	row := -1
	for _, r := range ranges {
		if r.Top != row {
			row = r.Top
			across = slices.DeleteFunc(across, func(o CellRange) bool { return o.Bottom < row })
		}
		i := sort.Search(len(across), func(i int) bool { return across[i].Right >= r.Left })
		if i < len(across) && across[i].Left <= r.Right {
			continue
		}
		across = slices.Insert(across, i, r)
		out = append(out, r)
	}
	return out
}
