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
	Fill      Opt[Color]
	NoFill    bool // no fill, whatever the parts before it have
	Lines     [PartLines]Opt[Border]
	Paragraph ParagraphFormat
	Run       RunFormat
	// Band is how many rows, or columns, each band of a banded part has,
	// 0 for those of the style it is based on, or for one.
	Band int
}

// Overlay returns f with what top sets in place of what f sets.
func (f PartFormat) Overlay(top PartFormat) PartFormat {
	if top.Fill.Set || top.NoFill {
		f.Fill, f.NoFill = top.Fill, top.NoFill
	}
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

// parts returns the formats of the parts of s, over those of the styles it
// is based on.
func (x TableIndex) parts(s *TableStyle) *[TableParts]PartFormat {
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

// CellLook is how a table shows a cell: its fill, none when not set, its
// sides, top, left, bottom and right, and the formats of its text, which
// the styles of its paragraphs and runs go over.
type CellLook struct {
	Fill      Opt[Color]
	Sides     [4]Border
	Paragraph ParagraphFormat
	Run       RunFormat
}

// TableLooks gives the looks of the cells of a table, those its style gives
// them.
type TableLooks struct {
	t      *Table
	parts  *[TableParts]PartFormat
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
	l := &TableLooks{t: t, parts: &[TableParts]PartFormat{}, cells: map[cellPlace]CellLook{}}
	if s := x.Style(t.Style); s != nil {
		l.parts, l.look = x.parts(s), t.Look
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
		for r := m.Top; r <= m.Bottom; r++ {
			for c := m.Left; c <= m.Right; c++ {
				l.merges[r*columns+c] = int32(i + 1)
			}
		}
	}
}

// Cell returns the look of the cell at row and col, from 0. A merged cell
// is in the parts its first cell is in, and in the last column when it ends
// there; no line goes through it.
func (l *TableLooks) Cell(row, col int) CellLook {
	m := l.merge(row, col)
	at := l.place(row, m.Left, m.Right)
	look, ok := l.cells[at]
	if !ok {
		look = l.lookAt(at)
		l.cells[at] = look
	}
	for side, inside := range [4]bool{row > m.Top, col > m.Left, row < m.Bottom, col < m.Right} {
		if inside {
			look.Sides[side] = Border{}
		}
	}
	return look
}

// merge returns the merged range that holds the cell at row and col, itself
// alone when none does.
func (l *TableLooks) merge(row, col int) CellRange {
	if l.merges != nil {
		if i := l.merges[row*l.t.Columns()+col]; i > 0 {
			return l.t.Merges[i-1]
		}
	} else if m, ok := l.t.Merge(row, col); ok {
		return m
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
		if f.Fill.Set || f.NoFill {
			look.Fill = f.Fill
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
	if c.Fill.Set || c.NoFill {
		look.Fill = c.Fill
	}
	for i, side := range c.sides() {
		if side.Set {
			look.Sides[i] = side.Value
		}
	}
	return look
}

// sides returns the borders of c in the order of the lines of a part.
func (c *TableCell) sides() [4]*Opt[Border] {
	return [4]*Opt[Border]{&c.Top, &c.Left, &c.Bottom, &c.Right}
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
	styled.indexMerges()
	whole, parts := *styled, *styled.parts
	parts[WholeTable] = parts[WholeTable].Overlay(own)
	whole.parts, whole.cells = &parts, map[cellPlace]CellLook{}
	for r := range t.Cells {
		for c := range t.Cells[r] {
			cell := &t.Cells[r][c]
			has, wants := styled.Cell(r, c), whole.Cell(r, c)
			for i, side := range cell.sides() {
				if !side.Set && wants.Sides[i] != has.Sides[i] {
					*side = Some(wants.Sides[i])
				}
				if t.Style == "" && side.Value.Style == NoBorder {
					*side = Opt[Border]{} // a cell without style has not what it does not set
				}
			}
			m := styled.merge(r, c)
			if first := r == m.Top && c == m.Left; first && !cell.Fill.Set && !cell.NoFill && wants.Fill != has.Fill {
				cell.Fill, cell.NoFill = wants.Fill, !wants.Fill.Set
			}
			cell.NoFill = cell.NoFill && t.Style != ""
		}
	}
}

// SettleDrawn is Settle for a table whose cells have all that they show, the
// look of its style included, as a doc file keeps them for Word 97, which has
// no table styles: it leaves to the style what it gives them alike.
func (x TableIndex) SettleDrawn(t *Table) {
	if x.Style(t.Style) == nil {
		t.Style, t.Look = "", TableLook{}
	}
	looks := x.Looks(t)
	looks.indexMerges()
	for r := range t.Cells {
		for c := range t.Cells[r] {
			cell, look := &t.Cells[r][c], looks.Cell(r, c)
			for i, side := range cell.sides() {
				if side.Set = side.Value != look.Sides[i]; !side.Set {
					*side = Opt[Border]{}
				}
			}
			switch m := looks.merge(r, c); {
			case r != m.Top || c != m.Left:
			case cell.Fill == look.Fill:
				cell.Fill = Opt[Color]{}
			default:
				cell.NoFill = !cell.Fill.Set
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
				blocks[i] = tables.drawn(t, formats)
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

// drawn returns t drawn, its paragraphs and runs over the styles of
// formats.
func (x TableIndex) drawn(t *Table, formats styleFormats) *Table {
	looks := x.Looks(t)
	looks.indexMerges()
	c := *t
	c.Style, c.Look = "", TableLook{}
	c.Cells = make([][]TableCell, len(t.Cells))
	for r, row := range t.Cells {
		c.Cells[r] = make([]TableCell, len(row))
		for i := range row {
			look := looks.Cell(r, i)
			shown := row[i].Show(look)
			cell := TableCell{Fill: shown.Fill}
			for n, side := range cell.sides() {
				*side = shown.Sides[n].Opt()
			}
			ps := row[i].Paragraphs
			if m := looks.merge(r, i); len(ps) == 0 && r == m.Top && i == m.Left {
				ps = []*Paragraph{{}} // the empty one a cell holds, of the format of the style too
			}
			for _, p := range ps {
				cell.Paragraphs = append(cell.Paragraphs, formats.over(look, p))
			}
			c.Cells[r][i] = cell
		}
	}
	return &c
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

// over returns a copy of p, a paragraph of a cell of look look, that sets
// itself what the look gives it: all that neither its style nor those of
// its runs set.
func (sf styleFormats) over(look CellLook, p *Paragraph) *Paragraph {
	c := *p
	style := sf.of(ParagraphStyle, cmp.Or(p.Style, NormalStyle))
	if p.List != nil { // whose indents go over those of the look
		look.Paragraph.IndentLeft, look.Paragraph.FirstLine = Opt[int64]{}, Opt[int64]{}
	}
	c.Format = look.Paragraph.Under(style.paragraph).Overlay(p.Format)
	c.Runs = slices.Clone(p.Runs)
	for i := range c.Runs {
		r := &c.Runs[i]
		if r.Shape != nil {
			continue
		}
		r.Format = look.Run.Under(style.run.Overlay(sf.of(CharacterStyle, r.Style).run)).Overlay(r.Format)
	}
	return &c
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

// TableGridStyle is the name of the ready-made table style of a plain grid.
const TableGridStyle = "Table Grid"

// BuiltinTableStyle returns the ready-made table style called name, whatever
// the case, as Word formats it, nil when there is none: Table Grid, thin
// black lines around the cells, or a Grid Table 4, its header row filled and
// its bands of a lighter color.
func BuiltinTableStyle(name string) *TableStyle {
	if strings.EqualFold(name, TableGridStyle) {
		return gridStyle(TableGridStyle, 0)
	}
	for _, g := range gridTables {
		if !strings.EqualFold(name, g.name) {
			continue
		}
		s := gridStyle(g.name, g.lines)
		header, total := &s.Parts[HeaderRow], &s.Parts[TotalRow]
		header.Fill, header.Run.Color = Some(g.header), Some(Color(0xFFFFFF))
		for i := range 4 { // its sides, without lines between its cells
			header.Lines[i] = Some(Border{Style: BorderThin, Color: g.header})
		}
		header.Lines[RowLine], header.Lines[ColumnLine] = Some(Border{}), Some(Border{})
		total.Lines[TopLine] = Some(Border{Style: BorderDouble, Color: g.header})
		for _, part := range []TablePart{HeaderRow, TotalRow, FirstColumn, LastColumn} {
			s.Parts[part].Run.Bold = Some(true)
		}
		s.Parts[OddRows].Fill, s.Parts[OddColumns].Fill = Some(g.bands), Some(g.bands)
		return s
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
