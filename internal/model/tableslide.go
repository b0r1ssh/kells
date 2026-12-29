package model

// partSet is a set of the parts of a table, a bit for each. A cell is in the
// whole table at least: the empty one is that of no cell, out of the table.
type partSet uint16

func (s partSet) has(part TablePart) bool { return s&(1<<part) != 0 }

// laidPlace tells the parts of its table a cell of a slide or of a sheet is
// in, and those of the cells across its sides.
type laidPlace struct {
	in     partSet
	across [4]partSet
}

// slideParts are the parts of a table in the order PowerPoint lays their
// formats over each other. It is another than that of Word for the cells
// merged from one end of the table to the other.
var slideParts = [TableParts]TablePart{
	WholeTable, OddRows, EvenRows, OddColumns, EvenColumns, LastColumn, FirstColumn,
	TotalRow, BottomRightCell, BottomLeftCell, HeaderRow, TopRightCell, TopLeftCell,
}

// corners are the corners of a table, with the row and the column each is in.
var corners = [...]struct{ part, row, column TablePart }{
	{TopLeftCell, HeaderRow, FirstColumn}, {TopRightCell, HeaderRow, LastColumn},
	{BottomLeftCell, TotalRow, FirstColumn}, {BottomRightCell, TotalRow, LastColumn},
}

// SlideIndex is Index for the tables of slides, which show as PowerPoint
// shows them.
func (ts TableStyles) SlideIndex() TableIndex {
	x := ts.Index()
	x.slides = true
	return x
}

// Lacks reports whether part, a row or a column at an end of the tables of s, a
// style of x, is as the others there.
func (x TableIndex) Lacks(s *TableStyle, part TablePart) bool {
	return s.Undefined[part] && x.Parts(s)[part] == (PartFormat{})
}

// slideEnds returns look without the rows and the columns that s lacks.
func (x TableIndex) slideEnds(s *TableStyle, look TableLook) TableLook {
	look.HeaderRow = look.HeaderRow && !x.Lacks(s, HeaderRow)
	look.TotalRow = look.TotalRow && !x.Lacks(s, TotalRow)
	look.FirstColumn = look.FirstColumn && !x.Lacks(s, FirstColumn)
	look.LastColumn = look.LastColumn && !x.Lacks(s, LastColumn)
	return look
}

// indexParts works out the parts of all the cells of a table of a slide at
// once, for all of their looks to be asked for.
func (l *TableLooks) indexParts() {
	if l.laid == nil {
		return
	}
	l.sets = make([]partSet, l.rows*l.columns)
	for i := range l.sets {
		l.sets[i] = l.partsOf(l.Span(i/l.columns, i%l.columns))
	}
}

// partsAt returns the parts the cell at row and col is in, none out of the
// table.
func (l *TableLooks) partsAt(row, col int) partSet {
	switch {
	case row < 0 || row >= l.rows || col < 0 || col >= l.columns:
		return 0
	case l.sets != nil:
		return l.sets[row*l.columns+col]
	}
	return l.partsOf(l.Span(row, col))
}

// partsOf returns the parts the cells m, one alone or a merged range, are in:
// at the ends of the table those they start and those they end in, and the
// bands they start in: on a slide, those of the cells between the ends, on a
// sheet, those of all the rows of data.
func (l *TableLooks) partsOf(m CellRange) partSet {
	var in partSet
	add := func(part TablePart, on bool) {
		if on {
			in |= 1 << part
		}
	}
	add(WholeTable, true)
	add(HeaderRow, l.look.HeaderRow && m.Top == 0)
	add(TotalRow, l.look.TotalRow && m.Bottom == l.rows-1)
	add(FirstColumn, l.look.FirstColumn && m.Left == 0)
	add(LastColumn, l.look.LastColumn && m.Right == l.columns-1)
	data := !in.has(HeaderRow) && !in.has(TotalRow)
	if l.look.BandedRows && data {
		part, _, _ := l.band(OddRows, m.Top-l.header)
		add(part, true)
	}
	first, banded := m.Left, data // the place among the banded columns
	if l.t != nil {
		if banded = !in.has(FirstColumn) && !in.has(LastColumn); l.look.FirstColumn {
			first--
		}
	}
	if l.look.BandedColumns && banded {
		part, _, _ := l.band(OddColumns, first)
		add(part, true)
	}
	for _, c := range corners {
		add(c.part, in.has(c.row) && in.has(c.column))
	}
	return in
}

// laidPlace returns the place of the cell at row and col.
func (l *TableLooks) laidPlace(row, col int) laidPlace {
	at := laidPlace{in: l.partsAt(row, col)}
	for side := range at.across {
		at.across[side] = l.partsAt(across(row, col, side))
	}
	return at
}

// laidLook returns the look of the cells at the place at, all their lines
// included: two cells have the same along the side they share.
func (l *TableLooks) laidLook(at laidPlace) CellLook {
	look, ok := l.laid[at]
	if ok {
		return look
	}
	for _, part := range l.order {
		f := &l.parts[part]
		if at.in.has(part) {
			if f.Fill.Set {
				look.Fill = f.Fill.Value
			}
			look.Paragraph, look.Run = look.Paragraph.Overlay(f.Paragraph), look.Run.Overlay(f.Run)
		}
		for side, beyond := range at.across {
			if line, ok := part.lineAlong(side, at.in, beyond); ok && f.Lines[line].Set {
				look.Sides[side] = f.Lines[line].Value
			}
		}
	}
	l.laid[at] = look
	return look
}

