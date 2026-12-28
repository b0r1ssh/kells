package model

import (
	"cmp"
	"slices"
	"strings"
)

// TablePart is a part of a table that a table style formats.
type TablePart int

// The parts of a table, in the order their formats go over each other: a
// cell takes those of all the parts it is in, the last ones over the
// others.
const (
	WholeTable TablePart = iota
	OddRows              // the first band of rows, the third...
	EvenRows
	OddColumns
	EvenColumns
	FirstColumn
	LastColumn
	HeaderRow
	TotalRow
	TopLeftCell
	TopRightCell
	BottomLeftCell
	BottomRightCell
	TableParts // their number
)

// TableLook tells the parts of its style a table shows, beside the whole
// table. The corners show with both the row and the column they are in.
type TableLook struct {
	HeaderRow, TotalRow, FirstColumn, LastColumn bool
	// BandedRows and BandedColumns show the bands of rows and of columns:
	// of those but the header and total rows, or the first and last
	// columns, when these show.
	BandedRows, BandedColumns bool
}

// The lines of a part of a table: its sides, then the lines between its
// rows and between its columns.
const (
	TopLine = iota
	LeftLine
	BottomLine
	RightLine
	RowLine
	ColumnLine
	PartLines // their number
)

// PartFormat is the format a table style gives a part of its tables. What
// it does not set is left to the parts before it.
type PartFormat struct {
	Fill      Opt[CellFill]
	Lines     [PartLines]Opt[Border]
	Paragraph ParagraphFormat
	Run       RunFormat
	// Band is how many rows, or columns, each band of a banded part has,
	// 0 for those of the style it is based on, or for one.
	Band int
}

// Overlay returns f with what top sets in place of what f sets.
func (f PartFormat) Overlay(top PartFormat) PartFormat {
	f.Fill = over(f.Fill, top.Fill)
	for i, l := range top.Lines {
		f.Lines[i] = over(f.Lines[i], l)
	}
	f.Paragraph, f.Run = f.Paragraph.Overlay(top.Paragraph), f.Run.Overlay(top.Run)
	if top.Band > 0 {
		f.Band = top.Band
	}
	return f
}

// TableStyle is a named look of tables: a format for each of their parts.
type TableStyle struct {
	Name    string
	BasedOn string // the style it inherits from, "" for none
	Parts   [TableParts]PartFormat
}

// TableStyles are the table styles of a file.
type TableStyles []*TableStyle

// TableIndex finds the table styles of a file by their names, whatever the
// case, and gives the cells of its tables their looks.
type TableIndex struct {
	styles map[string]*TableStyle
	// resolved are the formats of the parts of the styles used, over those
	// of the styles they are based on.
	resolved map[*TableStyle]*[TableParts]PartFormat
}

// Index returns the index of ts, the first of those of the same name.
func (ts TableStyles) Index() TableIndex {
	x := TableIndex{styles: make(map[string]*TableStyle, len(ts)), resolved: map[*TableStyle]*[TableParts]PartFormat{}}
	for _, s := range ts {
		if key := strings.ToLower(s.Name); key != "" && x.styles[key] == nil {
			x.styles[key] = s
		}
	}
	return x
}

// Style returns the style called name, nil when there is none.
func (x TableIndex) Style(name string) *TableStyle { return x.styles[strings.ToLower(name)] }

// Parts returns the formats of the parts of s, over those of the styles it
// is based on.
func (x TableIndex) Parts(s *TableStyle) *[TableParts]PartFormat {
	if parts := x.resolved[s]; parts != nil {
		return parts
	}
	parts := s.Parts
	base := x.Style(s.BasedOn)
	for n := 0; base != nil && n < maxBasedOn; n++ {
		for i, f := range base.Parts {
			parts[i] = f.Overlay(parts[i])
		}
		base = x.Style(base.BasedOn)
	}
	x.resolved[s] = &parts
	return &parts
}

// CellLook is how a table shows a cell: its fill, its sides, top, left,
// bottom and right, and the formats of its text, which the styles of its
// paragraphs and runs go over. A cell another covers has but its lines.
type CellLook struct {
	Fill      CellFill
	Sides     [4]Border
	Paragraph ParagraphFormat
	Run       RunFormat
}

