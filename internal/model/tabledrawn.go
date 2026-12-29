package model

import (
	"slices"
	"sort"
)

// sheetParts are the parts of a table in the order Excel lays their formats
// over each other.
var sheetParts = [TableParts]TablePart{
	WholeTable, OddColumns, EvenColumns, OddRows, EvenRows, LastColumn, FirstColumn,
	HeaderRow, TotalRow, TopLeftCell, TopRightCell, BottomLeftCell, BottomRightCell,
}

// OnSheet returns what of f, the format of a part of a table, shows on a sheet:
// of the formats of the text, those the text of a cell has.
func (f PartFormat) OnSheet() PartFormat {
	var c CellFormat
	c.SetRun(f.Run)
	f.Paragraph, f.Run = ParagraphFormat{Align: f.Paragraph.Align}, c.Run()
	return f
}

// SheetLooks returns the looks the style of t gives its cells, by their places
// from its first one.
func (x TableIndex) SheetLooks(t *SheetTable) *TableLooks {
	l := &TableLooks{rows: t.Range.Bottom - t.Range.Top + 1, columns: t.Range.Right - t.Range.Left + 1}
	if s := x.Style(t.Style); s != nil {
		l.parts, l.look = x.Parts(s), t.Look
		l.laid, l.order = map[laidPlace]CellLook{}, &sheetParts
	}
	if l.look.HeaderRow {
		l.header = 1
	}
	return l
}

// Drawn returns wb for a format without table styles: a copy that shares all
// but the cells of its tables of a style, whose formats have what it gives them.
func (wb *Workbook) Drawn() *Workbook {
	styled := func(t *SheetTable) bool { return t.Style != "" }
	if !slices.ContainsFunc(wb.Sheets, func(sh *Sheet) bool { return slices.ContainsFunc(sh.Tables, styled) }) {
		return wb
	}
	c := *wb
	c.Sheets, c.Formats, c.formatIDs = slices.Clone(wb.Sheets), slices.Clip(wb.Formats), nil
	d := c.newTableDrawer()
	for i, sh := range c.Sheets {
		if slices.ContainsFunc(sh.Tables, styled) {
			drawn := *sh
			drawn.Rows = slices.Clone(sh.Rows)
			c.Sheets[i] = &drawn
			d.draw(&drawn, sh.Tables)
		}
	}
	return &c
}

// DrawTable gives the cells of t, a table of sh, a sheet of wb, the formats its
// style gives them.
func (wb *Workbook) DrawTable(sh *Sheet, t *SheetTable) {
	wb.newTableDrawer().draw(sh, []*SheetTable{t})
}

// DrawnAt returns the format the cell of sh, a sheet of wb, at row and col shows:
// its own, over what the style of its table gives it.
func (wb *Workbook) DrawnAt(sh *Sheet, row, col int) CellFormat {
	format, t := sh.FormatAt(row, col), sh.TableAt(row, col)
	if t == nil || t.Style == "" {
		return wb.Format(format)
	}
	l := wb.TableStyles.Index().SheetLooks(t)
	key := drawnFormat{table: l, at: l.laidPlace(row-t.Range.Top, col-t.Range.Left), format: format}
	for side := range key.lined {
		r, c := across(row, col, side)
		key.lined[side] = r >= 0 && c >= 0 && wb.lines(sh.FormatAt(r, c), (side+2)%4)
	}
	return wb.tableFormat(key)
}

// maxDrawn is the most cells the tables of a workbook get for their styles to
// show on, beside those of a value or a format: a table may have whole columns.
const maxDrawn = 1 << 20

// tableDrawer gives the cells of tables the formats of their styles.
type tableDrawer struct {
	wb      *Workbook
	styles  TableIndex
	left    int                    // how many more cells it may add
	formats map[drawnFormat]uint32 // those it gave
}

// drawnFormat is what the format of a cell of a table depends on: its own one,
// its place, and the sides whose line the cell across sets.
type drawnFormat struct {
	table  *TableLooks
	at     laidPlace
	format uint32
	lined  [4]bool
}

func (wb *Workbook) newTableDrawer() *tableDrawer {
	return &tableDrawer{wb: wb, styles: wb.TableStyles.Index(), left: maxDrawn, formats: map[drawnFormat]uint32{}}
}

