package kells

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
)

// asExcel are the settings an ods file computes its formulas as Excel with.
const asExcel = `<office:spreadsheet><table:calculation-settings table:case-sensitive="false" table:automatic-find-labels="false" ` +
	`table:use-regular-expressions="false" table:use-wildcards="true"`

// TestCalculationSettings checks how formulas are computed: as Excel does in
// the ods file of a workbook new or read from xlsx, with the settings the
// two formats share, and as an ods file says once it is saved again.
func TestCalculationSettings(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Ods)
	_, err := book.AddSheet("New")
	check(t, err)
	wantIn(t, written(t, book), "content.xml", asExcel+`/><table:table `)

	files, names := readZip(t, richXlsx(t))
	edit(t, files, "xl/workbook.xml", `iterate="1" iterateCount="7"`, `iterate="1" iterateCount="7" iterateDelta="0.5" fullPrecision="0" calcMode="manual"`)
	book = openBook(t, rebuild(t, files, names))
	const xlsx = ` iterate="1" iterateCount="7" iterateDelta="0.5" fullPrecision="0"/>`
	wantIn(t, written(t, book), "xl/workbook.xml", `<calcPr calcId="0" calcMode="manual"`+xlsx)
	book.format = Ods
	const iteration = `<table:iteration table:status="enable" table:steps="7" table:maximum-difference="0.5"/></table:calculation-settings>`
	wantIn(t, written(t, book), "content.xml", asExcel+` table:precision-as-shown="true">`+iteration)
	book = resaved(t, book)
	book.format = Xlsx
	wantIn(t, written(t, book), "xl/workbook.xml", `<calcPr calcId="0"`+xlsx)

	// An ods file that says nothing is computed as OpenDocument does.
	for _, own := range []string{
		"",
		`<table:calculation-settings table:case-sensitive="false" table:use-wildcards="true" table:null-year="1950"/>`,
		`<table:calculation-settings table:use-regular-expressions="false" table:precision-as-shown="true"><table:null-date table:date-value="1900-01-01"/>` + iteration,
		`<table:calculation-settings><table:null-date table:date-value="1904-01-01"/></table:calculation-settings>`,
	} {
		book := openBook(t, handmadeOds(t, "", own+`<table:table table:name="Data"/>`, ""))
		wantIn(t, written(t, book), "content.xml", `<office:spreadsheet>`+own+`<table:table table:name="Data">`)
		check(t, book.SetDate1904(false))
		wantNone(t, written(t, book), "content.xml", "1904")
	}
}