// TableLooks gives the looks of the cells of a table, those its style gives
// them.
type TableLooks struct {
	t      *Table
	parts  *[TableParts]PartFormat // nil without a style
	look   TableLook
	header int                    // the rows of the header that shows
	merges []int32                // the merged range of each cell, from 1, row by row, 0 for none; nil to look for it
	cells  map[cellPlace]CellLook // the looks worked out
}

// cellPlace tells the parts of a table a cell is in: for each, inPart, and
// atSide shifted by the lines of the sides of the part it is at.
type cellPlace [TableParts]uint8

const (
	inPart uint8 = 1 << iota
	atSide
)

// Looks returns the looks the style of t gives its cells.
func (x TableIndex) Looks(t *Table) *TableLooks {
	l := x.looksOf(t)
	l.indexMerges()
	return l
}

// Look returns the look the style of t gives its cell at row and col, from 0,
// as Looks, for that cell alone.
func (x TableIndex) Look(t *Table, row, col int) CellLook { return x.looksOf(t).Cell(row, col) }

func (x TableIndex) looksOf(t *Table) *TableLooks {
	l := &TableLooks{t: t}
	if s := x.Style(t.Style); s != nil {
		l.parts, l.look, l.cells = x.Parts(s), t.Look, map[cellPlace]CellLook{}
	}
	if l.look.HeaderRow {
		l.header = min(max(t.HeaderRows, 1), len(t.Cells))
	}
	return l
}

// indexMerges finds the merged range of each cell at once, for all of them
// to be asked for.
func (l *TableLooks) indexMerges() {
	if len(l.t.Merges) == 0 {
		return
	}
	columns := l.t.Columns()
	l.merges = make([]int32, len(l.t.Cells)*columns)
	left := len(l.merges) // the cells the ranges may still take, which do not overlap
	for i, m := range l.t.Merges {
		if left -= (m.Bottom - m.Top + 1) * (m.Right - m.Left + 1); left < 0 {
			break
		}
		for r, c := range m.cells() {
			l.merges[r*columns+c] = int32(i + 1)
		}
	}
}

// Cell returns the look of the cell at row and col, from 0. A merged cell
// is in the parts its first cell is in, and in the last column when it ends
// there; no line goes through it.
func (l *TableLooks) Cell(row, col int) CellLook {
	if l.parts == nil {
		return CellLook{}
	}
	m := l.Span(row, col)
	at := l.place(row, m.Left, m.Right)
	look, ok := l.cells[at]
	if !ok {
		look = l.lookAt(at)
		l.cells[at] = look
	}
	return look.In(m, row, col)
}

// In returns the part of look, that of the cells m, one alone or a merged
// range, that the one at row and col of them has: all but the lines inside
// the range for the first, only its lines for the others.
func (look CellLook) In(m CellRange, row, col int) CellLook {
	if row != m.Top || col != m.Left {
		look = CellLook{Sides: look.Sides}
	}
	for side, inside := range [4]bool{row > m.Top, col > m.Left, row < m.Bottom, col < m.Right} {
		if inside {
			look.Sides[side] = Border{}
		}
	}
	return look
}

// Shown returns the looks a slide shows the cells of the table with: those
// its style gives them, what they set themselves, and along each of their
// sides the one line that shows there.
func (l *TableLooks) Shown() func(row, col int) CellLook {
	borders := l.newBorders()
	for r, row := range l.t.Cells {
		for c := range row {
			borders.keep(r, c, row[c].Show(l.Cell(r, c)))
		}
	}
	return func(row, col int) CellLook {
		shown := l.t.Cells[row][col].Show(l.Cell(row, col))
		for side := range shown.Sides {
			shown.Sides[side] = borders.line(row, col, side)
		}
		return shown
	}
}

// tableBorders are the borders of the cells of a table, row by row.
type tableBorders struct {
	l     *TableLooks
	cells [][4]Border
}

func (l *TableLooks) newBorders() tableBorders {
	return tableBorders{l, make([][4]Border, len(l.t.Cells)*l.t.Columns())}
}

// keep takes the borders of look for those of the cell at row and col.
func (b tableBorders) keep(row, col int, look CellLook) {
	b.cells[row*b.l.t.Columns()+col] = look.Sides
}

