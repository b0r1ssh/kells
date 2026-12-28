package model

import (
	"reflect"
	"strings"
	"testing"
)

// partsOf returns the parts of the cells of t, row by row, by the letters of
// "wRrCcflHT1234": the whole table, left out, the odd and even rows, the odd
// and even columns, the first and last columns, the header and total rows,
// and the four corners.
func partsOf(t *Table, s *TableStyle) []string {
	t.Style = s.Name
	looks := TableStyles{s}.Index().Looks(t)
	rows := make([]string, len(t.Cells))
	for r := range t.Cells {
		cells := make([]string, t.Columns())
		for c := range cells {
			m := looks.Span(r, c)
			for part, bits := range looks.place(r, m.Left, m.Right) {
				if bits != 0 && part > 0 {
					cells[c] += "wRrCcflHT1234"[part : part+1]
				}
			}
		}
		rows[r] = strings.Join(cells, " ")
	}
	return rows
}

func TestTableParts(t *testing.T) {
	t.Parallel()

	all := TableLook{HeaderRow: true, TotalRow: true, FirstColumn: true, LastColumn: true, BandedRows: true, BandedColumns: true}
	merged := func(t *Table, m ...CellRange) *Table {
		t.Merges = m
		return t
	}
	banded := func(rows, evenRows, columns int) *TableStyle {
		s := &TableStyle{Name: "S"}
		s.Parts[OddRows].Band, s.Parts[EvenRows].Band = rows, evenRows
		s.Parts[OddColumns].Band, s.Parts[EvenColumns].Band = columns, columns
		return s
	}
	for _, tt := range []struct {
		name   string
		table  *Table
		look   TableLook
		header int // the rows that repeat
		style  *TableStyle
		want   []string
	}{
		{"all of them", grid(5, 5), all, 0, banded(1, 1, 1), []string{
			"fH1 CH cH CH lH2",
			"Rf RC Rc RC Rl",
			"rf rC rc rC rl",
			"Rf RC Rc RC Rl",
			"fT3 CT cT CT lT4",
		}},
		{"none of them", grid(2, 2), TableLook{}, 0, banded(1, 1, 1), []string{" ", " "}},
		{"a header row and banded rows", grid(4, 2), TableLook{HeaderRow: true, BandedRows: true}, 0, banded(1, 1, 1), []string{
			"H H", "R R", "r r", "R R",
		}},
		{"banded rows without header", grid(3, 1), TableLook{BandedRows: true}, 2, banded(1, 1, 1), []string{"R", "r", "R"}},
		// All the rows that repeat are header rows; a corner is of the first
		// one only.
		{"header rows that repeat", grid(4, 2), TableLook{HeaderRow: true, FirstColumn: true, BandedRows: true}, 2, banded(1, 1, 1), []string{
			"fH1 H", "fH H", "Rf R", "rf r",
		}},
		{"bands of two rows, then of one, and of two columns", grid(5, 5), TableLook{HeaderRow: true, FirstColumn: true, BandedRows: true, BandedColumns: true},
			0, banded(2, 1, 2), []string{
				"fH1 CH CH cH cH", "Rf RC RC Rc Rc", "Rf RC RC Rc Rc", "rf rC rC rc rc", "Rf RC RC Rc Rc",
			}},
		// A header row alone is no total row, a first column no last one.
		{"a single row", grid(1, 2), all, 0, banded(1, 1, 1), []string{"fH1 lH2"}},
		{"a single column", grid(3, 1), all, 0, banded(1, 1, 1), []string{"fH1", "Rf", "fT3"}},
		{"header rows past the last one", grid(2, 1), TableLook{HeaderRow: true, TotalRow: true}, 9, banded(1, 1, 1), []string{"H", "H"}},
		// A merged cell is in the parts of its first column, and of the last
		// one when it ends there, but in the rows it goes down.
		{"merged cells", merged(grid(3, 3), CellRange{Top: 0, Left: 0, Bottom: 0, Right: 2}, CellRange{Top: 1, Left: 1, Bottom: 2, Right: 2}),
			TableLook{HeaderRow: true, FirstColumn: true, LastColumn: true, BandedRows: true}, 0, banded(1, 1, 1), []string{
				"fH1 fH1 fH1", "Rf Rl Rl", "rf rl rl",
			}},
	} {
		tt.table.Look, tt.table.HeaderRows = tt.look, tt.header
		if got := partsOf(tt.table, tt.style); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n%q\nwant\n%q", tt.name, got, tt.want)
		}
		x := TableStyles{tt.style}.Index()
		all := x.Looks(tt.table)
		for r := range tt.table.Cells {
			for c := range tt.table.Cells[r] {
				if all.Cell(r, c) != x.Look(tt.table, r, c) {
					t.Errorf("%s: cell %d, %d has another look alone than with the others", tt.name, r, c)
				}
			}
		}
	}
}