// draw draws tables, of sh, in the order of the model. It changes the rows of
// sh, but not their cells: it gives them others.
func (d *tableDrawer) draw(sh *Sheet, tables []*SheetTable) {
	looks := make(map[*SheetTable]*TableLooks, len(tables))
	var bare []CellRange
	for _, t := range tables {
		if d.styles.Style(t.Style) != nil {
			looks[t] = d.styles.SheetLooks(t)
			bare = d.bare(bare, sh, t.Range, looks[t])
		}
	}
	sh.TouchCells(bare)

	tableAt := (&Sheet{Tables: tables}).TablesAcross()
	var above []Cell // of the row before, as they were
	for i := range sh.Rows {
		r := &sh.Rows[i]
		old := r.Cells
		var before, after *Row // the rows beside it, nil for one without entry
		if i > 0 && sh.Rows[i-1].Index == r.Index-1 {
			before = &sh.Rows[i-1]
		} else {
			above = nil
		}
		var below []Cell
		if i+1 < len(sh.Rows) && sh.Rows[i+1].Index == r.Index+1 {
			after = &sh.Rows[i+1]
			below = after.Cells
		}
		copied := false
		for j := range old {
			c := &old[j]
			t := tableAt(r.Index, c.Col)
			l := looks[t]
			if l == nil {
				continue
			}
			if !copied {
				r.Cells, copied = slices.Clone(old), true
			}
			key := drawnFormat{table: l, at: l.laidPlace(r.Index-t.Range.Top, c.Col-t.Range.Left), format: c.Format}
			above, below = from(above, c.Col), from(below, c.Col)
			key.lined = [4]bool{
				TopLine:    r.Index > 0 && d.wb.lines(sh.formatIn(before, above, c.Col), BottomLine),
				LeftLine:   c.Col > 0 && d.wb.lines(sh.formatIn(r, old[max(j-1, 0):], c.Col-1), RightLine),
				BottomLine: d.wb.lines(sh.formatIn(after, below, c.Col), TopLine),
				RightLine:  d.wb.lines(sh.formatIn(r, old[j+1:], c.Col+1), LeftLine),
			}
			r.Cells[j].Format = d.format(key)
		}
		above = old
	}
}

// bare adds to ranges the places of the table at, of looks l, that sh holds no
// cell of and that its style shows on.
func (d *tableDrawer) bare(ranges []CellRange, sh *Sheet, at CellRange, l *TableLooks) []CellRange {
	i := sort.Search(len(sh.Rows), func(i int) bool { return sh.Rows[i].Index >= at.Top })
	for row := at.Top; row <= at.Bottom; row++ {
		var cells []Cell
		if i < len(sh.Rows) && sh.Rows[i].Index == row {
			cells = from(sh.Rows[i].Cells, at.Left)
			i++
		}
		for col := at.Left; col <= at.Right; col++ {
			if len(cells) > 0 && cells[0].Col == col {
				cells = cells[1:]
				continue
			}
			if d.left == 0 {
				return ranges
			}
			d.left--
			if look := l.Cell(row-at.Top, col-at.Left); !look.Fill.Filled && look.Sides == ([4]Border{}) {
				continue
			}
			if n := len(ranges) - 1; n >= 0 && ranges[n].Top == row && ranges[n].Right == col-1 {
				ranges[n].Right++
				continue
			}
			ranges = append(ranges, CellRange{Top: row, Left: col, Bottom: row, Right: col})
		}
	}
	return ranges
}

// from returns cells from the first one at column col or after it.
func from(cells []Cell, col int) []Cell {
	if len(cells) == 0 || cells[0].Col >= col {
		return cells
	}
	if len(cells) > 1 && cells[1].Col >= col { // as they come one after the other
		return cells[1:]
	}
	return cells[sort.Search(len(cells), func(i int) bool { return cells[i].Col >= col }):]
}

// formatIn returns the format at column col of the row r of sh, nil for one
// without entry, whose cells from there on are cells: see FormatAt.
func (sh *Sheet) formatIn(r *Row, cells []Cell, col int) uint32 {
	if len(cells) > 0 && cells[0].Col == col {
		return cells[0].Format
	}
	return sh.Inherited(r, col)
}

// lines reports whether the format id of wb sets the line of its side side.
func (wb *Workbook) lines(id uint32, side int) bool {
	return id != 0 && wb.Formats[id-1].sides()[side].Style != NoBorder
}

// format returns the format of the cells of key.
func (d *tableDrawer) format(key drawnFormat) uint32 {
	id, ok := d.formats[key]
	if !ok {
		id = d.wb.FormatID(d.wb.tableFormat(key))
		d.formats[key] = id
	}
	return id
}

// tableFormat returns the format the cells of key show.
func (wb *Workbook) tableFormat(key drawnFormat) CellFormat {
	f, look := wb.Format(key.format), key.table.laidLook(key.at)
	if !f.Fill.Set && look.Fill.Filled {
		f.Fill = Some(look.Fill.Color)
	}
	for side, b := range f.sides() {
		if b.Style == NoBorder && !key.lined[side] {
			*b = look.Sides[side]
		}
	}
	f.SetRun(look.Run.Overlay(f.Run()))
	f.Align = over(look.Paragraph.Align, f.Align)
	return f
}

// sides returns the lines of f in the order of those of the part of a table.
func (f *CellFormat) sides() [4]*Border { return [4]*Border{&f.Top, &f.Left, &f.Bottom, &f.Right} }
