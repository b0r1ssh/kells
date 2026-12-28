package model

import "iter"

// Table is a table of a document or of a slide: a grid of cells, row by row,
// some of which span others.
type Table struct {
	Cells [][]TableCell // by row, then column
	// ColumnWidths are the widths of the columns, in EMU; nil spreads the
	// table over the width of the text, its columns alike.
	ColumnWidths []int64
	// Merges are the merged ranges of cells, none overlapping another.
	Merges []CellRange
	// Style is the name of its style, one of the table styles of its file,
	// "" for none; Look, the parts of the style it shows.
	Style string
	Look  TableLook
	// HeaderRows are the rows at its top that repeat on each page it goes
	// on to, all of which its style formats as its header row.
	HeaderRows int
}

func (*Table) block() {}

// TableCell is a cell of a table: its paragraphs, and the fill and the
// borders it sets, the others left to the style of its table.
type TableCell struct {
	Paragraphs               []*Paragraph
	Fill                     Opt[CellFill]
	Top, Bottom, Left, Right Opt[Border]
}

// CellFill is what fills a cell of a table: nothing, as the zero value, or a
// color, from opaque, 0, to invisible, 1.
type CellFill struct {
	Filled       bool
	Color        Color
	Transparency float64
}

// FillOf returns the opaque fill of color c, not set when c is not.
func FillOf(c Opt[Color]) Opt[CellFill] { return CellFill{Filled: c.Set, Color: c.Value}.Opt() }

// Opt returns f as what a cell sets: not set without a color.
func (f CellFill) Opt() Opt[CellFill] { return Opt[CellFill]{Value: f, Set: f.Filled} }

// OfCell returns f as the fill of a cell, which takes one color: the first of
// a gradient, the foreground of a pattern; none for a picture.
func (f Filling) OfCell() CellFill {
	switch {
	case !f.HasFill || f.FillPicture != nil:
		return CellFill{}
	case f.Gradient != nil:
		f.FillTransparency = f.Gradient.Stops[0].Transparency
	}
	return CellFill{Filled: true, Color: f.Fill, Transparency: f.FillTransparency}
}

// Over returns what f shows over back, the fill behind it.
func (f CellFill) Over(back CellFill) CellFill {
	if !back.Filled {
		return f
	}
	if !f.Filled {
		return back
	}
	cover := 1 - f.Transparency
	total := cover + f.Transparency*(1-back.Transparency)
	if total <= 0 {
		return f
	}
	return CellFill{Filled: true, Color: Mix(f.Color, back.Color, cover/total), Transparency: Transparency(1 - total)}
}

// SetSides gives the cells of row from column first to last, which one cell
// read spans, the sides it sets, top, left, bottom and right: the left one
// goes to the first of them, the right one to the last. top tells the first
// row of a merged range, whose others have no line above them.
func (t *Table) SetSides(row, first, last int, sides [4]Opt[Border], top bool) {
	for c := first; c <= last; c++ {
		cell := &t.Cells[row][c]
		cell.Left, cell.Bottom, cell.Right = Opt[Border]{}, sides[BottomLine], Opt[Border]{}
		if c == first {
			cell.Left = sides[LeftLine]
		}
		if c == last {
			cell.Right = sides[RightLine]
		}
		if top {
			cell.Top = sides[TopLine]
		} else if row > 0 {
			t.Cells[row-1][c].Bottom = Opt[Border]{}
		}
	}
}

// along returns the cells of m along side, one of the lines of a part.
func (m CellRange) along(side int) CellRange {
	switch side {
	case TopLine:
		m.Bottom = m.Top
	case LeftLine:
		m.Right = m.Left
	case BottomLine:
		m.Top = m.Bottom
	case RightLine:
		m.Left = m.Right
	}
	return m
}

// cells yields the cells of m, row by row.
func (m CellRange) cells() iter.Seq2[int, int] {
	return func(yield func(row, col int) bool) {
		for r := m.Top; r <= m.Bottom; r++ {
			for c := m.Left; c <= m.Right; c++ {
				if !yield(r, c) {
					return
				}
			}
		}
	}
}

// SetSide gives the cells of t along side of m, one alone or a range of them,
// the border b there.
func (t *Table) SetSide(m CellRange, side int, b Opt[Border]) {
	for r, c := range m.along(side).cells() {
		*t.Cells[r][c].sides()[side] = b
	}
}

// Side returns the border of the cells of t along side of m, one alone or a
// merged range. Where they differ, as the cells across from them may each set
// theirs, it is not set, and alike is false.
func (t *Table) Side(m CellRange, side int) (b Opt[Border], alike bool) {
	m = m.along(side)
	b = *t.Cells[m.Top][m.Left].sides()[side]
	for r, c := range m.cells() {
		if *t.Cells[r][c].sides()[side] != b {
			return Opt[Border]{}, false
		}
	}
	return b, true
}

// SpreadMerges ends the reading of a format whose merged ranges have all their
// look on their first cell: it gives the borders of that one to the cells
// along the sides of its range, and no other look to those it covers.
func (t *Table) SpreadMerges() {
	for _, m := range t.Merges {
		first := t.Cells[m.Top][m.Left]
		for r, c := range m.cells() {
			t.Cells[r][c] = TableCell{Paragraphs: t.Cells[r][c].Paragraphs}
		}
		t.Cells[m.Top][m.Left].Fill = first.Fill
		for side, b := range first.sides() {
			t.SetSide(m, side, *b)
		}
	}
}

// Columns returns the number of columns of t.
func (t *Table) Columns() int {
	if len(t.Cells) == 0 {
		return 0
	}
	return len(t.Cells[0])
}

// Merge returns the merged range of t that holds the cell at row and col,
// and whether one does.
func (t *Table) Merge(row, col int) (CellRange, bool) {
	for _, m := range t.Merges {
		if m.Top <= row && row <= m.Bottom && m.Left <= col && col <= m.Right {
			return m, true
		}
	}
	return CellRange{}, false
}

// Span returns the cells of t the one at row and col shows as: the merged
// range that holds it, or itself alone.
func (t *Table) Span(row, col int) CellRange {
	if m, ok := t.Merge(row, col); ok {
		return m
	}
	return CellRange{Top: row, Left: col, Bottom: row, Right: col}
}