// line returns the one line that slides show along side of the cell at row and
// col: the wider of its border there and of that of the cell across it, one
// line before two of the same width, or else that of the cell that comes last,
// row by row.
func (b tableBorders) line(row, col, side int) Border {
	columns := b.l.t.Columns()
	own := b.cells[row*columns+col][side]
	r, c := across(row, col, side)
	if !b.l.t.has(r, c) {
		return own
	}
	other := b.cells[r*columns+c][(side+2)%4]
	if own == other {
		return own
	}
	x, y := own.weight(), other.weight()
	if x > y || x == y && b.l.Span(r, c).Before(b.l.Span(row, col)) {
		return own
	}
	return other
}

// across returns the place of the cell across side of the one at row and col.
func across(row, col, side int) (int, int) {
	switch side {
	case TopLine:
		row--
	case LeftLine:
		col--
	case BottomLine:
		row++
	case RightLine:
		col++
	}
	return row, col
}

// has reports whether t has a cell at row and col.
func (t *Table) has(row, col int) bool {
	return row >= 0 && row < len(t.Cells) && col >= 0 && col < t.Columns()
}

// weight orders the borders of two cells by which shows between them, none
// before none.
func (b Border) weight() int {
	return [...]int{NoBorder: 0, BorderThin: 1, BorderDashed: 1, BorderDotted: 1, BorderDouble: 2, BorderMedium: 3, BorderThick: 4}[b.Style]
}

// Span is that of the table, for all its cells to be asked for.
func (l *TableLooks) Span(row, col int) CellRange {
	if l.merges == nil {
		return l.t.Span(row, col)
	}
	if i := l.merges[row*l.t.Columns()+col]; i > 0 {
		return l.t.Merges[i-1]
	}
	return CellRange{Top: row, Left: col, Bottom: row, Right: col}
}

// lookAt returns the look of the cells at the place at.
func (l *TableLooks) lookAt(at cellPlace) CellLook {
	var look CellLook
	for part, bits := range at {
		if bits == 0 {
			continue
		}
		f := &l.parts[part]
		if f.Fill.Set {
			look.Fill = f.Fill.Value
		}
		for side := range look.Sides {
			line := f.Lines[side]
			if bits&(atSide<<side) == 0 {
				line = f.Lines[RowLine+side%2] // between two rows, or two columns
			}
			if line.Set {
				look.Sides[side] = line.Value
			}
		}
		look.Paragraph, look.Run = look.Paragraph.Overlay(f.Paragraph), look.Run.Overlay(f.Run)
	}
	return look
}

// place returns the place of a cell of row row that takes the columns from
// first to last.
func (l *TableLooks) place(row, first, last int) cellPlace {
	var at cellPlace
	// in puts the cell in part, the rows from top to bottom of the columns
	// from left to right.
	in := func(part TablePart, top, left, bottom, right int) {
		at[part] = inPart
		for side, on := range [4]bool{row == top, first <= left, row == bottom, last >= right} {
			if on {
				at[part] |= atSide << side
			}
		}
	}
	endRow, endCol := len(l.t.Cells)-1, l.t.Columns()-1
	in(WholeTable, 0, 0, endRow, endCol)
	header := row < l.header
	total := l.look.TotalRow && row == endRow && !header
	start := l.look.FirstColumn && first == 0
	end := l.look.LastColumn && last == endCol && !start
	if l.look.BandedRows && !header && !total {
		bottom := endRow
		if l.look.TotalRow {
			bottom--
		}
		part, from, to := l.band(OddRows, row-l.header)
		in(part, l.header+from, 0, min(l.header+to, bottom), endCol)
	}
	if l.look.BandedColumns && !start && !end {
		left, right := 0, endCol
		if l.look.FirstColumn {
			left++
		}
		if l.look.LastColumn {
			right--
		}
		part, from, to := l.band(OddColumns, first-left)
		in(part, 0, left+from, endRow, min(left+to, right))
	}
	switch {
	case start:
		in(FirstColumn, 0, 0, endRow, 0)
	case end:
		in(LastColumn, 0, endCol, endRow, endCol)
	}
	switch {
	case header:
		in(HeaderRow, 0, 0, l.header-1, endCol)
	case total:
		in(TotalRow, endRow, 0, endRow, endCol)
	}
	switch {
	case header && row == 0 && start:
		in(TopLeftCell, 0, 0, 0, 0)
	case header && row == 0 && end:
		in(TopRightCell, 0, endCol, 0, endCol)
	case total && start:
		in(BottomLeftCell, endRow, 0, endRow, 0)
	case total && end:
		in(BottomRightCell, endRow, endCol, endRow, endCol)
	}
	return at
}

