package kells

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// shadedWorkbook returns a workbook whose columns B to D are yellow and
// whose row 3 is bold, with cells of their formats, of others, and of the
// default one among them.
func shadedWorkbook(t *testing.T, format Format) *Workbook {
	t.Helper()
	wb, _ := NewWorkbook(format)
	s, _ := wb.AddSheet("S")
	yellow := wb.model.FormatID(model.CellFormat{Fill: model.Some[model.Color](0xFFFF00)})
	bold := wb.model.FormatID(model.CellFormat{Bold: model.Some(true), NumFmt: "0.00"})
	s.model.Columns = []model.Column{{Index: 1, Format: yellow}, {Index: 2, Format: yellow, Width: 1440000}, {Index: 3, Format: yellow, Hidden: true}}
	s.model.TouchRow(2).Format = bold
	check(t, s.SetCellText("A1", "plain"))
	check(t, s.SetCellText("B1", "yellow"))
	check(t, s.SetCellNumber("B3", 3)) // bold, as rows come first
	for _, ref := range []string{"C1", "C2", "C3"} {
		r, _ := s.Range(ref)
		r.ClearFormat() // C2 and C3 hold nothing else
	}
	check(t, s.SetCellText("C1", "cleared"))
	m, _ := s.Range("B5:C6")
	check(t, m.Merge())
	return wb
}

// formatsAt returns the formats of the cells of the corner of s, those of
// cells it does not hold included.
func formatsAt(wb *Workbook, s *model.Sheet) [8][6]model.CellFormat {
	var out [8][6]model.CellFormat
	for row := range out {
		for col := range out[row] {
			out[row][col] = wb.model.Format(s.FormatAt(row, col))
		}
	}
	return out
}

func TestRowColumnFormats(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		wb := shadedWorkbook(t, format)
		sh := wb.model.Sheets[0]
		yellow, bold := wb.model.Format(1), wb.model.Format(2)
		for at, want := range map[[2]int]model.CellFormat{
			{0, 0}: {}, {0, 1}: yellow, {0, 2}: {}, {1, 1}: yellow, {1, 2}: {}, {1, 3}: yellow, {1, 4}: {},
			{2, 0}: bold, {2, 1}: bold, {2, 2}: {}, {2, 5}: bold, {7, 3}: yellow,
		} {
			if got := wb.model.Format(sh.FormatAt(at[0], at[1])); got != want {
				t.Errorf("format at %v: %+v, want %+v", at, got, want)
			}
		}
		read := resaved(t, wb)
		if got, want := formatsAt(read, read.model.Sheets[0]), formatsAt(wb, sh); got != want {
			t.Errorf("%v: formats read\n%+v, want\n%+v", format, got, want)
		}
		r := read.model.Sheets[0]
		if len(r.Columns) != 3 || r.Columns[0].Width != 0 || !near(r.Columns[1].Width, 1440000) || !r.Columns[2].Hidden || read.model.Format(r.Row(2).Format) != bold {
			t.Errorf("%v: columns %+v, row 3 %+v", format, r.Columns, r.Row(2))
		}
		// The formats stay those of the columns and rows, not of cells.
		if got, want := len(r.Row(0).Cells), 3; got != want {
			t.Errorf("%v: %d cells in row 1, want %d", format, got, want)
		}
		again := resaved(t, read)
		if !reflect.DeepEqual(again.model.Sheets[0], r) {
			t.Errorf("%v: once saved again\n%+v, was\n%+v", format, again.model.Sheets[0], r)
		}
	}

	wb := shadedWorkbook(t, Xlsx)
	wantIn(t, written(t, wb), "xl/worksheets/sheet1.xml", `<cols><col min="2" max="2" width="9.140625" style="1"/><col min="3" max="3" width="21.59375" customWidth="1" style="1"/><col min="4" max="4" width="9.140625" style="1" hidden="1"/></cols>`,
		// Cells of no format say so, or LibreOffice gives them that of their column.
		`<c r="C2" s="0"/>`, `<row r="3" s="2" customFormat="1"><c r="B3" s="2"><v>3</v></c><c r="C3" s="0"/></row>`)
	wb.format = Ods
	wantIn(t, written(t, wb), "content.xml", `<table:table-column table:style-name="co0"/><table:table-column table:style-name="co0" table:default-cell-style-name="ce1"/><table:table-column table:style-name="co1" table:default-cell-style-name="ce1"/>`,
		// Rows up to column D, the last one of a format, for LibreOffice.
		`<table:table-cell table:style-name="Default" office:value-type="string"><text:p>cleared</text:p></table:table-cell><table:table-cell/></table:table-row>`,
		`<table:table-cell table:number-columns-repeated="2"/><table:table-cell table:style-name="Default"/><table:table-cell/></table:table-row><table:table-row><table:table-cell table:style-name="ce2"/><table:table-cell table:style-name="ce2" office:value-type="float"`,
		`<table:table-cell table:style-name="Default"/><table:table-cell table:style-name="ce2" table:number-columns-repeated="16381"/></table:table-row>`,
		`<table:table-row table:number-rows-repeated="1048570"><table:table-cell table:number-columns-repeated="4"/></table:table-row></table:table>`)
}