func TestTableLookBits(t *testing.T) {
	t.Parallel()

	for bits := int64(0); bits < 0x800; bits += 0x20 {
		if got := TableLookOf(bits).Bits(); got != bits {
			t.Errorf("look %#x written as %#x", bits, got)
		}
	}
	if got, want := TableLookOf(0x4A0), (TableLook{HeaderRow: true, FirstColumn: true, BandedRows: true}); got != want {
		t.Errorf("the look of Word %+v, want %+v", got, want)
	}
}

// Bands show with a size, theirs or that of a base, whose they are when they
// have none; text of the automatic color is white on a dark fill.
func TestWordTableStyles(t *testing.T) {
	t.Parallel()

	word := func(name, base string, rows, columns int) *WordTableStyle {
		s := &WordTableStyle{TableStyle: TableStyle{Name: name, BasedOn: base}, Bands: [2]int{rows, columns}}
		for _, part := range []TablePart{OddRows, EvenRows, OddColumns, EvenColumns} {
			s.Parts[part].Fill, s.Auto[part] = fill(0x000080), true
		}
		s.Auto[LastColumn] = true
		return s
	}
	loop := word("Loop", "LOOP", 0, 0)
	styles := []*WordTableStyle{word("Base", "", 1, 0), word("Same", "BASE", 0, 3), word("Twos", "same", 2, 0), loop, word("base", "", 0, 9)}
	styles[1].Parts[WholeTable].Fill = fill(0)
	for i, want := range [][2]struct {
		shown bool
		size  int
	}{{{true, 0}, {}}, {{true, 0}, {true, 3}}, {{true, 2}, {true, 0}}, {}, {{}, {true, 9}}} {
		s := TableStylesOf(styles)[i]
		for k, odd := range [...]TablePart{OddRows, OddColumns} {
			var part PartFormat
			if want[k].shown {
				part = PartFormat{Fill: fill(0x000080), Band: want[k].size, Run: RunFormat{Color: Some(Color(0xFFFFFF))}}
			}
			if s.Parts[odd] != part || s.Parts[odd+1] != part {
				t.Errorf("%s: bands %+v and %+v, want %+v", s.Name, s.Parts[odd], s.Parts[odd+1], part)
			}
		}
		// A part without a fill shows that of the whole table.
		auto := Color(0)
		if i == 1 {
			auto = 0xFFFFFF
		}
		if got := s.Parts[LastColumn].Run.Color; got != Some(auto) {
			t.Errorf("%s: text of the last column of color %+v, want %+v", s.Name, got, auto)
		}
	}
}

// fill returns the opaque fill of color c, as a cell sets it.
func fill(c Color) Opt[CellFill] { return FillOf(Some(c)) }

// line returns a border of color c, of its own kind for each color.
func line(c Color) Border { return Border{Style: BorderThin, Color: c} }