// band returns the banded part, odd or the even one after it, that holds
// the row or the column i of those banded, and the first and the last ones
// of its band.
func (l *TableLooks) band(odd TablePart, i int) (part TablePart, first, last int) {
	a, b := max(l.parts[odd].Band, 1), max(l.parts[odd+1].Band, 1)
	first = i / (a + b) * (a + b)
	if i-first < a {
		return odd, first, first + a - 1
	}
	return odd + 1, first + a, first + a + b - 1
}

// Show returns look, that the style of its table gives c, with what c sets
// itself.
func (c *TableCell) Show(look CellLook) CellLook {
	if c.Fill.Set {
		look.Fill = c.Fill.Value
	}
	for i, side := range c.sides() {
		if side.Set {
			look.Sides[i] = side.Value
		}
	}
	return look
}

// fit sets in c, where it sets none itself, the fill and the sides that want
// shows and have does not: over have, c shows as it does over want.
func (c *TableCell) fit(want, have CellLook) {
	if !c.Fill.Set && want.Fill != have.Fill {
		c.Fill = Some(want.Fill)
	}
	for i, side := range c.sides() {
		if !side.Set && want.Sides[i] != have.Sides[i] {
			*side = Some(want.Sides[i])
		}
	}
}

// Outline gives c the border b at the sides it sets none.
func (c *TableCell) Outline(b Border) {
	for _, side := range c.sides() {
		if !side.Set {
			*side = Some(b)
		}
	}
}

// sides returns the borders of c in the order of the lines of a part.
func (c *TableCell) sides() [4]*Opt[Border] {
	return [4]*Opt[Border]{&c.Top, &c.Left, &c.Bottom, &c.Right}
}

// bare returns c, a cell of a table without style, without what it sets to
// none, which it has not all the same.
func (c TableCell) bare() TableCell {
	return TableCell{Paragraphs: c.Paragraphs, Fill: c.Fill.Value.Opt(),
		Top: c.Top.Value.Opt(), Bottom: c.Bottom.Value.Opt(), Left: c.Left.Value.Opt(), Right: c.Right.Value.Opt()}
}

// Settle ends the reading of t, whose cells have what they set: it leaves t
// without a style that x has not, and gives its cells own, the fill and the
// lines t sets for all of them. These go over those its style gives the
// whole table, under those it gives the other parts and those the cells
// set.
func (x TableIndex) Settle(t *Table, own PartFormat) {
	if x.Style(t.Style) == nil {
		t.Style, t.Look = "", TableLook{}
	}
	styled := x.Looks(t)
	whole, parts := *styled, [TableParts]PartFormat{}
	if styled.parts != nil {
		parts = *styled.parts
	}
	parts[WholeTable] = parts[WholeTable].Overlay(own)
	whole.parts, whole.cells = &parts, map[cellPlace]CellLook{}
	for r := range t.Cells {
		for c := range t.Cells[r] {
			cell := &t.Cells[r][c]
			cell.fit(whole.Cell(r, c), styled.Cell(r, c))
			if t.Style == "" {
				*cell = cell.bare()
			}
		}
	}
}

// SettleDrawn is Settle for a table whose cells have all that they show, the
// look of its style included, as doc and ppt files keep them for the programs
// that have no table styles: it leaves to the style what it gives them alike.
func (x TableIndex) SettleDrawn(t *Table) {
	if x.Style(t.Style) == nil {
		t.Style, t.Look = "", TableLook{}
	}
	looks := x.Looks(t)
	for r := range t.Cells {
		for c := range t.Cells[r] {
			cell, look := &t.Cells[r][c], looks.Cell(r, c)
			cell.Fill = minus(Some(cell.Fill.Value), Some(look.Fill))
			for i, side := range cell.sides() {
				*side = minus(Some(side.Value), Some(look.Sides[i]))
			}
		}
	}
}

