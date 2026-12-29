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
	// Drawings are the pictures and the shapes of the sheet, placed by
	// their cells, from back to front.
	Drawings []*Shape
	// Tables are its tables, in the same order as its merged ranges, none
	// overlapping another.
	Tables []*SheetTable
	// Original is what its file keeps, nil for none: see [Original].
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
	j := sort.Search(len(cells), func(j int) bool { return cells[j].Col >= col })
	if j == len(cells) || cells[j].Col != col {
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

// Touch returns the cell of sh at row and col, adding a cell of NoValue, of
// the format it has there, when it has none.
func (sh *Sheet) Touch(row, col int) *Cell {
	if c := sh.Cell(row, col); c != nil {
		return c
	}
	sh.SetCell(row, Cell{Col: col, Format: sh.FormatAt(row, col)})
	return sh.Cell(row, col)
}

// TouchCells adds a cell, as Touch does, to each place of ranges that has
// none.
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
	itself := func(r CellRange) CellRange { return r }
	sh.Merges, sh.Arrays = disjoint(sh.Merges, itself), disjoint(sh.Arrays, itself)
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

// disjoint sorts items by their places, which at gives, and leaves out those
// that overlap one before them.
func disjoint[T any](items []T, at func(T) CellRange) []T {
	sort.SliceStable(items, func(i, j int) bool { return at(items[i]).Before(at(items[j])) })
	out := items[:0]
	// The ranges kept that reach the row of the next one, by column: no two
	// of them share one.
	var across []CellRange
	row := -1
	for _, item := range items {
		r := at(item)
		if r.Top != row {
			row = r.Top
			across = slices.DeleteFunc(across, func(o CellRange) bool { return o.Bottom < row })
		}
		i := sort.Search(len(across), func(i int) bool { return across[i].Right >= r.Left })
		if i < len(across) && across[i].Left <= r.Right {
			continue
		}
		across = slices.Insert(across, i, r)
		out = append(out, item)
	}
	return out
}

// ColumnWidth returns the width of column col, from 0, in EMU: def for one
// of no width of its own, 0 for a hidden one.
func (sh *Sheet) ColumnWidth(col int, def int64) int64 {
	if i, ok := slices.BinarySearchFunc(sh.Columns, col, func(c Column, col int) int { return c.Index - col }); ok {
		return sh.Columns[i].size(def)
	}
	return def
}

// RowHeight returns the height of row, from 0, in EMU: def for one of no
// height of its own, 0 for a hidden one.
func (sh *Sheet) RowHeight(row int, def int64) int64 {
	if i, ok := slices.BinarySearchFunc(sh.Rows, row, func(r Row, row int) int { return r.Index - row }); ok {
		return sh.Rows[i].size(def)
	}
	return def
}

// size returns the width of c: def for one of no width of its own, 0 for
// a hidden one.
func (c Column) size(def int64) int64 {
	switch {
	case c.Hidden:
		return 0
	case c.Width > 0:
		return c.Width
	}
	return def
}

// size returns the height of r: def for one of no height of its own, 0
// for a hidden one.
func (r Row) size(def int64) int64 {
	switch {
	case r.Hidden:
		return 0
	case r.Height > 0:
		return r.Height
	}
	return def
}

// SettleSizes ends the reading of the sizes of sh. Of width, which its file
// gives the columns that state none, 0 for that of Excel, it gives those that
// hold cells or drawings, as the model keeps no width for a whole sheet,
// adding as many as budget at most. The drawings then take the frames their
// cells give them.
func (sh *Sheet) SettleSizes(width int64, budget *int) {
	if width > 0 {
		sh.spreadWidth(width, budget)
	}
	for _, s := range sh.Drawings {
		s.SetFrame(sh.FrameOf(s))
	}
}

func (sh *Sheet) spreadWidth(width int64, budget *int) {
	used := 0
	for _, r := range sh.Rows {
		if n := len(r.Cells); n > 0 {
			used = max(used, r.Cells[n-1].Col+1)
		}
	}
	for _, m := range sh.Merges {
		used = max(used, m.Right+1)
	}
	for _, s := range sh.Drawings {
		used = max(used, s.Cells.To.Col+1)
	}
	columns, next := make([]Column, 0, max(used, len(sh.Columns))), 0
	spread := func(to int) { // up to the column to, which state nothing
		for ; next < min(to, used) && *budget > 0; next++ {
			*budget--
			columns = append(columns, Column{Index: next, Width: width})
		}
	}
	for _, c := range sh.Columns {
		spread(c.Index)
		if c.Width == 0 {
			c.Width = width
		}
		columns, next = append(columns, c), c.Index+1
	}
	spread(used)
	sh.Columns = columns
}

// Place returns where p is from the top left corner of the sheet, in EMU,
// the columns and rows of no size of their own being defWidth wide and
// defHeight high.
func (sh *Sheet) Place(p CellPoint, defWidth, defHeight int64) (x, y int64) {
	x, y = int64(p.Col)*defWidth+p.X, int64(p.Row)*defHeight+p.Y
	for _, c := range sh.Columns {
		if c.Index >= p.Col {
			break
		}
		x += c.size(defWidth) - defWidth
	}
	for _, r := range sh.Rows {
		if r.Index >= p.Row {
			break
		}
		y += r.size(defHeight) - defHeight
	}
	return x, y
}

// PointAt returns the point of the sheet at x, y from its top left corner,
// in EMU, as Place places points: before its first cell by a negative offset
// into it, as the frame of a turned drawing may start.
func (sh *Sheet) PointAt(x, y, defWidth, defHeight int64) CellPoint {
	p := CellPoint{X: x, Y: y}
	if x > 0 {
		p.Col, p.X = locate(x, defWidth, len(sh.Columns), func(i int) (int, int64) {
			return sh.Columns[i].Index, sh.Columns[i].size(defWidth)
		})
	}
	if y > 0 {
		p.Row, p.Y = locate(y, defHeight, len(sh.Rows), func(i int) (int, int64) {
			return sh.Rows[i].Index, sh.Rows[i].size(defHeight)
		})
	}
	return p
}

// FrameOf returns the frame of the drawing s of sh, from the top left corner
// of the sheet, as its cells place it: between them, or from its first cell
// at its own size when it keeps its size.
func (sh *Sheet) FrameOf(s *Shape) Rect {
	c := s.Cells
	x0, y0 := sh.Place(c.From, ExcelColumnWidth, ExcelRowHeight)
	x1, y1 := sh.Place(c.To, ExcelColumnWidth, ExcelRowHeight)
	if c.Move == MoveOnly {
		x1, y1 = x0+s.Frame.Width, y0+s.Frame.Height
	}
	return Rect{X: x0, Y: y0, Width: max(x1-x0, 0), Height: max(y1-y0, 0)}
}

// CornersOf returns the points of the sheet at the corners of the frame f,
// its top left one and its bottom right one, as FrameOf places a drawing.
func (sh *Sheet) CornersOf(f Rect) (from, to CellPoint) {
	return sh.PointAt(f.X, f.Y, ExcelColumnWidth, ExcelRowHeight), sh.PointAt(f.X+f.Width, f.Y+f.Height, ExcelColumnWidth, ExcelRowHeight)
}

// locate returns the column or the row at d along the sheet, and the
// offset of d into it: n of them have a size of their own, entry gives
// their index, in order, and that size; the others are def.
func locate(d, def int64, n int, entry func(i int) (int, int64)) (int, int64) {
	next := 0 // the first not passed
	for i := range n {
		at, size := entry(i)
		if run := int64(at-next) * def; d < run {
			return next + int(d/def), d % def
		} else {
			d -= run
		}
		if d < size {
			return at, d
		}
		d -= size
		next = at + 1
	}
	if def <= 0 {
		return next, d
	}
	return next + int(d/def), d % def
}