func TestCellLook(t *testing.T) {
	t.Parallel()

	// A style with lines of one color each: 1 to 6 around and inside the
	// whole table, 11 to 16 for the header row, and a line taken off the
	// last column.
	s := &TableStyle{Name: "Lines"}
	for i := range PartLines {
		s.Parts[WholeTable].Lines[i] = Some(line(Color(i + 1)))
		s.Parts[HeaderRow].Lines[i] = Some(line(Color(i + 11)))
	}
	s.Parts[WholeTable].Fill = fill(0xAAAAAA)
	s.Parts[WholeTable].Run = RunFormat{Font: "Arial", Bold: Some(false)}
	s.Parts[HeaderRow].Run = RunFormat{Bold: Some(true)}
	s.Parts[LastColumn].Lines[LeftLine] = Some(Border{})
	s.Parts[LastColumn].Fill = Some(CellFill{})
	s.Parts[EvenRows].Fill = fill(0xBBBBBB)
	tb := grid(3, 3)
	tb.Style, tb.Look = "lines", TableLook{HeaderRow: true, LastColumn: true, BandedRows: true}
	tb.Merges = []CellRange{{Top: 1, Left: 0, Bottom: 2, Right: 0}}
	looks := TableStyles{s}.Index().Looks(tb)
	for _, tt := range []struct {
		row, col int
		fill     Color    // 0 for none
		sides    [4]Color // top, left, bottom, right
		bold     bool
	}{
		{0, 0, 0xAAAAAA, [4]Color{11, 12, 13, 16}, true}, // one header row: no line between its rows
		{0, 1, 0xAAAAAA, [4]Color{11, 16, 13, 16}, true},
		{0, 2, 0, [4]Color{11, 16, 13, 14}, true}, // the header row over the last column
		{1, 0, 0xAAAAAA, [4]Color{5, 2, 0, 6}, false},
		{2, 0, 0, [4]Color{0, 2, 3, 6}, false}, // covered by the one above: no line between them, nor a fill
		{1, 1, 0xAAAAAA, [4]Color{5, 6, 5, 6}, false},
		{1, 2, 0, [4]Color{5, 0, 5, 4}, false},
	} {
		got := looks.Cell(tt.row, tt.col)
		run := RunFormat{Font: "Arial", Bold: Some(tt.bold)}
		if tt.row == 2 {
			run = RunFormat{}
		}
		if got.Fill != (CellFill{Filled: tt.fill != 0, Color: tt.fill}) || got.Run != run {
			t.Errorf("cell %d, %d: fill %+v, run %+v", tt.row, tt.col, got.Fill, got.Run)
		}
		for i, side := range got.Sides {
			want := Border{}
			if tt.sides[i] != 0 {
				want = line(tt.sides[i])
			}
			if side != want {
				t.Errorf("cell %d, %d: side %d is %+v, want %+v", tt.row, tt.col, i, side, want)
			}
		}
	}

	// What a cell sets goes over it.
	c := TableCell{Fill: Some(CellFill{}), Left: Some(line(99)), Right: Some(Border{})}
	got := c.Show(looks.Cell(1, 1))
	if got.Fill.Filled || got.Sides != [4]Border{line(5), line(99), line(5), {}} {
		t.Errorf("a cell with its own sides shows %+v", got)
	}
}

// Between two cells shows one line, the wider of their two borders, or that of
// the last one.
func TestShownLines(t *testing.T) {
	t.Parallel()

	line := func(s BorderStyle, c Color) Border { return Border{Style: s, Color: c} }
	for _, tt := range []struct {
		name              string
		first, last, want Border
	}{
		{"none", Border{}, Border{}, Border{}},
		{"alike", line(BorderThin, 1), line(BorderThin, 1), line(BorderThin, 1)},
		{"of one width", line(BorderThin, 1), line(BorderDotted, 2), line(BorderDotted, 2)},
		{"the first one wider", line(BorderMedium, 1), line(BorderDashed, 2), line(BorderMedium, 1)},
		{"the last one wider", line(BorderMedium, 1), line(BorderThick, 2), line(BorderThick, 2)},
		{"one line and two, as wide", line(BorderMedium, 1), line(BorderDouble, 2), line(BorderMedium, 1)},
		{"two lines and a thin one", line(BorderDouble, 1), line(BorderThin, 2), line(BorderDouble, 1)},
		{"the first one alone", line(BorderThin, 1), Border{}, line(BorderThin, 1)},
		{"the last one alone", Border{}, line(BorderThin, 2), line(BorderThin, 2)},
	} {
		tb := grid(2, 2)
		tb.Cells[0][0] = TableCell{Top: Some(line(BorderThin, 7)), Left: Some(line(BorderThin, 8)), Bottom: Some(tt.first), Right: Some(tt.first)}
		tb.Cells[0][1].Left, tb.Cells[1][0].Top = Some(tt.last), Some(tt.last)
		shown := TableIndex{}.Looks(tb).Shown()
		for _, cell := range []struct {
			row, col int
			want     [4]Border // top, left, bottom, right
		}{
			{0, 0, [4]Border{line(BorderThin, 7), line(BorderThin, 8), tt.want, tt.want}},
			{0, 1, [4]Border{LeftLine: tt.want}},
			{1, 0, [4]Border{TopLine: tt.want}},
			{1, 1, [4]Border{}},
		} {
			if got := shown(cell.row, cell.col).Sides; got != cell.want {
				t.Errorf("%s: the sides of cell %d, %d show %+v, want %+v", tt.name, cell.row, cell.col, got, cell.want)
			}
		}
	}

	// A cell merged with one of the row above comes before those on its left.
	tb := grid(2, 2)
	tb.Merges = []CellRange{{Top: 0, Left: 1, Bottom: 1, Right: 1}}
	left, right := line(BorderThin, 1), line(BorderThin, 2)
	for r := range tb.Cells {
		tb.Cells[r][0].Right, tb.Cells[r][1].Left = Some(left), Some(right)
	}
	shown := TableIndex{}.Looks(tb).Shown()
	for r, want := range []Border{right, left} {
		if a, b := shown(r, 0).Sides[RightLine], shown(r, 1).Sides[LeftLine]; a != want || b != want {
			t.Errorf("beside a merged cell, row %d shows %+v and %+v, want %+v", r, a, b, want)
		}
	}
}