// Drawn returns d for a format without table styles: a copy that shares all
// but its tables of a style, which cells, paragraphs and runs that set
// themselves what the style gives them stand for.
func (d *Document) Drawn() *Document {
	if len(d.TableStyles) == 0 {
		return d
	}
	tables := d.TableStyles.Index()
	formats := styleFormats{index: d.IndexStyles(), formats: map[StyleKey]styleFormat{}}
	drawn := func(blocks []Block) []Block {
		blocks = slices.Clone(blocks)
		for i, b := range blocks {
			if t, ok := b.(*Table); ok && t.Style != "" {
				looks := tables.Looks(t)
				t = t.withCells(func(row, col int, c *TableCell) {
					look := looks.Cell(row, col)
					c.fit(look, CellLook{})
					*c = c.bare()
					c.copyText(look.Paragraph != (ParagraphFormat{}))
					for _, p := range c.Paragraphs {
						formats.under(p, look)
					}
				})
				t.Style, t.Look = "", TableLook{}
				blocks[i] = t
			}
		}
		return blocks
	}
	c := *d
	c.Body = drawn(d.Body)
	for _, hfs := range []*[HeaderKinds]*HeaderFooter{&c.Headers, &c.Footers} {
		for kind, hf := range hfs {
			if hf != nil {
				hfs[kind] = &HeaderFooter{Body: drawn(hf.Body)}
			}
		}
	}
	return &c
}

// Fit returns t, a table of p, for a program that gives its cells the looks
// of have where they should have those of want: a copy that shares all but
// its cells, which show over have as they do over want. They set, as do their
// paragraphs and runs, what have does not give them, and no more what they
// set for want alone, which gives them another. Two cells both set the line
// that shows between them, all along the side of a merged range.
func (p *Presentation) Fit(t *Table, want, have func(row, col int) CellLook) *Table {
	l := &TableLooks{t: t}
	l.indexMerges()
	text := p.TableText()
	wanted, had, shown := l.newBorders(), l.newBorders(), l.newBorders()
	fitted := t.withCells(func(row, col int, c *TableCell) {
		want, have := want(row, col), have(row, col)
		wanted.keep(row, col, want)
		had.keep(row, col, have)
		shown.keep(row, col, c.Show(want))
		if want.Fill != have.Fill {
			if !c.Fill.Set {
				c.Fill = Some(want.Fill)
			} else if c.Fill.Value == have.Fill {
				c.Fill = Opt[CellFill]{}
			}
		}
		if want.Paragraph != have.Paragraph || want.Run != have.Run {
			want.Paragraph, want.Run = text.Paragraph.Overlay(want.Paragraph), text.Run.Overlay(want.Run)
			have.Paragraph, have.Run = text.Paragraph.Overlay(have.Paragraph), text.Run.Overlay(have.Run)
			c.fitText(want, have)
		}
	})
	set := func(row, col, side int) bool {
		if t.Cells[row][col].sides()[side].Set {
			return true
		}
		r, c := across(row, col, side)
		return t.has(r, c) && t.Cells[r][c].sides()[(side+2)%4].Set
	}
	for r := range t.Cells {
		for c := range t.Cells[r] {
			m := l.Span(r, c)
			if r != m.Top || c != m.Left {
				continue // covered by another
			}
			for side := range 4 {
				sets, along := false, m.along(side)
				for r, c := range along.cells() {
					line := had.line(r, c, side)
					sets = sets || shown.line(r, c, side) != line || set(r, c, side) && wanted.line(r, c, side) == line
				}
				for r, c := range along.cells() {
					b := Opt[Border]{}
					if sets {
						b = Some(shown.line(r, c, side))
					}
					*fitted.Cells[r][c].sides()[side] = b
				}
			}
		}
	}
	return fitted
}

// fitText gives c copies of its paragraphs that show over the formats of have
// as they do over those of want.
func (c *TableCell) fitText(want, have CellLook) {
	lacks := CellLook{Paragraph: want.Paragraph.Minus(have.Paragraph), Run: want.Run.Unlike(have.Run)}
	gives := CellLook{Paragraph: have.Paragraph.Minus(want.Paragraph), Run: have.Run.Unlike(want.Run)}
	if lacks == (CellLook{}) && gives == (CellLook{}) {
		return
	}
	c.copyText(lacks.Paragraph != (ParagraphFormat{}))
	for _, p := range c.Paragraphs {
		p.Format = lacks.besideList(p).Overlay(p.Format).Minus(gives.Paragraph)
		for i := range p.Runs {
			if r := &p.Runs[i]; r.Shape == nil {
				r.Format = lacks.Run.Overlay(r.Format).Minus(gives.Run)
			}
		}
	}
}

