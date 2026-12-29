package model

import (
	"reflect"
	"testing"
)

// What PowerPoint shows of six tables of five rows and columns, whose merged
// cells are in several parts of their style: a letter for the fill of each
// cell, then for the line above and on the left of each, "." for none.
func TestSlideLooks(t *testing.T) {
	t.Parallel()

	fills := map[byte]Color{'w': 0xFFFFFF, 'e': 0xE0E0E0, 'y': 0xFFF2CC, 'g': 0xC5E0B4, 'p': 0xD9C3EC, 'b': 0xBDD7EE, 'o': 0xF8CBAD}
	lines := map[byte]Color{'-': 0x808080, 'G': 0x548235, 'P': 0x7030A0, 'B': 0x0070C0, 'O': 0xC55A11}
	s := &TableStyle{Name: "Parts"}
	for part, letter := range map[TablePart]byte{WholeTable: 'w', OddRows: 'e', OddColumns: 'y', FirstColumn: 'g', LastColumn: 'p', HeaderRow: 'b', TotalRow: 'o'} {
		s.Parts[part].Fill = fill(fills[letter])
	}
	for i := range s.Parts[WholeTable].Lines {
		s.Parts[WholeTable].Lines[i] = Some(line(lines['-']))
	}
	// The one line each has is that on the side of the rest of the table.
	for part, letter := range map[TablePart]byte{FirstColumn: 'G', LastColumn: 'P', HeaderRow: 'B', TotalRow: 'O'} {
		inner, _ := part.Inner()
		s.Parts[part].Lines[inner] = Some(line(lines[letter]))
	}
	ends := TableLook{HeaderRow: true, TotalRow: true, FirstColumn: true, LastColumn: true}
	for _, tt := range []struct {
		name        string
		look        TableLook
		merges      []CellRange // top, left, bottom, right
		fills       [5]string
		above, left []string
	}{
		{
			"two cells merged", ends, []CellRange{{0, 1, 0, 2}, {1, 3, 1, 4}, {3, 1, 4, 1}, {3, 3, 4, 4}, {2, 0, 3, 0}},
			[5]string{"bbbbb", "gwwpp", "gwwwp", "gowoo", "ooooo"},
			[]string{"-----", "BBBBB", "---P-", ".O-OO", "O.O..", "-----"},
			[]string{"-G.-P-", "-G-P.-", "-G--P-", "-OOO.-", "-G-P.-"},
		},
		{
			"cells merged across parts", ends, []CellRange{{0, 1, 1, 1}, {2, 0, 2, 1}, {3, 0, 4, 0}, {0, 4, 1, 4}, {3, 3, 3, 4}},
			[5]string{"bbbbb", "gbwwb", "ggwwp", "owwpp", "ooooo"},
			[]string{"-----", "B.BB.", "-B--B", "OG-P-", ".OOOO", "-----"},
			[]string{"-G--P-", "-BB-B-", "-.G-P-", "-O-P.-", "-G--P-"},
		},
		{
			"a column of one cell", ends, []CellRange{{0, 2, 4, 2}, {1, 0, 2, 0}, {2, 4, 4, 4}},
			[5]string{"bbbbb", "gwbwp", "gwbwo", "gwbwo", "ooboo"},
			[]string{"--O--", "BB.BB", ".-.-O", "--.-.", "OO.O.", "--B--"},
			[]string{"-GOOP-", "-GBBP-", "-GBBO-", "-GBBO-", "-GBBP-"},
		},
		{
			"a row of one cell", ends, []CellRange{{2, 0, 2, 4}, {4, 0, 4, 1}, {0, 3, 0, 4}, {4, 3, 4, 4}},
			[5]string{"bbbbb", "gwwwp", "ggggg", "gwwwp", "ooooo"},
			[]string{"-----", "BBBBB", "PGGGG", "PGGGG", "OOOOO", "-----"},
			[]string{"-G-P.-", "-G--P-", "P....G", "-G--P-", "-.GP.-"},
		},
		{
			"banded rows", TableLook{BandedRows: true}, []CellRange{{0, 1, 1, 1}, {1, 2, 2, 2}, {2, 3, 4, 3}},
			[5]string{"eeeee", "wewww", "eewee", "wwwew", "eeeee"},
			[]string{"-----", "-.---", "--.--", "---.-", "---.-", "-----"},
			[]string{"------", "------", "------", "------", "------"},
		},
		{
			"banded columns", TableLook{BandedColumns: true}, []CellRange{{0, 0, 0, 1}, {1, 1, 1, 2}, {2, 2, 2, 4}},
			[5]string{"yyywy", "ywwwy", "ywyyy", "ywywy", "ywywy"},
			[]string{"-----", "-----", "-----", "-----", "-----", "-----"},
			[]string{"-.----", "--.---", "---..-", "------", "------"},
		},
	} {
		tb := grid(5, 5)
		tb.Style, tb.Look, tb.Merges = "parts", tt.look, tt.merges
		index := TableStyles{s}.SlideIndex()
		looks := index.Looks(tb)
		border := func(letter byte) Border {
			if letter == '.' {
				return Border{}
			}
			return line(lines[letter])
		}
		for r := range tb.Cells {
			for c := range tb.Cells[r] {
				got := looks.Cell(r, c)
				if one := index.Look(tb, r, c); one != got {
					t.Errorf("%s: cell %d, %d alone is %+v, not %+v", tt.name, r, c, one, got)
				}
				m, want := looks.Span(r, c), [4]Border{border(tt.above[r][c]), border(tt.left[r][c]), border(tt.above[r+1][c]), border(tt.left[r][c+1])}
				if got.Sides != want {
					t.Errorf("%s: the sides of cell %d, %d are %+v, want %+v", tt.name, r, c, got.Sides, want)
				}
				if f := looks.Cell(m.Top, m.Left).Fill; f != (CellFill{Filled: true, Color: fills[tt.fills[r][c]]}) {
					t.Errorf("%s: cell %d, %d is filled with %06X, want %c", tt.name, r, c, f.Color, tt.fills[r][c])
				}
			}
		}
	}
}

