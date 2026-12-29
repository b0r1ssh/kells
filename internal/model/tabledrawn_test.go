package model

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// partFills is a table style whose parts fill their cells with a color of
// their own, their place from 1 on.
func partFills(parts ...TablePart) *TableStyle {
	s := &TableStyle{Name: "S"}
	for _, p := range parts {
		s.Parts[p].Fill = fill(Color(p) + 1)
	}
	return s
}

// The parts of the table of a sheet, as Excel lays them: the stripes, of rows
// over those of columns, count all its rows of data and all its columns.
func TestSheetLooks(t *testing.T) {
	t.Parallel()

	all := []TablePart{WholeTable, OddRows, EvenRows, OddColumns, EvenColumns, FirstColumn, LastColumn, HeaderRow, TotalRow,
		TopLeftCell, TopRightCell, BottomLeftCell, BottomRightCell}
	on := TableLook{HeaderRow: true, TotalRow: true, FirstColumn: true, LastColumn: true, BandedRows: true, BandedColumns: true}
	bands := partFills(WholeTable, OddColumns, EvenColumns, HeaderRow, TotalRow)
	bands.Parts[OddColumns].Band = 2
	for _, tt := range []struct {
		name  string
		style *TableStyle
		look  TableLook
		want  string // the part whose fill each cell shows, row by row
	}{
		{"all", partFills(all...), on, "1hh2 FrrL FRRL FrrL 3tt4"},
		{"no corners", partFills(all[:9]...), on, "hhhh FrrL FRRL FrrL tttt"},
		{"columns alone", partFills(WholeTable, OddColumns, EvenColumns, HeaderRow, TotalRow), on, "hhhh cCcC cCcC cCcC tttt"},
		{"first column over the bands", partFills(WholeTable, OddColumns, EvenColumns, FirstColumn), on, "FTTT FCcC FCcC FCcC FTTT"},
		{"bands of two columns", bands, on, "hhhh ccCc ccCc ccCc tttt"},
		{"no header nor total", partFills(all...), TableLook{BandedRows: true}, "rrrr RRRR rrrr RRRR rrrr"},
		{"nothing on", partFills(all...), TableLook{}, "TTTT TTTT TTTT TTTT TTTT"},
	} {
		table := &SheetTable{Style: "s", Range: CellRange{3, 2, 7, 5}, Look: tt.look}
		l := TableStyles{tt.style}.Index().SheetLooks(table)
		rows := make([]string, 0, 5)
		for row := range 5 {
			var b strings.Builder
			for col := range 4 {
				b.WriteByte("-TrRcCFLht1234"[l.Cell(row, col).Fill.Color])
			}
			rows = append(rows, b.String())
		}
		if got := strings.Join(rows, " "); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
	if l := (TableStyles{}).Index().SheetLooks(&SheetTable{Style: "S"}); l.Cell(0, 0) != (CellLook{}) {
		t.Error("a table without style has a look")
	}
}

// The lines of the parts of the table of a sheet, as Excel draws them: the one of
// the highest part that says something of the place shows there, whatever its
// width, and none shows where this part takes it off.
func TestSheetLines(t *testing.T) {
	t.Parallel()

	all := &TableStyle{Name: "S"}
	for part := range all.Parts {
		for i := range PartLines {
			all.Parts[part].Lines[i] = Some(line(Color(part) + 1))
		}
	}
	some := &TableStyle{Name: "S"}
	some.Parts[WholeTable].Lines = all.Parts[WholeTable].Lines
	some.Parts[EvenRows].Lines[TopLine] = Some(line(Color(EvenRows) + 1))
	some.Parts[LastColumn].Lines[LeftLine] = Some(line(Color(LastColumn) + 1))
	for i := range PartLines {
		some.Parts[HeaderRow].Lines[i] = Some(Border{})
	}
	look := TableLook{HeaderRow: true, TotalRow: true, FirstColumn: true, LastColumn: true, BandedRows: true, BandedColumns: true}
	for _, tt := range []struct {
		style                *TableStyle
		horizontal, vertical string // those of each row, "-" for none
	}{
		{all, "1hh2 1hh2 FRRL FRRL 3tt4 3tt4", "11h22 FFrLL FFRLL FFrLL 33t44"},
		{some, "---- ---- RRRR TTTT TTTT TTTT", "----- TTTLT TTTLT TTTLT TTTLT"},
	} {
		l := TableStyles{tt.style}.Index().SheetLooks(&SheetTable{Style: "S", Range: CellRange{3, 2, 7, 5}, Look: look})
		const rows, columns = 5, 4
		// The lines above the cells of a row, then those below the last one, and
		// those on the left of the cells of a row, then the one on their right.
		var horizontal, vertical [rows + 1][columns + 1]byte
		put := func(to *byte, b Border) {
			if letter := "-TrRcCFLht1234"[b.Color]; *to == 0 {
				*to = letter
			} else if *to != letter {
				t.Errorf("two cells have the lines %c and %c along the side they share", *to, letter)
			}
		}
		for row := range rows {
			for col := range columns {
				sides := l.Cell(row, col).Sides
				put(&horizontal[row][col], sides[TopLine])
				put(&horizontal[row+1][col], sides[BottomLine])
				put(&vertical[row][col], sides[LeftLine])
				put(&vertical[row][col+1], sides[RightLine])
			}
		}
		var h, v strings.Builder
		for row := range rows + 1 {
			h.WriteString(" " + string(horizontal[row][:columns]))
			if row < rows {
				v.WriteString(" " + string(vertical[row][:]))
			}
		}
		if h, v := h.String()[1:], v.String()[1:]; h != tt.horizontal || v != tt.vertical {
			t.Errorf("lines %s and %s, want %s and %s", h, v, tt.horizontal, tt.vertical)
		}
	}
}

// A cell shows the format it has itself over that of the table, and the line of
// the one across a side over that of the table there.
func TestDrawnSheetTables(t *testing.T) {
	t.Parallel()

	s := &TableStyle{Name: "S"}
	s.Parts[WholeTable] = PartFormat{Fill: fill(1), Run: RunFormat{Bold: Some(true), Color: Some(Color(2)), Font: "Arial", Size: Some(int64(9))},
		Paragraph: ParagraphFormat{Align: Some(AlignRight)}}
	for i := range 4 {
		s.Parts[WholeTable].Lines[i] = Some(line(3))
	}
	s.Parts[WholeTable].Lines[RowLine] = Some(line(4))
	red := Border{Style: BorderThick, Color: 5}
	wb := &Workbook{File: File{TableStyles: TableStyles{s}}}
	mine := wb.FormatID(CellFormat{Bold: Some(false), Size: Some(int64(20)), Align: Some(AlignCenter), Fill: Some(Color(6)), Bottom: red})
	sh := &Sheet{Tables: []*SheetTable{{Name: "T", Style: "S", Range: CellRange{1, 1, 3, 1}, Columns: make([]SheetColumn, 1)}}}
	sh.SetCell(1, Cell{Col: 1, Type: NumberCell, Number: 1, Format: mine})
	sh.SetCell(1, Cell{Col: 2, Type: NumberCell, Number: 2})
	wb.Sheets = []*Sheet{sh, {Name: "other"}}

	got := wb.Drawn()
	if got == wb || got.Sheets[1] != wb.Sheets[1] || len(wb.Formats) != 1 || sh.Cell(1, 1).Format != mine || sh.Cell(2, 1) != nil {
		t.Fatalf("the workbook changed: %+v", sh.Rows)
	}
	size, bold, text, right, thin := Some(int64(9)), Some(true), Some(Color(2)), Some(AlignRight), line(3)
	for row, want := range map[int]CellFormat{
		1: {Font: "Arial", Size: Some(int64(20)), Bold: Some(false), Color: text, Align: Some(AlignCenter), Fill: Some(Color(6)),
			Top: thin, Left: thin, Right: thin, Bottom: red},
		2: {Font: "Arial", Size: size, Bold: bold, Color: text, Align: right, Fill: Some(Color(1)), Left: thin, Right: thin, Bottom: line(4)}, // under the red line
		3: {Font: "Arial", Size: size, Bold: bold, Color: text, Align: right, Fill: Some(Color(1)), Left: thin, Right: thin, Top: line(4), Bottom: thin},
	} {
		if f := got.Format(got.Sheets[0].Cell(row, 1).Format); f != want {
			t.Errorf("row %d\n%+v\nwant\n%+v", row, f, want)
		}
	}
	if c := got.Sheets[0].Cell(1, 2); c.Format != 0 {
		t.Errorf("a cell out of the table has the format %+v", got.Format(c.Format))
	}

	// Without a style, nothing to draw; in place, the same.
	sh.Tables[0].Style = ""
	if wb.Drawn() != wb {
		t.Error("a workbook without styled table is copied")
	}
	sh.Tables[0].Style = "S"
	wb.DrawTable(sh, sh.Tables[0])
	for i, r := range sh.Rows {
		for j, c := range r.Cells {
			if f := wb.Format(c.Format); !reflect.DeepEqual(f, got.Format(got.Sheets[0].Rows[i].Cells[j].Format)) {
				t.Errorf("drawn in place, the cell at %d, %d has %+v", r.Index, c.Col, f)
			}
		}
	}
}

// The format a cell shows is the one it is drawn with, whatever its row, its
// column and the cells beside it set.
func TestDrawnAt(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(1, 45))
	odds := func(n int) bool { return rnd.IntN(n) == 0 }
	border := func() Border {
		if odds(3) {
			return Border{}
		}
		return Border{Style: BorderStyle(1 + rnd.IntN(2)), Color: Color(rnd.IntN(9))}
	}
	for n := range 200 {
		style := &TableStyle{Name: "S"}
		for part := range style.Parts {
			f := &style.Parts[part]
			f.Band = rnd.IntN(3)
			if odds(2) {
				f.Fill = Some(CellFill{Filled: odds(2), Color: Color(part)})
				f.Run.Bold = Some(odds(2))
			}
			for i := range f.Lines {
				if odds(3) {
					f.Lines[i] = Some(border())
				}
			}
		}
		wb := &Workbook{File: File{TableStyles: TableStyles{style}}}
		format := func() uint32 {
			f := CellFormat{Italic: Some(true)}
			for _, side := range f.sides() {
				if odds(4) {
					*side = border()
				}
			}
			if odds(3) {
				f.Fill = Some(Color(100))
			}
			return wb.FormatID(f)
		}
		sh := &Sheet{}
		for _, name := range []string{"S", "s", ""} {
			top, left := 1+7*len(sh.Tables), rnd.IntN(3)
			sh.Tables = append(sh.Tables, &SheetTable{Style: name, Range: CellRange{top, left, top + 2 + rnd.IntN(4), left + rnd.IntN(4)},
				Look: TableLook{HeaderRow: odds(2), TotalRow: odds(2), FirstColumn: odds(2), LastColumn: odds(2), BandedRows: odds(2), BandedColumns: odds(2)}})
		}
		const rows, columns = 24, 9
		for row := range rows {
			if odds(3) {
				continue // a row without cells
			}
			for col := range columns {
				if odds(2) {
					sh.SetCell(row, Cell{Col: col, Type: NumberCell, Format: format()})
				}
			}
			if odds(4) {
				sh.TouchRow(row).Format = format()
			}
		}
		sh.Columns = []Column{{Index: 1, Format: format()}}
		wb.Sheets = []*Sheet{sh}

		formats := slices.Clone(wb.Formats)
		drawn := wb.Drawn()
		for row := range rows {
			for col := range columns {
				got, want := wb.DrawnAt(sh, row, col), drawn.Format(drawn.Sheets[0].FormatAt(row, col))
				if drawn.Sheets[0].Cell(row, col) == nil { // whose text, if it had one, would show otherwise
					got.SetRun(want.Run())
				}
				if got != want {
					t.Fatalf("workbook %d: the cell at %d, %d shows\n%+v\nand is drawn as\n%+v", n, row, col, got, want)
				}
			}
		}
		if !slices.Equal(wb.Formats, formats) {
			t.Fatalf("workbook %d has other formats once its cells are asked for theirs", n)
		}
	}
}

// Drawn, tables add no more cells than a workbook may hold, and none where their
// style shows nothing.
func TestCellsForStyles(t *testing.T) {
	t.Parallel()

	wb := &Workbook{File: File{TableStyles: TableStyles{partFills(HeaderRow, TotalRow)}}}
	sh := &Sheet{}
	sh.SetCell(2, Cell{Col: 2})
	table := &SheetTable{Style: "S", Range: CellRange{2, 1, 5, 3}, Look: TableLook{HeaderRow: true, TotalRow: true}}
	for left, want := range map[int][]CellRange{
		100: {{2, 1, 2, 1}, {2, 3, 2, 3}, {5, 1, 5, 3}},
		10:  {{2, 1, 2, 1}, {2, 3, 2, 3}, {5, 1, 5, 2}},
		1:   {{2, 1, 2, 1}},
	} {
		d := wb.newTableDrawer()
		d.left = left
		if got := d.bare(nil, sh, table.Range, d.styles.SheetLooks(table)); !slices.Equal(got, want) {
			t.Errorf("with %d cells left, a table adds %v, want %v", left, got, want)
		}
	}
}