// The cells of a slide's table set what a program that shows other looks lacks.
func TestFitSlideTable(t *testing.T) {
	t.Parallel()

	p := &Presentation{BodyFont: "Verdana"}
	thin, thick := line(1), Border{Style: BorderThick, Color: 2}
	red := RunFormat{Color: Some(Color(3))}
	text := &Paragraph{Format: ParagraphFormat{SpaceAfter: Some(int64(9))}, Runs: []Run{{Text: "a"}, {Text: "b", Format: red}}}
	tb := grid(3, 1)
	tb.Style, tb.Cells[0][0].Paragraphs, tb.Cells[1][0].Fill = "S", []*Paragraph{text}, fill(4)
	want := []CellLook{
		{Fill: fill(1).Value, Sides: [4]Border{BottomLine: thick}, Run: RunFormat{Bold: Some(true)}, Paragraph: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some(int64(5))}},
		{Fill: fill(1).Value, Sides: [4]Border{BottomLine: thin}},
		{Paragraph: ParagraphFormat{Align: Some(AlignRight)}},
	}
	have := []CellLook{
		{Fill: fill(1).Value, Sides: [4]Border{BottomLine: thin}, Run: RunFormat{Italic: Some(true), Size: Some(int64(5))}},
		{Sides: [4]Border{TopLine: thin}, Run: RunFormat{Font: "Verdana"}},
		{Sides: [4]Border{TopLine: thin}},
	}
	of := func(looks []CellLook) func(row, col int) CellLook {
		return func(row, _ int) CellLook { return looks[row] }
	}
	got := p.Fit(tb, of(want), of(have))
	// Both cells set the thick line, though the second is to have none there,
	// and neither the thin one, which shows all the same. The text loses what
	// it should not have, for what it has without a style.
	run := RunFormat{Bold: Some(true), Italic: Some(false), Size: Some(int64(18 * Point))}
	fitted := [][]TableCell{
		{{Bottom: Some(thick), Paragraphs: []*Paragraph{{
			Format: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some(int64(9))},
			Runs:   []Run{{Text: "a", Format: run}, {Text: "b", Format: run.Overlay(red)}},
		}}}},
		{{Fill: fill(4), Top: Some(thick)}},
		{{Paragraphs: []*Paragraph{{Format: ParagraphFormat{Align: Some(AlignRight)}}}}},
	}
	if !reflect.DeepEqual(got.Cells, fitted) {
		t.Errorf("cells\n%+v\nwant\n%+v", got.Cells, fitted)
	}
	if got.Style != "S" || tb.Cells[0][0].Bottom.Set || text.Runs[0].Format != (RunFormat{}) {
		t.Error("fitting the table changed it")
	}
	if same := p.Fit(tb, of(want), of(want)); !reflect.DeepEqual(same, tb) {
		t.Errorf("a table that shows as it should sets\n%+v", same.Cells)
	}

	// What a cell sets only over the look wanted, which the other look gives
	// it, it sets no more; what it sets as both looks have it stays.
	bold := RunFormat{Bold: Some(true)}
	own := func(f ParagraphFormat, run RunFormat, c TableCell) TableCell {
		c.Paragraphs = []*Paragraph{{Format: f, Runs: []Run{{Text: "a", Format: run}}}}
		return c
	}
	look := CellLook{Fill: fill(4).Value, Sides: [4]Border{RightLine: thin}, Paragraph: ParagraphFormat{Align: Some(AlignRight)}, Run: red}
	set := own(look.Paragraph, red.Overlay(bold), TableCell{Fill: fill(4), Right: Some(thin)})
	tb = grid(2, 1)
	tb.Cells[0][0], tb.Cells[1][0] = set, set
	got = p.Fit(tb, of([]CellLook{{}, look}), of([]CellLook{look, look}))
	if fitted := [][]TableCell{{own(ParagraphFormat{}, bold, TableCell{})}, {set}}; !reflect.DeepEqual(got.Cells, fitted) {
		t.Errorf("cells\n%+v\nwant\n%+v", got.Cells, fitted)
	}
}

