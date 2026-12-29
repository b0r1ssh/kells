package model

import (
	"reflect"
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
	mine := wb.FormatID(CellFormat{Bold: Some(false), Size: Some(int64(20)), Fill: Some(Color(6)), Bottom: red})
	sh := &Sheet{Tables: []*SheetTable{{Name: "T", Style: "S", Range: CellRange{1, 1, 3, 1}, Columns: make([]SheetColumn, 1)}}}
	sh.SetCell(1, Cell{Col: 1, Type: NumberCell, Number: 1, Format: mine})
	sh.SetCell(1, Cell{Col: 2, Type: NumberCell, Number: 2})
	wb.Sheets = []*Sheet{sh, {Name: "other"}}

	got := wb.Drawn()
	if got == wb || got.Sheets[1] != wb.Sheets[1] || len(wb.Formats) != 1 || sh.Cell(1, 1).Format != mine || sh.Cell(2, 1) != nil {
		t.Fatalf("the workbook changed: %+v", sh.Rows)
	}
	bold, text, thin := Some(true), Some(Color(2)), line(3)
	for row, want := range map[int]CellFormat{
		1: {Bold: Some(false), Size: Some(int64(20)), Color: text, Fill: Some(Color(6)), Top: thin, Left: thin, Right: thin, Bottom: red},
		2: {Bold: bold, Color: text, Fill: Some(Color(1)), Left: thin, Right: thin, Bottom: line(4)}, // under the red line
		3: {Bold: bold, Color: text, Fill: Some(Color(1)), Left: thin, Right: thin, Top: line(4), Bottom: thin},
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