// The parts the cells of a table of five rows and columns are in: the number of
// the last one of each, in the order they go over each other, and the lines
// between them, those that bands turn to each other.
func TestSlideParts(t *testing.T) {
	t.Parallel()

	s := &TableStyle{Name: "Parts"}
	for part := range TableParts {
		s.Parts[part].Fill = fill(Color(part))
	}
	for part, first := range map[TablePart]Color{OddRows: 10, EvenRows: 20} {
		s.Parts[part].Lines[TopLine], s.Parts[part].Lines[BottomLine] = Some(line(first)), Some(line(first+1))
	}
	const (
		o, e        = Color(OddRows), Color(EvenRows)
		p, q        = Color(OddColumns), Color(EvenColumns)
		first, last = Color(FirstColumn), Color(LastColumn)
		head, total = Color(HeaderRow), Color(TotalRow)
	)
	for _, tt := range []struct {
		name  string
		look  TableLook
		lacks []TablePart // those the style leaves out
		want  [5][5]Color
		above [6]Color // the line above each row, then the last one; 0 for none
	}{
		{"all of them", TableLook{true, true, true, true, true, true}, nil, [5][5]Color{
			{Color(TopLeftCell), head, head, head, Color(TopRightCell)},
			{first, p, q, p, last},
			{first, p, q, p, last},
			{first, p, q, p, last},
			{Color(BottomLeftCell), total, total, total, Color(BottomRightCell)},
		}, [6]Color{0, 10, 20, 21, 11, 0}},
		{"rows", TableLook{HeaderRow: true, BandedRows: true}, nil, [5][5]Color{
			{head, head, head, head, head}, {o, o, o, o, o}, {e, e, e, e, e}, {o, o, o, o, o}, {e, e, e, e, e},
		}, [6]Color{0, 10, 20, 21, 20, 21}},
		{"a total row", TableLook{TotalRow: true, BandedRows: true}, nil, [5][5]Color{
			{o, o, o, o, o}, {e, e, e, e, e}, {o, o, o, o, o}, {e, e, e, e, e}, {total, total, total, total, total},
		}, [6]Color{10, 20, 21, 20, 21, 0}},
		{"columns", TableLook{LastColumn: true, BandedColumns: true}, nil, [5][5]Color{
			{p, q, p, q, last}, {p, q, p, q, last}, {p, q, p, q, last}, {p, q, p, q, last}, {p, q, p, q, last},
		}, [6]Color{}},
		{"rows without ends", TableLook{true, true, true, true, true, false}, []TablePart{HeaderRow, TotalRow}, [5][5]Color{
			{first, o, o, o, last}, {first, e, e, e, last}, {first, o, o, o, last}, {first, e, e, e, last}, {first, o, o, o, last},
		}, [6]Color{10, 20, 21, 20, 21, 11}},
		{"columns without ends", TableLook{true, true, true, true, false, true}, []TablePart{FirstColumn, LastColumn}, [5][5]Color{
			{head, head, head, head, head}, {p, q, p, q, p}, {p, q, p, q, p}, {p, q, p, q, p}, {total, total, total, total, total},
		}, [6]Color{}},
	} {
		s := *s
		for part := range TableParts {
			s.Undefined[part] = true // which those with a format are not
		}
		for _, part := range tt.lacks {
			s.Parts[part] = PartFormat{}
		}
		tb := grid(5, 5)
		tb.Style, tb.Look = "parts", tt.look
		looks := TableStyles{&s}.SlideIndex().Looks(tb)
		for r := range tb.Cells {
			for c := range tb.Cells[r] {
				got := looks.Cell(r, c)
				if got.Fill.Color != tt.want[r][c] {
					t.Errorf("%s: cell %d, %d is of part %d, want %d", tt.name, r, c, got.Fill.Color, tt.want[r][c])
				}
				if a, b := got.Sides[TopLine].Color, got.Sides[BottomLine].Color; a != tt.above[r] || b != tt.above[r+1] {
					t.Errorf("%s: cell %d, %d is between the lines %d and %d, want %d and %d", tt.name, r, c, a, b, tt.above[r], tt.above[r+1])
				}
			}
		}
	}
}

