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
}

func (*Table) block() {}

// TableCell is a cell of a table: its paragraphs, its fill and its
// borders.
type TableCell struct {
	Paragraphs               []*Paragraph
	Fill                     Opt[Color]
	Top, Bottom, Left, Right Border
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

// Paragraphs calls fn on each paragraph of d, in order: those of the body,
// then those of the headers and footers, each with those of the cells of
// its tables, row by row.
func (d *Document) Paragraphs(fn func(p *Paragraph)) {
	BlockParagraphs(d.Body, fn)
	d.HeadersFooters(func(_ HeaderKind, _ bool, hf *HeaderFooter) { BlockParagraphs(hf.Body, fn) })
}

// HeadersFooters calls fn on each header and footer of d: the headers,
// then the footers, of all pages, of the first page, then of the even
// pages.
func (d *Document) HeadersFooters(fn func(kind HeaderKind, footer bool, hf *HeaderFooter)) {
	for i, hfs := range [2][HeaderKinds]*HeaderFooter{d.Headers, d.Footers} {
		for kind, hf := range hfs {
			if hf != nil {
				fn(HeaderKind(kind), i == 1, hf)
			}
		}
	}
}

// BlockParagraphs calls fn on each paragraph of blocks, in order, with
// those of the cells of its tables, row by row.
func BlockParagraphs(blocks []Block, fn func(p *Paragraph)) {
	for _, b := range blocks {
		switch b := b.(type) {
		case *Paragraph:
			fn(b)
		case *Table:
			for _, row := range b.Cells {
				for _, c := range row {
					for _, p := range c.Paragraphs {
						fn(p)
					}
				}
			}
		}
	}
}

// Drawings calls fn on each drawing of the paragraphs of the body of d, in
// order.
func (d *Document) Drawings(fn func(sh *Shape)) { Drawings(d.Body, fn) }

// Drawings calls fn on each drawing of the paragraphs of blocks, in order.
func Drawings(blocks []Block, fn func(sh *Shape)) {
	BlockParagraphs(blocks, func(p *Paragraph) {
		for _, r := range p.Runs {
			if r.Shape != nil {
				fn(r.Shape)
			}
		}
	})
}