// TestRowColumnFormatsEdited checks that cells added take the format of
// their row or of their column, as typing in Excel gives it.
func TestRowColumnFormatsEdited(t *testing.T) {
	t.Parallel()

	wb := shadedWorkbook(t, Xlsx)
	s := wb.Sheets()[0]
	check(t, s.SetCellText("B8", "new"))
	check(t, s.SetArrayFormula("B9:C9", "A1:B1"))
	b, _ := s.Range("B7:E9")
	if c, ok := b.FillColor(); !ok || c != RGB(0xFF, 0xFF, 0) {
		t.Errorf("B7, which holds nothing, filled with %v, %v", c, ok)
	}
	b.SetItalic(true)
	for ref, filled := range map[string]bool{"B7": true, "B8": true, "B9": true, "C9": true, "E7": false} {
		r, _ := s.Range(ref)
		if _, ok := r.FillColor(); ok != filled {
			t.Errorf("%s filled: %v", ref, ok)
		}
		if on, _ := r.Italic(); !on {
			t.Errorf("%s is not italic", ref)
		}
	}
	check(t, s.RemoveColumnWidth("A:D"))
	if n := len(s.model.Columns); n != 3 || s.model.Columns[1].Width != 0 {
		t.Errorf("columns once their widths are removed %+v", s.model.Columns)
	}
	b.ClearFormat()
	row, _ := s.Range("A3:F3")
	row.ClearFormat()
	for _, ref := range []string{"B7", "D8", "A3", "F3"} {
		r, _ := s.Range(ref)
		if f := r.first(); f != (model.CellFormat{}) {
			t.Errorf("%s once cleared: %+v", ref, f)
		}
	}
	if g, _ := s.Range("G3"); g.first() == (model.CellFormat{}) {
		t.Error("ClearFormat cleared a cell out of the range")
	}
}

// TestReadRowColumnFormats checks what files state that kells does not
// write: a format of a row that is not its own, cells of the default format
// repeated, and rows of a style up to the end of the sheet.
func TestReadRowColumnFormats(t *testing.T) {
	t.Parallel()

	s := readSheet(t, handmadeXlsx(t, `<cols><col min="1" max="16384" width="9.140625" style="1"/></cols><sheetData>`+
		`<row r="1" s="1"><c r="A1"/><c r="B1" s="1"/></row><row r="2" s="0" customFormat="1"/><row r="3" s="1" customFormat="1" ht="30"/></sheetData>`)).model
	if len(s.Columns) != maxCols || s.Columns[0].Format == 0 || s.Columns[0].Width != 0 {
		t.Fatalf("%d columns, the first %+v", len(s.Columns), s.Columns[0])
	}
	if len(s.Rows) != 2 || s.Rows[0].Format != 0 || len(s.Rows[0].Cells) != 1 || s.Rows[0].Cells[0].Format != 0 || s.Rows[1].Format != s.Columns[0].Format {
		t.Errorf("rows %+v", s.Rows)
	}

	style := func(name, color string) string {
		return `<style:style style:name="` + name + `" style:family="table-cell"><style:table-cell-properties xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" fo:background-color="` + color + `"/></style:style>`
	}
	wb := openBook(t, handmadeOds(t, style("ce1", "#ff0000")+style("ce2", "#00ff00"),
		`<table:table table:name="S"><table:table-column table:default-cell-style-name="ce1" table:number-columns-repeated="16384"/>`+
			`<table:table-row><table:table-cell table:style-name="Default" table:number-columns-repeated="2"/><table:table-cell table:number-columns-repeated="16382"/></table:table-row>`+
			`<table:table-row table:number-rows-repeated="2"><table:table-cell/><table:table-cell table:style-name="ce2" table:number-columns-repeated="16383"/></table:table-row>`+
			`<table:table-row table:number-rows-repeated="1048573"><table:table-cell table:style-name="ce2" table:number-columns-repeated="16384"/></table:table-row></table:table>`, ""))
	s = wb.model.Sheets[0]
	got := make([]string, 8)
	for i, at := range [][2]int{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {2, 0}, {2, 9000}, {3, 0}} {
		got[i] = map[uint32]string{0: "none", 0xFF0000: "red", 0x00FF00: "green"}[uint32(wb.model.Format(s.FormatAt(at[0], at[1])).Fill.Value)]
	}
	// The rows up to the end of the sheet keep the format of the columns.
	if want := "none none red red green red green red"; strings.Join(got, " ") != want {
		t.Errorf("fills %v, want %s", got, want)
	}
	if len(s.Rows) != 3 || len(s.Rows[0].Cells) != 2 || len(s.Rows[1].Cells) != 1 {
		t.Errorf("rows %+v", s.Rows)
	}
}