// A style takes what its parts do not set from those of its base, a loop of
// bases ends, and a name is found whatever its case.
func TestTableStyleBases(t *testing.T) {
	t.Parallel()

	style := func(name, base string, set func(s *TableStyle)) *TableStyle {
		s := &TableStyle{Name: name, BasedOn: base}
		set(s)
		return s
	}
	ts := TableStyles{
		style("A", "b", func(s *TableStyle) { s.Parts[HeaderRow].Run.Bold = Some(true) }),
		style("B", "C", func(s *TableStyle) {
			s.Parts[HeaderRow].Run = RunFormat{Bold: Some(false), Italic: Some(true)}
			s.Parts[OddRows].Band = 2
			s.Parts[WholeTable].Fill = fill(1)
		}),
		style("C", "A", func(s *TableStyle) {
			s.Parts[OddRows].Band = 3
			s.Parts[WholeTable].Fill = Some(CellFill{})
			s.Parts[WholeTable].Lines[TopLine] = Some(line(7))
			s.Parts[WholeTable].Paragraph.SpaceAfter = Some(int64(0))
		}),
		style("a", "", func(s *TableStyle) { s.Parts[HeaderRow].Fill = fill(2) }), // of the name of another
		style("", "", func(*TableStyle) {}),
	}
	x := ts.Index()
	if x.Style("a") != ts[0] || x.Style("") != nil || x.Style("D") != nil {
		t.Errorf("styles found: %p, %p, %p", x.Style("a"), x.Style(""), x.Style("D"))
	}
	var want [TableParts]PartFormat
	want[HeaderRow].Run = RunFormat{Bold: Some(true), Italic: Some(true)}
	want[OddRows].Band = 2
	want[WholeTable] = PartFormat{Fill: fill(1), Paragraph: ParagraphFormat{SpaceAfter: Some(int64(0))}}
	want[WholeTable].Lines[TopLine] = Some(line(7))
	for range 2 { // worked out, then kept
		if got := *x.Parts(ts[0]); got != want {
			t.Errorf("parts of A\n%+v\nwant\n%+v", got, want)
		}
	}
	if got := x.Parts(ts[2]); got[WholeTable].Fill != Some(CellFill{}) {
		t.Errorf("C takes the fill of a base, %+v, that it takes off", got[WholeTable])
	}
}

func TestSettleTable(t *testing.T) {
	t.Parallel()

	s := &TableStyle{Name: "S"}
	s.Parts[WholeTable].Fill, s.Parts[HeaderRow].Fill = fill(1), fill(2)
	s.Parts[WholeTable].Lines[RowLine] = Some(line(1))
	s.Parts[HeaderRow].Lines[BottomLine] = Some(line(2))
	x := TableStyles{s}.Index()

	// The table sets the lines between its rows and its fill, a cell its own
	// top and none for its right side.
	var own PartFormat
	own.Fill = fill(9)
	own.Lines[RowLine], own.Lines[RightLine], own.Lines[LeftLine] = Some(line(9)), Some(line(8)), Some(Border{})
	table := func(style string) *Table {
		tb := grid(3, 2)
		tb.Style, tb.Look = style, TableLook{HeaderRow: true}
		tb.Cells[1][0].Top = Some(line(5))
		tb.Cells[1][1].Right = Some(Border{})
		tb.Cells[2][0].Fill = Some(CellFill{})
		tb.Merges = []CellRange{{Top: 2, Left: 0, Bottom: 2, Right: 1}}
		return tb
	}
	none := Some(Border{})
	for _, tt := range []struct {
		style string
		want  [3][2]TableCell
	}{
		// The header row keeps the look of the style where it sets it.
		{"S", [3][2]TableCell{
			{{}, {Right: Some(line(8))}},
			{{Fill: fill(9), Top: Some(line(5)), Bottom: Some(line(9))}, {Fill: fill(9), Top: Some(line(9)), Bottom: Some(line(9)), Right: none}},
			{{Fill: Some(CellFill{}), Top: Some(line(9))}, {Top: Some(line(9)), Right: Some(line(8))}},
		}},
		// Without a style, the lines and the fill are all those of the table,
		// and none is not set.
		{"no such style", [3][2]TableCell{
			{{Fill: fill(9), Bottom: Some(line(9))}, {Fill: fill(9), Bottom: Some(line(9)), Right: Some(line(8))}},
			{{Fill: fill(9), Top: Some(line(5)), Bottom: Some(line(9))}, {Fill: fill(9), Top: Some(line(9)), Bottom: Some(line(9))}},
			{{Top: Some(line(9))}, {Top: Some(line(9)), Right: Some(line(8))}},
		}},
	} {
		tb := table(tt.style)
		x.Settle(tb, own)
		for r := range tt.want {
			for c, want := range tt.want[r] {
				if got := tb.Cells[r][c]; !reflect.DeepEqual(got, want) {
					t.Errorf("style %q: cell %d, %d\n%+v\nwant\n%+v", tt.style, r, c, got, want)
				}
			}
		}
		if kept := tt.style == "S"; kept != (tb.Style == "S") || kept != tb.Look.HeaderRow {
			t.Errorf("style %q kept as %q, of look %+v", tt.style, tb.Style, tb.Look)
		}
	}
}