// TestTimes checks that a time of day and a duration keep the number Excel
// computes with from xlsx to ods, where LibreOffice counts the first days
// from another date, and back.
func TestTimes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		serial float64
		code   string
		want   string // the value of the cell in ods
	}{
		{1.5, "[h]:mm:ss", `office:value-type="time" office:time-value="PT36H00M00S"><text:p>36:00:00<`},
		{0.5625, "hh:mm", `office:value-type="time" office:time-value="PT13H30M00S"><text:p>13:30<`},
		{0, "[h]:mm", `office:value-type="time" office:time-value="PT00H00M00S"><text:p>0:00<`},
		{0.5 / 86400, "mm:ss.0", `office:value-type="time" office:time-value="PT00H00M00.500S"><text:p>00:00.5<`},
		{-0.25, "[h]:mm", `office:value-type="time" office:time-value="-PT06H00M00S"><text:p>`},
		{59.5, "[h]:mm", `office:value-type="time" office:time-value="PT1428H00M00S"><text:p>1428:00<`},
		// A date shown as a time, as LibreOffice writes it.
		{61.5, "[h]:mm", `office:value-type="time" office:time-value="PT1476H00M00S"><text:p>1476:00<`},
		{46374.5, "hh:mm:ss", `office:value-type="time" office:time-value="PT1112988H00M00S"><text:p>12:00:00<`},
		// A time of day alone, of a format of dates, and one before it.
		{0.5625, "dd/mm/yyyy hh:mm", `office:value-type="date" office:date-value="1899-12-30T13:30:00">`},
		{-0.25, "dd/mm/yyyy hh:mm", `office:value-type="time" office:time-value="-PT06H00M00S">`},
		// The other dates stay the ones Excel shows.
		{1, "dd/mm/yyyy", `office:value-type="date" office:date-value="1900-01-01"><text:p>01/01/1900<`},
		{46374.5, "dd/mm/yyyy hh:mm", `office:value-type="date" office:date-value="2026-12-18T12:00:00"><text:p>18/12/2026 12:00<`},
	}
	book, _ := NewWorkbook(Ods)
	s, _ := book.AddSheet("Times")
	want := make([]string, len(tests))
	for i, tt := range tests {
		at, ok := numfmt.Time(tt.serial, false)
		if !ok {
			t.Fatalf("no time of %v", tt.serial)
		}
		s.model.SetCell(i, model.Cell{Type: model.DateCell, Time: at, Format: book.model.FormatID(model.CellFormat{NumFmt: tt.code})})
		want[i] = tt.want
	}
	wantIn(t, written(t, book), "content.xml", want...)
	read := resaved(t, book)
	for i, tt := range tests {
		c := read.model.Sheets[0].Cell(i, 0)
		if got := numfmt.Serial(c.Time, false); c.Type != model.DateCell || got != tt.serial {
			t.Errorf("%v as %q: read %v", tt.serial, tt.code, got)
		}
	}

	// LibreOffice writes any date shown as a time so.
	read = openBook(t, handmadeOds(t, "", `<table:table table:name="Times"><table:table-row><table:table-cell office:value-type="time" office:time-value="PT1112988H00M00S"/>`+
		`<table:table-cell office:value-type="time" office:time-value="P1DT2H3M4.5S"/><table:table-cell office:value-type="time" office:time-value="P1M"/></table:table-row></table:table>`, ""))
	cells := read.model.Sheets[0].Rows[0].Cells
	if len(cells) != 2 || !cells[0].Time.Equal(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)) || !cells[1].Time.Equal(time.Date(1900, 1, 1, 2, 3, 4, 5e8, time.UTC)) {
		t.Errorf("times read %+v", cells)
	}

	// In a workbook that counts from 1904, whose first day is the same in
	// both.
	book, _ = NewWorkbook(Ods)
	check(t, book.SetDate1904(true))
	s, _ = book.AddSheet("Times")
	for i, code := range []string{"[h]:mm", "yyyy-mm-dd hh:mm"} {
		s.model.SetCell(i, model.Cell{Type: model.DateCell, Time: time.Date(1904, 1, 1, 18, 0, 0, 0, time.UTC), Format: book.model.FormatID(model.CellFormat{NumFmt: code})})
	}
	wantIn(t, written(t, book), "content.xml", `office:time-value="PT18H00M00S"`, `office:date-value="1904-01-01T18:00:00"`)
	if got, want := resaved(t, book).model.Sheets[0].Rows, s.model.Rows; !reflect.DeepEqual(got, want) {
		t.Errorf("from 1904: read\n%+v, want\n%+v", got, want)
	}
}

// TestLogicalFormulas checks that LibreOffice shows as TRUE or FALSE, not
// as 1 or 0, the formulas that give one: by what they compute, or by the
// result the file read holds.
func TestLogicalFormulas(t *testing.T) {
	t.Parallel()

	book := openBook(t, handmadeXlsx(t, `<sheetData><row r="1"><c r="A1"><f>B1&gt;2</f></c><c r="B1" t="b"><f>C1</f><v>1</v></c><c r="C1"><f>SUM(D1:D3)</f><v>1</v></c>`+
		`<c r="D1" s="1"><f>B1=C1</f><v>1</v></c><c r="E1" t="b"><f t="array" ref="E1:F1">A1:B1</f><v>1</v></c><c r="F1" t="b"><v>0</v></c><c r="G1"><f>C1=2</f><v>0</v></c></row></sheetData>`))
	book.format = Ods
	files := written(t, book)
	wantIn(t, files, "content.xml", `<number:boolean-style style:name="N1"><number:boolean/></number:boolean-style>`, `<style:style style:name="ce1" style:family="table-cell" style:data-style-name="N1"/>`,
		`<table:table-cell table:style-name="ce1" table:formula="of:=[.B1]&gt;2"/>`,
		`<table:table-cell table:style-name="ce1" table:formula="of:=[.C1]" office:value-type="boolean" office:boolean-value="true"><text:p>TRUE<`,
		`<table:table-cell table:formula="of:=SUM([.D1:.D3])" office:value-type="float" office:value="1"><text:p>1<`,
		`<table:table-cell table:style-name="ce2" table:formula="of:=[.B1]=[.C1]" office:value-type="date"`,
		`<table:table-cell table:style-name="ce1" table:formula="of:=[.A1:.B1]" table:number-matrix`,
		`<table:table-cell table:style-name="ce1" office:value-type="boolean" office:boolean-value="false"><text:p>FALSE<`,
		// The result of a program that states it as a number.
		`<table:table-cell table:style-name="ce1" table:formula="of:=[.C1]=2" office:value-type="boolean" office:boolean-value="false"><text:p>FALSE<`)
	// The format is that of what the formula gives, not one of the cell.
	for _, c := range resaved(t, book).model.Sheets[0].Rows[0].Cells {
		if f := book.model.Format(c.Format); c.Format != 0 && (c.Col != 3 || !strings.Contains(f.NumFmt, "yy")) {
			t.Errorf("cell %d of format %+v", c.Col, f)
		}
	}
}
