package kells

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/numfmt"
)

func TestCellTypes(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	sheet, _ := book.AddSheet("Types")
	paris := time.FixedZone("Paris", 3600)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(sheet.SetCellBool("A1", true))
	must(sheet.SetCellBool("B1", false))
	must(sheet.SetCellDate("C1", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)))
	must(sheet.SetCellDate("D1", time.Date(2026, 12, 17, 10, 30, 15, 0, paris)))
	must(sheet.SetCellLink("E1", "site", "https://example.com"))

	for ref, want := range map[string]Cell{
		"A1": {Type: BoolCell, Bool: true},
		"B1": {Type: BoolCell},
		"C1": {Type: DateCell, Time: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)},
		// The clock of the date is kept, not its time zone.
		"D1": {Type: DateCell, Time: time.Date(2026, 12, 17, 10, 30, 15, 0, time.UTC)},
		"E1": {Type: TextCell, Text: "site", Link: "https://example.com"},
	} {
		if got, err := sheet.Cell(ref); err != nil || got != want {
			t.Errorf("Cell(%s) = %+v, %v, want %+v", ref, got, err, want)
		}
	}
	for ref, want := range map[string]string{"A1": "TRUE", "B1": "FALSE", "C1": "2026-12-17", "D1": "2026-12-17 10:30:15", "E1": "site"} {
		if got, _ := sheet.CellText(ref); got != want {
			t.Errorf("CellText(%s) = %q, want %q", ref, got, want)
		}
	}
	// Setting another value drops the hyperlink.
	must(sheet.SetCellText("E1", "plain"))
	if c, _ := sheet.Cell("E1"); c.Link != "" {
		t.Errorf("link kept: %+v", c)
	}

	for name, err := range map[string]error{
		"date before 1900": sheet.SetCellDate("A2", time.Date(1899, 12, 31, 23, 59, 59, 0, time.UTC)),
		"date after 9999":  sheet.SetCellDate("A2", time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)),
		"link no target":   sheet.SetCellLink("A2", "x", ""),
		"bool bad ref":     sheet.SetCellBool("A0", true),
		"link long text":   sheet.SetCellLink("A2", strings.Repeat("x", 32768), "https://example.com"),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if c, _ := sheet.Cell("A2"); c.Type != EmptyCell {
		t.Errorf("refused values set A2: %+v", c)
	}
	if err := sheet.SetCellDate("A2", time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Error(err)
	}
}

func TestDate1904(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Ods)
	sheet, _ := book.AddSheet("Dates")
	if book.Date1904() {
		t.Error("new workbook counts from 1904")
	}
	check(t, sheet.SetCellDate("A1", time.Date(1903, 6, 1, 0, 0, 0, 0, time.UTC)))
	if err := book.SetDate1904(true); err == nil || book.Date1904() {
		t.Error("1904 accepted with a date of 1903")
	}
	check(t, sheet.SetCellNumber("A1", 1))
	if err := book.SetDate1904(true); err != nil || !book.Date1904() {
		t.Fatalf("SetDate1904: %v", err)
	}
	if err := sheet.SetCellDate("A2", time.Date(1903, 12, 31, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Error("date of 1903 accepted in the 1904 system")
	}
	if err := sheet.SetCellDate("A2", time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Error(err)
	}
	if err := book.SetDate1904(false); err != nil || book.Date1904() {
		t.Errorf("SetDate1904(false): %v", err)
	}
}

// TestSerial checks the serial numbers of Excel, with its 29 February 1900.
func TestSerial(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		t        time.Time
		date1904 bool
		want     float64
	}{
		{time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), false, 1},
		{time.Date(1900, 2, 28, 0, 0, 0, 0, time.UTC), false, 59},
		{time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC), false, 61},
		{time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), false, 46373},
		{time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC), false, 46373.75},
		{time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), false, 2958465},
		{time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC), true, 0},
		{time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC), true, 44911.25},
	} {
		if got := numfmt.Serial(tt.t, tt.date1904); got != tt.want {
			t.Errorf("Serial(%v, %v) = %v, want %v", tt.t, tt.date1904, got, tt.want)
		}
	}
}

func TestCellTypesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Xlsx: {
			"xl/workbook.xml": {`<workbookPr date1904="1"/><bookViews>`},
			"xl/worksheets/sheet1.xml": {
				`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`,
				`<c r="A1" t="b"><v>1</v></c><c r="B1" t="b"><v>0</v></c><c r="C1" s="1"><v>44911</v></c><c r="D1" s="2"><v>44911.4375</v></c><c r="E1" t="s"><v>0</v></c>`,
				`</sheetData><hyperlinks><hyperlink ref="E1" r:id="rId1"/></hyperlinks></worksheet>`,
			},
			"xl/worksheets/_rels/sheet1.xml.rels": {`Target="https://example.com/a?b=1&amp;c=2" TargetMode="External"`},
			"xl/styles.xml":                       {`<numFmt numFmtId="164" formatCode="yyyy-mm-dd"/>`, `<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs>`},
		},
		Ods: {"content.xml": {
			`</style:style><number:date-style style:name="N1">`,
			`<style:style style:name="ce1" style:family="table-cell" style:data-style-name="N1"/>`,
			`<office:spreadsheet><table:calculation-settings><table:null-date table:date-value="1904-01-01"/></table:calculation-settings>`,
			`<table:table-cell office:value-type="boolean" office:boolean-value="true"><text:p>TRUE</text:p></table:table-cell>`,
			`<table:table-cell office:value-type="boolean" office:boolean-value="false"><text:p>FALSE</text:p></table:table-cell>`,
			`<table:table-cell table:style-name="ce1" office:value-type="date" office:date-value="2026-12-17"><text:p>2026-12-17</text:p></table:table-cell>`,
			`<table:table-cell table:style-name="ce2" office:value-type="date" office:date-value="2026-12-17T10:30:00"><text:p>2026-12-17 10:30:00</text:p></table:table-cell>`,
			`<table:table-cell office:value-type="string"><text:p><text:a xlink:type="simple" xlink:href="https://example.com/a?b=1&amp;c=2">site</text:a></text:p></table:table-cell>`,
		}},
	}
	for format, parts := range wants {
		book, _ := NewWorkbook(format)
		check(t, book.SetDate1904(true))
		s, _ := book.AddSheet("Types")
		check(t, s.SetCellBool("A1", true))
		check(t, s.SetCellBool("B1", false))
		check(t, s.SetCellDate("C1", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)))
		check(t, s.SetCellDate("D1", time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)))
		check(t, s.SetCellLink("E1", "site", "https://example.com/a?b=1&c=2"))
		var b bytes.Buffer
		if err := book.Write(&b); err != nil {
			t.Fatal(err)
		}
		got, _ := readZip(t, b.Bytes())
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
}

// TestNumbersAlike checks that numbers and dates come back alike from the
// files of both formats, whichever number format shows them, and after one
// is converted to the other: a duration keeps its hours, a date its day.
func TestNumbersAlike(t *testing.T) {
	t.Parallel()

	codes := []string{
		"General", "0.00", "0%", `#,##0.00\ "€"`, "0.00E+00", "# ?/?", "@", "yyyy-mm-dd", "dd/mm/yyyy hh:mm", "mmm yy",
		"h:mm", "h:mm AM/PM", "mm:ss.0", "[h]:mm:ss", "[$-F400]h:mm:ss AM/PM", "[>=100]0;h:mm",
	}
	numbers := []float64{0, 0.5, 1.25, 60.5, -0.25, 1.0 / 3, 46385.75, 1e10}
	dates := []time.Time{time.Date(1904, 1, 2, 3, 4, 5, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 23, 59, 59, 999e6, time.UTC)}
	ref := func(row, col int) string { return string(rune('A'+col)) + strconv.Itoa(row+1) }
	for _, date1904 := range []bool{false, true} {
		read := map[Format]*Workbook{}
		for _, format := range []Format{Xlsx, Ods} {
			wb, err := NewWorkbook(format)
			check(t, err)
			check(t, wb.SetDate1904(date1904))
			sheet, err := wb.AddSheet("Numbers")
			check(t, err)
			for col, code := range codes {
				for row := range len(numbers) + len(dates) {
					if row < len(numbers) {
						check(t, sheet.SetCellNumber(ref(row, col), numbers[row]))
					} else {
						check(t, sheet.SetCellDate(ref(row, col), dates[row-len(numbers)]))
					}
					r, err := sheet.Range(ref(row, col))
					check(t, err)
					check(t, r.SetNumberFormat(code))
				}
			}
			read[format] = savedAs(t, wb, format.String()).(*Workbook)
		}
		for name, wb := range map[string]*Workbook{
			"ods": read[Ods], "xlsx converted to ods": savedAs(t, read[Xlsx], "ods").(*Workbook),
			"ods converted to xlsx": savedAs(t, read[Ods], "xlsx").(*Workbook),
		} {
			for col, code := range codes {
				for row := range len(numbers) + len(dates) {
					want, _ := read[Xlsx].Sheets()[0].Cell(ref(row, col))
					if got, _ := wb.Sheets()[0].Cell(ref(row, col)); got != want {
						t.Errorf("1904 %v: %s of format %q in %s: %+v, want %+v", date1904, ref(row, col), code, name, got, want)
					}
				}
			}
		}
	}
}

// TestLinesAlike checks that a text of several lines shows them in Excel as
// in LibreOffice, whichever format it comes from, but where the cell says it
// does not wrap.
func TestLinesAlike(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		wb, err := NewWorkbook(format)
		check(t, err)
		sheet, err := wb.AddSheet("Lines")
		check(t, err)
		check(t, sheet.SetCellText("A1", "one\ntwo"))
		check(t, sheet.SetCellText("A2", "one two"))
		bold, err := sheet.Range("A1")
		check(t, err)
		bold.SetBold(true)
		read := savedAs(t, savedAs(t, wb, format.String()), "xlsx").(*Workbook)
		for ref, want := range map[string]bool{"A1": true, "A2": false} {
			r, err := read.Sheets()[0].Range(ref)
			check(t, err)
			if on, set := r.WrapText(); on != want || set != want {
				t.Errorf("%s of an %s file: wraps %v, set %v, want %v", ref, format, on, set, want)
			}
		}

		bold.SetWrapText(false)
		read = savedAs(t, wb, "xlsx").(*Workbook)
		r, err := read.Sheets()[0].Range("A1")
		check(t, err)
		if on, set := r.WrapText(); on || !set {
			t.Errorf("a cell of an %s file that does not wrap: wraps %v, set %v", format, on, set)
		}
	}
}