// withCells returns a copy of t that shares all but its cells, which fn
// changes.
func (t *Table) withCells(fn func(row, col int, c *TableCell)) *Table {
	c := *t
	c.Cells = make([][]TableCell, len(t.Cells))
	for r := range t.Cells {
		c.Cells[r] = slices.Clone(t.Cells[r])
		for i := range c.Cells[r] {
			fn(r, i, &c.Cells[r][i])
		}
	}
	return &c
}

// copyText gives c copies of its paragraphs, for their formats and those of
// their runs to change: when it has none, the empty one a cell holds, if blank.
func (c *TableCell) copyText(blank bool) {
	if len(c.Paragraphs) == 0 {
		if blank {
			c.Paragraphs = []*Paragraph{{}}
		}
		return
	}
	ps := make([]*Paragraph, len(c.Paragraphs))
	for i, p := range c.Paragraphs {
		cp := *p
		cp.Runs = slices.Clone(p.Runs)
		ps[i] = &cp
	}
	c.Paragraphs = ps
}

// besideList returns the format of look for p: without its indents for the
// item of a list, whose own go over them.
func (look CellLook) besideList(p *Paragraph) ParagraphFormat {
	if p.List != nil {
		look.Paragraph.IndentLeft, look.Paragraph.FirstLine = Opt[int64]{}, Opt[int64]{}
	}
	return look.Paragraph
}

// styleFormats gives the formats the styles of a document set, those of the
// styles they are based on included, each worked out once.
type styleFormats struct {
	index   StyleIndex
	formats map[StyleKey]styleFormat
}

type styleFormat struct {
	paragraph ParagraphFormat
	run       RunFormat
}

func (sf styleFormats) of(kind StyleKind, name string) styleFormat {
	key := StyleKey{kind, name}
	f, ok := sf.formats[key]
	if !ok {
		for range maxBasedOn {
			s := sf.index[StyleKey{kind, name}]
			if s == nil {
				break
			}
			f.paragraph, f.run = s.Paragraph.Overlay(f.paragraph), s.Run.Overlay(f.run)
			name = s.BasedOn
		}
		sf.formats[key] = f
	}
	return f
}

// under sets in p, a paragraph of a cell of look look, what the look gives it:
// all that neither its style nor those of its runs set.
func (sf styleFormats) under(p *Paragraph, look CellLook) {
	style := sf.of(ParagraphStyle, cmp.Or(p.Style, NormalStyle))
	p.Format = look.besideList(p).Under(style.paragraph).Overlay(p.Format)
	for i := range p.Runs {
		if r := &p.Runs[i]; r.Shape == nil {
			r.Format = look.Run.Under(style.run.Overlay(sf.of(CharacterStyle, r.Style).run)).Overlay(r.Format)
		}
	}
}

// gridTables are the styles Grid Table 4 of Word, with the colors it writes
// for them, in black and in the accent colors of the theme of Office 2013 to
// 2022, which kells gives its presentations.
var gridTables = [...]struct {
	name                 string
	header, lines, bands Color
}{
	{"Grid Table 4", 0x000000, 0x666666, 0xCCCCCC},
	{"Grid Table 4 Accent 1", 0x4472C4, 0x8EAADB, 0xD9E2F3},
	{"Grid Table 4 Accent 2", 0xED7D31, 0xF4B083, 0xFBE4D5},
	{"Grid Table 4 Accent 3", 0xA5A5A5, 0xC9C9C9, 0xEDEDED},
	{"Grid Table 4 Accent 4", 0xFFC000, 0xFFD966, 0xFFF2CC},
	{"Grid Table 4 Accent 5", 0x5B9BD5, 0x9CC2E5, 0xDEEAF6},
	{"Grid Table 4 Accent 6", 0x70AD47, 0xA8D08D, 0xE2EFD9},
}