// lineAlong returns the line of part that shows along side of a cell in the
// parts in, whose neighbor there is in the parts beyond, and whether one
// does: a line between two cells of part, or one of its sides. The rows and
// the columns at the ends of a table have the line they turn to the rest of
// it all along that rest, even beside a cell merged into them from there.
func (part TablePart) lineAlong(side int, in, beyond partSet) (line int, ok bool) {
	switch {
	case in.has(part) && beyond.has(part):
		return RowLine + side%2, true
	case !in.has(part) && !beyond.has(part):
		return 0, false
	case beyond == 0: // the side of the table
		return side, true
	}
	if line, ok := part.Inner(); ok {
		return line, true
	}
	if beyond.has(part) {
		side = (side + 2) % 4
	}
	return side, true
}

// Inner returns the line that part, a row or a column at an end of a table,
// has on the side of the rest of it, and false for another part.
func (part TablePart) Inner() (line int, ok bool) {
	switch part {
	case HeaderRow:
		return BottomLine, true
	case TotalRow:
		return TopLine, true
	case FirstColumn:
		return RightLine, true
	case LastColumn:
		return LeftLine, true
	}
	return 0, false
}

// tableBorders are the borders of the cells of a table, row by row.
type tableBorders struct {
	l     *TableLooks
	cells [][4]Border
}

func (l *TableLooks) newBorders() tableBorders {
	return tableBorders{l, make([][4]Border, l.rows*l.columns)}
}

// keep takes the borders of look for those of the cell at row and col.
func (b tableBorders) keep(row, col int, look CellLook) {
	b.cells[row*b.l.columns+col] = look.Sides
}

// line returns the one line that slides show along side of the cell at row and
// col: the wider of its border there and of that of the cell across it, one
// line before two of the same width, or else that of the cell that comes last,
// row by row.
func (b tableBorders) line(row, col, side int) Border {
	columns := b.l.columns
	own := b.cells[row*columns+col][side]
	r, c := across(row, col, side)
	if !b.l.t.has(r, c) {
		return own
	}
	other := b.cells[r*columns+c][(side+2)%4]
	if own == other {
		return own
	}
	if b.l.Span(r, c).Before(b.l.Span(row, col)) {
		return LineBetween(other, own)
	}
	return LineBetween(own, other)
}

// LineBetween returns the one of the borders first and last that Impress
// shows between two cells, each the one of a cell, in the order of these: the
// wider, or else the last.
func LineBetween(first, last Border) Border {
	if first.weight() > last.weight() {
		return first
	}
	return last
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

// SlideTableText returns the formats of the text of a table of a slide of theme
// th that sets none.
func SlideTableText(th *Theme) CellLook {
	return CellLook{
		Paragraph: ParagraphFormat{
			Align: Some(AlignLeft), SpaceBefore: Some(int64(0)), SpaceAfter: Some(int64(0)),
			IndentLeft: Some(int64(0)), IndentRight: Some(int64(0)), FirstLine: Some(int64(0)),
			LineSpacing: Some(LineSpacing{Rule: LineMultiple, Multiple: 1}), RightToLeft: Some(false),
		},
		Run: RunFormat{Font: BodyFont.Name(), Size: Some(int64(18 * Point)), Color: Some(th.At(Text1))},
	}
}

// FitSlideTable returns t, a table of a slide of theme th, for a program that
// gives its cells the looks of have where they should have those of want: a
// copy that shares all but its cells, which show over have as they do over
// want. They set, as do their paragraphs and runs, what have does not give
// them, and no more what they set for want alone, which gives them another. Two
// cells both set the line that shows between them, all along the side of a
// merged range.
func FitSlideTable(t *Table, th *Theme, want, have func(row, col int) CellLook) *Table {
	l := &TableLooks{t: t, rows: len(t.Cells), columns: t.Columns()}
	l.indexMerges()
	text := SlideTableText(th)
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
			if th.Font(want.Run.Font) == th.Font(have.Run.Font) {
				want.Run.Font = have.Run.Font // the same, be it by its name or as that of the theme
			}
			c.fitText(want, have)
		}
		c.Top, c.Left, c.Bottom, c.Right = Opt[Border]{}, Opt[Border]{}, Opt[Border]{}, Opt[Border]{}
	})
	sets := func(row, col, side int) bool {
		if t.Cells[row][col].sides()[side].Set {
			return true
		}
		r, c := across(row, col, side)
		return t.has(r, c) && t.Cells[r][c].sides()[(side+2)%4].Set
	}
	// set makes the cells m, one alone or a merged range, set the lines that
	// show along side, as do those across it, all along their own side.
	done := make([][4]bool, len(shown.cells))
	var set func(m CellRange, side int)
	set = func(m CellRange, side int) {
		d := &done[m.Top*t.Columns()+m.Left][side]
		if *d {
			return
		}
		*d = true
		for r, c := range m.along(side).cells() {
			*fitted.Cells[r][c].sides()[side] = Some(shown.line(r, c, side))
			if r, c := across(r, c, side); t.has(r, c) {
				set(l.Span(r, c), (side+2)%4)
			}
		}
	}
	for r := range t.Cells {
		for c := range t.Cells[r] {
			m := l.Span(r, c)
			// Each line once: above and on the left, those of the table alone.
			for side, ends := range [4]bool{r == 0, c == 0, r == m.Bottom, c == m.Right} {
				if !ends {
					continue
				}
				line := had.line(r, c, side)
				if shown.line(r, c, side) != line || sets(r, c, side) && wanted.line(r, c, side) == line {
					set(m, side)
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
