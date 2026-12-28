package model

// Table is a table of a document: a grid of cells, row by row, some of
// which span others.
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
	Fill                     Opt[Color]
	NoFill                   bool // no fill, whatever the style gives
	Top, Bottom, Left, Right Opt[Border]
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