// mediumTables are the styles Medium Style 2 of PowerPoint, with the colors
// it shows for them, in black and in the accent colors of the same theme.
var mediumTables = [...]struct {
	name                 string
	header, cells, bands Color
}{
	{"Medium Style 2", 0x000000, 0xE7E7E7, 0xCBCBCB},
	{"Medium Style 2 - Accent 1", 0x4472C4, 0xE9EBF5, 0xCFD5EA},
	{"Medium Style 2 - Accent 2", 0xED7D31, 0xFCECE8, 0xF8D7CD},
	{"Medium Style 2 - Accent 3", 0xA5A5A5, 0xF0F0F0, 0xE1E1E1},
	{"Medium Style 2 - Accent 4", 0xFFC000, 0xFFF4E7, 0xFFE8CB},
	{"Medium Style 2 - Accent 5", 0x5B9BD5, 0xEAEFF7, 0xD2DEEF},
	{"Medium Style 2 - Accent 6", 0x70AD47, 0xEBF1E9, 0xD5E3CF},
}

// TableGridStyle is the name of the ready-made table style of a plain grid.
const TableGridStyle = "Table Grid"

// BuiltinTableStyle returns the ready-made table style called name, whatever
// the case, nil when there is none: as Word formats it, Table Grid, thin
// black lines around the cells, or a Grid Table 4, its header row filled and
// its bands of a lighter color; as PowerPoint does, a Medium Style 2, all its
// cells filled, between white lines.
func BuiltinTableStyle(name string) *TableStyle {
	if strings.EqualFold(name, TableGridStyle) {
		return gridStyle(TableGridStyle, 0)
	}
	for _, g := range gridTables {
		if strings.EqualFold(name, g.name) {
			return gridTableStyle(g.name, g.header, g.lines, g.bands)
		}
	}
	for _, m := range mediumTables {
		if strings.EqualFold(name, m.name) {
			return mediumTableStyle(m.name, m.header, m.cells, m.bands)
		}
	}
	return nil
}

// gridStyle returns a table style called name: thin lines of color c around
// the cells, and their text without space between its lines.
func gridStyle(name string, c Color) *TableStyle {
	s := &TableStyle{Name: name}
	whole := &s.Parts[WholeTable]
	whole.Paragraph.SpaceAfter = Some(int64(0))
	whole.Paragraph.LineSpacing = Some(LineSpacing{Rule: LineMultiple, Multiple: 1})
	for i := range whole.Lines {
		whole.Lines[i] = Some(Border{Style: BorderThin, Color: c})
	}
	return s
}

// gridTableStyle returns a Grid Table 4 called name: white text on color c in
// its header row, and a double line of c over its total row.
func gridTableStyle(name string, c, lines, bands Color) *TableStyle {
	s := gridStyle(name, lines)
	header, total := &s.Parts[HeaderRow], &s.Parts[TotalRow]
	header.Fill, header.Run.Color = FillOf(Some(c)), Some(Color(0xFFFFFF))
	for i := range 4 { // its sides, without lines between its cells
		header.Lines[i] = Some(Border{Style: BorderThin, Color: c})
	}
	header.Lines[RowLine], header.Lines[ColumnLine] = Some(Border{}), Some(Border{})
	total.Lines[TopLine] = Some(Border{Style: BorderDouble, Color: c})
	for _, part := range []TablePart{HeaderRow, TotalRow, FirstColumn, LastColumn} {
		s.Parts[part].Run.Bold = Some(true)
	}
	s.Parts[OddRows].Fill, s.Parts[OddColumns].Fill = FillOf(Some(bands)), FillOf(Some(bands))
	return s
}

// mediumTableStyle returns a Medium Style 2 called name: white text on color
// c in its first and last rows and columns, black text on the color cells, or
// bands, in the others.
func mediumTableStyle(name string, c, cells, bands Color) *TableStyle {
	const white = Color(0xFFFFFF)
	s := &TableStyle{Name: name}
	whole := &s.Parts[WholeTable]
	whole.Fill, whole.Run.Color = FillOf(Some(cells)), Some(Color(0))
	for i := range whole.Lines {
		whole.Lines[i] = Some(Border{Style: BorderThin, Color: white})
	}
	s.Parts[OddRows].Fill, s.Parts[OddColumns].Fill = FillOf(Some(bands)), FillOf(Some(bands))
	for _, part := range []TablePart{HeaderRow, TotalRow, FirstColumn, LastColumn} {
		s.Parts[part] = PartFormat{Fill: FillOf(Some(c)), Run: RunFormat{Bold: Some(true), Color: Some(white)}}
	}
	thick := Some(Border{Style: BorderThick, Color: white})
	s.Parts[HeaderRow].Lines[BottomLine], s.Parts[TotalRow].Lines[TopLine] = thick, thick
	return s
}