// A row or a column at an end that a style leaves out is as the others, unless
// the style, or the one it is based on, gives it a format.
func TestLacks(t *testing.T) {
	t.Parallel()

	base, s := &TableStyle{Name: "Base"}, &TableStyle{Name: "Style", BasedOn: "Base"}
	base.Parts[TotalRow].Fill, s.Parts[FirstColumn].Fill = fill(1), fill(2)
	for _, part := range []TablePart{HeaderRow, TotalRow, FirstColumn} {
		s.Undefined[part] = true
	}
	index := TableStyles{base, s}.SlideIndex()
	for part, want := range map[TablePart]bool{HeaderRow: true, TotalRow: false, FirstColumn: false, LastColumn: false} {
		if got := index.Lacks(s, part); got != want {
			t.Errorf("the style lacks part %d: %v, want %v", part, got, want)
		}
	}
}

// shownSides returns the lines a slide shows along the sides of the cells of
// tb, which has no style.
func shownSides(tb *Table) func(row, col int) [4]Border {
	borders := TableIndex{}.Looks(tb).newBorders()
	for r, row := range tb.Cells {
		for c, cell := range row {
			borders.keep(r, c, cell.Show(CellLook{}))
		}
	}
	return func(row, col int) (sides [4]Border) {
		for side := range sides {
			sides[side] = borders.line(row, col, side)
		}
		return sides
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
		shown := shownSides(tb)
		for _, cell := range []struct {
			row, col int
			want     [4]Border // top, left, bottom, right
		}{
			{0, 0, [4]Border{line(BorderThin, 7), line(BorderThin, 8), tt.want, tt.want}},
			{0, 1, [4]Border{LeftLine: tt.want}},
			{1, 0, [4]Border{TopLine: tt.want}},
			{1, 1, [4]Border{}},
		} {
			if got := shown(cell.row, cell.col); got != cell.want {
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
	shown := shownSides(tb)
	for r, want := range []Border{right, left} {
		if a, b := shown(r, 0)[RightLine], shown(r, 1)[LeftLine]; a != want || b != want {
			t.Errorf("beside a merged cell, row %d shows %+v and %+v, want %+v", r, a, b, want)
		}
	}
}

// The cells of a slide's table set what a program that shows other looks lacks.
func TestFitSlideTable(t *testing.T) {
	t.Parallel()

	thin, thick := line(1), Border{Style: BorderThick, Color: 2}
	red := RunFormat{Color: Some(Color(3))}
	text := &Paragraph{Format: ParagraphFormat{SpaceAfter: Some(int64(9))}, Runs: []*Run{{Text: "a"}, {Text: "b", Format: red}}}
	tb := grid(3, 1)
	tb.Style, tb.Cells[0][0].Paragraphs, tb.Cells[1][0].Fill = "S", []*Paragraph{text}, fill(4)
	want := []CellLook{
		{Fill: fill(1).Value, Sides: [4]Border{BottomLine: thick}, Run: RunFormat{Bold: Some(true)}, Paragraph: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some(int64(5))}},
		{Fill: fill(1).Value, Sides: [4]Border{BottomLine: thin}},
		{Paragraph: ParagraphFormat{Align: Some(AlignRight)}},
	}
	have := []CellLook{
		{Fill: fill(1).Value, Sides: [4]Border{BottomLine: thin}, Run: RunFormat{Italic: Some(true), Size: Some(int64(5))}},
		{Sides: [4]Border{TopLine: thin}, Run: RunFormat{Font: BodyFont.Name()}},
		{Sides: [4]Border{TopLine: thin}},
	}
	of := func(looks []CellLook) func(row, col int) CellLook {
		return func(row, _ int) CellLook { return looks[row] }
	}
	got := FitSlideTable(tb, nil, of(want), of(have))
	// Both cells set the thick line, though the second is to have none there,
	// and neither the thin one, which shows all the same. The text loses what
	// it should not have, for what it has without a style.
	run := RunFormat{Bold: Some(true), Italic: Some(false), Size: Some(int64(18 * Point))}
	fitted := [][]TableCell{
		{{Bottom: Some(thick), Paragraphs: []*Paragraph{{
			Format: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some(int64(9))},
			Runs:   []*Run{{Text: "a", Format: run}, {Text: "b", Format: run.Overlay(red)}},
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
	if same := FitSlideTable(tb, nil, of(want), of(want)); !reflect.DeepEqual(same, tb) {
		t.Errorf("a table that shows as it should sets\n%+v", same.Cells)
	}

	// What a cell sets only over the look wanted, which the other look gives
	// it, it sets no more; what it sets as both looks have it stays.
	bold := RunFormat{Bold: Some(true)}
	own := func(f ParagraphFormat, run RunFormat, c TableCell) TableCell {
		c.Paragraphs = []*Paragraph{{Format: f, Runs: []*Run{{Text: "a", Format: run}}}}
		return c
	}
	look := CellLook{Fill: fill(4).Value, Sides: [4]Border{RightLine: thin}, Paragraph: ParagraphFormat{Align: Some(AlignRight)}, Run: red}
	set := own(look.Paragraph, red.Overlay(bold), TableCell{Fill: fill(4), Right: Some(thin)})
	tb = grid(2, 1)
	tb.Cells[0][0], tb.Cells[1][0] = set, set
	got = FitSlideTable(tb, nil, of([]CellLook{{}, look}), of([]CellLook{look, look}))
	if fitted := [][]TableCell{{own(ParagraphFormat{}, bold, TableCell{})}, {set}}; !reflect.DeepEqual(got.Cells, fitted) {
		t.Errorf("cells\n%+v\nwant\n%+v", got.Cells, fitted)
	}

	// Merged cells set all the lines along a side, or none: here those of two
	// rows, each of which shares some with the next.
	tb = grid(3, 4)
	tb.Merges = []CellRange{{0, 0, 0, 1}, {0, 2, 0, 3}, {1, 1, 1, 2}}
	tb.Cells[1][0].Top = Some(thin)
	none := func(int, int) CellLook { return CellLook{} }
	got = FitSlideTable(tb, nil, none, none)
	fitted = grid(3, 4).Cells
	for c := range 4 {
		fitted[0][c].Bottom, fitted[1][c].Top = Some(Border{}), Some(Border{})
	}
	fitted[0][0].Bottom, fitted[1][0].Top = Some(thin), Some(thin)
	if !reflect.DeepEqual(got.Cells, fitted) {
		t.Errorf("merged cells\n%+v\nwant\n%+v", got.Cells, fitted)
	}
}

// A style takes what its parts do not set from those of its base, a loop of