// The cells of a table read with the look of its style drawn keep what the
// style does not give them alike.
func TestSettleDrawnTable(t *testing.T) {
	t.Parallel()

	s := &TableStyle{Name: "S"}
	s.Parts[WholeTable].Fill = fill(1)
	s.Parts[WholeTable].Lines[RowLine] = Some(line(1))
	s.Parts[HeaderRow].Lines[BottomLine] = Some(line(2))
	x := TableStyles{s}.Index()
	drawn := func(style string) *Table {
		tb := grid(3, 2)
		tb.Style, tb.Look = style, TableLook{HeaderRow: true}
		tb.Merges = []CellRange{{Top: 1, Left: 0, Bottom: 2, Right: 0}}
		tb.Cells = [][]TableCell{
			{{Fill: fill(1), Bottom: Some(line(2))}, {Fill: fill(9), Bottom: Some(line(1))}},
			{{Fill: fill(1), Top: Some(line(1))}, {Bottom: Some(line(1))}},
			{{Right: Some(line(1))}, {Fill: fill(1), Top: Some(line(1)), Left: Some(Border{})}},
		}
		return tb
	}
	for _, tt := range []struct {
		style string
		want  [][]TableCell
	}{
		{"s", [][]TableCell{
			{{}, {Fill: fill(9), Bottom: Some(line(1))}},
			{{}, {Fill: Some(CellFill{}), Top: Some(Border{})}},
			{{Right: Some(line(1))}, {}},
		}},
		{"no such style", [][]TableCell{
			{{Fill: fill(1), Bottom: Some(line(2))}, {Fill: fill(9), Bottom: Some(line(1))}},
			{{Fill: fill(1), Top: Some(line(1))}, {Bottom: Some(line(1))}},
			{{Right: Some(line(1))}, {Fill: fill(1), Top: Some(line(1))}},
		}},
	} {
		tb, shown := drawn(tt.style), drawn("")
		x.SettleDrawn(tb)
		if !reflect.DeepEqual(tb.Cells, tt.want) {
			t.Errorf("style %q: cells\n%+v\nwant\n%+v", tt.style, tb.Cells, tt.want)
		}
		if kept := tt.style == "s"; kept != (tb.Style != "") || kept != tb.Look.HeaderRow {
			t.Errorf("style %q kept as %q, of look %+v", tt.style, tb.Style, tb.Look)
		}
		// They show as they were read.
		looks := x.Looks(tb)
		for r := range tb.Cells {
			for c := range tb.Cells[r] {
				if got, want := tb.Cells[r][c].Show(looks.Cell(r, c)), shown.Cells[r][c].Show(CellLook{}); got != want && (r != 2 || c != 0) {
					t.Errorf("style %q: cell %d, %d shows %+v, want %+v", tt.style, r, c, got, want)
				}
			}
		}
	}
}

func TestDrawn(t *testing.T) {
	t.Parallel()

	plain := &Document{Body: []Block{grid(1, 1)}}
	if plain.Drawn() != plain {
		t.Error("a document without table styles is copied")
	}

	s := &TableStyle{Name: "S"}
	s.Parts[WholeTable] = PartFormat{
		Paragraph: ParagraphFormat{SpaceAfter: Some(int64(0)), Align: Some(AlignCenter), IndentLeft: Some(int64(5))},
		Run:       RunFormat{Font: "Arial", Size: Some(int64(10)), Color: Some(Color(1)), Bold: Some(true)},
	}
	s.Parts[WholeTable].Lines[TopLine] = Some(line(3))
	normal := &Style{Name: NormalStyle, Kind: ParagraphStyle, Run: RunFormat{Size: Some(int64(12))}}
	quote := &Style{Name: "Quote", Kind: ParagraphStyle, BasedOn: NormalStyle, Paragraph: ParagraphFormat{Align: Some(AlignRight)}}
	strong := &Style{Name: "Strong", Kind: CharacterStyle, Run: RunFormat{Bold: Some(false)}}
	list, shape := &List{}, &Shape{Kind: TextBoxShape}
	first := &Paragraph{Style: "Quote", Runs: []Run{
		{Text: "a", Style: "Strong"}, {Text: "b", Format: RunFormat{Color: Some(Color(2))}}, {Shape: shape},
	}}
	tb := &Table{Style: "S", HeaderRows: 1, ColumnWidths: []int64{1, 2, 3}, Merges: []CellRange{{Top: 0, Left: 1, Bottom: 0, Right: 2}},
		Cells: [][]TableCell{{{Paragraphs: []*Paragraph{first, {List: list}}, Top: Some(Border{}), Fill: fill(7)}, {}, {}}}}
	unstyled := grid(1, 1)
	d := &Document{File: File{TableStyles: TableStyles{s}}, Styles: []*Style{normal, quote, strong}, Body: []Block{first, unstyled, tb}}
	d.Headers[FirstPage] = &HeaderFooter{Body: []Block{tb}}
	drawn := d.Drawn()

	if drawn.Body[0] != Block(first) || drawn.Body[1] != Block(unstyled) || d.Body[2] != Block(tb) || d.Headers[FirstPage].Body[0] != Block(tb) {
		t.Fatal("what is not a table of a style is copied, or the document changed")
	}
	got := drawn.Body[2].(*Table)
	if !reflect.DeepEqual(drawn.Headers[FirstPage].Body[0], got) {
		t.Error("the table of the header is drawn in another way")
	}
	// The paragraph keeps the alignment of its style, and its size, the first
	// run the weight of its own style; the list keeps its indent; the empty
	// cell takes the format of the paragraph it holds, a covered one nothing.
	empty := ParagraphFormat{SpaceAfter: Some(int64(0)), Align: Some(AlignCenter), IndentLeft: Some(int64(5))}
	want := &Table{HeaderRows: 1, ColumnWidths: tb.ColumnWidths, Merges: tb.Merges, Cells: [][]TableCell{{
		{Fill: fill(7), Paragraphs: []*Paragraph{
			{Style: "Quote", Format: ParagraphFormat{SpaceAfter: Some(int64(0)), IndentLeft: Some(int64(5))}, Runs: []Run{
				{Text: "a", Style: "Strong", Format: RunFormat{Font: "Arial", Color: Some(Color(1))}},
				{Text: "b", Format: RunFormat{Font: "Arial", Color: Some(Color(2)), Bold: Some(true)}},
				{Shape: shape},
			}},
			{List: list, Format: ParagraphFormat{SpaceAfter: Some(int64(0)), Align: Some(AlignCenter)}},
		}},
		{Top: Some(line(3)), Paragraphs: []*Paragraph{{Format: empty}}},
		{Top: Some(line(3))},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("drawn\n%+v\nwant\n%+v", got.Cells, want.Cells)
	}
	if p := got.Cells[0][0].Paragraphs[0]; p.Runs[2].Shape != shape {
		t.Error("the shape of a run is copied, which connectors join by itself")
	}
	if tb.Cells[0][0].Paragraphs[0] != first || first.Runs[0].Format != (RunFormat{}) {
		t.Error("drawing the table changed it")
	}
}

// The ready-made styles have the colors Word writes for them.
func TestBuiltinTableStyles(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name              string
		grid, header, odd Color
		noHeader          bool
	}{
		{name: "Table Grid", noHeader: true},
		{name: "Grid Table 4", grid: 0x666666, header: 0x000000, odd: 0xCCCCCC},
		{name: "Grid Table 4 Accent 1", grid: 0x8EAADB, header: 0x4472C4, odd: 0xD9E2F3},
		{name: "Grid Table 4 Accent 6", grid: 0xA8D08D, header: 0x70AD47, odd: 0xE2EFD9},
	} {
		s := BuiltinTableStyle(strings.ToUpper(tt.name))
		if s == nil || s.Name != tt.name {
			t.Errorf("%s: %+v", tt.name, s)
			continue
		}
		for i, l := range s.Parts[WholeTable].Lines {
			if l != Some(line(tt.grid)) {
				t.Errorf("%s: line %d is %+v", tt.name, i, l)
			}
		}
		if tt.noHeader {
			if s.Parts[HeaderRow] != (PartFormat{}) {
				t.Errorf("%s has a header row %+v", tt.name, s.Parts[HeaderRow])
			}
			continue
		}
		if h, o := s.Parts[HeaderRow].Fill, s.Parts[OddRows].Fill; h != fill(tt.header) || o != fill(tt.odd) || s.Parts[OddColumns].Fill != o {
			t.Errorf("%s: header row %+v, odd rows %+v", tt.name, h, o)
		}
	}
	// Those of PowerPoint, all their cells filled.
	white := Some(Color(0xFFFFFF))
	for _, tt := range []struct {
		name               string
		header, cells, odd Color
	}{
		{"Medium Style 2", 0x000000, 0xE7E7E7, 0xCBCBCB},
		{"Medium Style 2 - Accent 1", 0x4472C4, 0xE9EBF5, 0xCFD5EA},
		{"Medium Style 2 - Accent 6", 0x70AD47, 0xEBF1E9, 0xD5E3CF},
	} {
		s := BuiltinTableStyle(strings.ToUpper(tt.name))
		if s == nil || s.Name != tt.name {
			t.Errorf("%s: %+v", tt.name, s)
			continue
		}
		if w, o := s.Parts[WholeTable].Fill, s.Parts[OddRows].Fill; w != fill(tt.cells) || o != fill(tt.odd) || s.Parts[OddColumns].Fill != o {
			t.Errorf("%s: cells %+v, odd rows %+v", tt.name, w, o)
		}
		for _, part := range []TablePart{HeaderRow, TotalRow, FirstColumn, LastColumn} {
			if f := s.Parts[part]; f.Fill != fill(tt.header) || f.Run != (RunFormat{Bold: Some(true), Color: white}) {
				t.Errorf("%s: part %d is %+v", tt.name, part, f)
			}
		}
		if h, o := s.Parts[HeaderRow].Lines[BottomLine], s.Parts[TotalRow].Lines[TopLine]; h != Some(Border{Style: BorderThick, Color: white.Value}) || o != h {
			t.Errorf("%s: lines %+v under the header, %+v over the total", tt.name, h, o)
		}
	}
	for _, name := range []string{"", "Grid Table 4 Accent 7", "Grid Table 5", "Medium Style 2 - Accent 7", "Medium Style 3"} {
		if s := BuiltinTableStyle(name); s != nil {
			t.Errorf("%q is a ready-made style, %q", name, s.Name)
		}
	}
}

// What shows of a format under another is what the other does not set, and
// what is left of one without another is what it changes.
func TestFormatUnder(t *testing.T) {
	t.Parallel()

	f := RunFormat{Font: "Arial", Size: Some(int64(1)), Bold: Some(true), Underline: Some(UnderlineSingle)}
	top := RunFormat{Font: "Calibri", Bold: Some(true), Italic: Some(true)}
	if got, want := f.Under(top), (RunFormat{Size: Some(int64(1)), Underline: Some(UnderlineSingle)}); got != want {
		t.Errorf("run format %+v, want %+v", got, want)
	}
	p := ParagraphFormat{Align: Some(AlignRight), SpaceAfter: Some(int64(3))}
	if got, want := p.Under(ParagraphFormat{Align: Some(AlignLeft)}), (ParagraphFormat{SpaceAfter: Some(int64(3))}); got != want {
		t.Errorf("paragraph format %+v, want %+v", got, want)
	}
	// Every field counts: a format without itself is empty.
	full, fullP := filled(RunFormat{}), filled(ParagraphFormat{})
	if got := full.Minus(full); got != (RunFormat{}) {
		t.Errorf("a run format without itself leaves %+v", got)
	}
	if got := fullP.Minus(fullP); got != (ParagraphFormat{}) {
		t.Errorf("a paragraph format without itself leaves %+v", got)
	}
	if got := (RunFormat{}).Overlay(full); got != full {
		t.Errorf("a run format over none gives %+v, want %+v", got, full)
	}
	if got := (ParagraphFormat{}).Overlay(fullP); got != fullP {
		t.Errorf("a paragraph format over none gives %+v, want %+v", got, fullP)
	}
}

// filled returns v, a struct of strings and of values that may be set, with
// all of them set.
func filled[T any](v T) T {
	s := reflect.ValueOf(&v).Elem()
	for i := range s.NumField() {
		if f := s.Field(i); f.Kind() == reflect.String {
			f.SetString("x")
		} else {
			f.FieldByName("Set").SetBool(true)
		}
	}
	return v
}
