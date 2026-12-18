package kells

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// valuesWorkbook returns a workbook of the values S1 writes: text, with
// spaces, tabs and lines; numbers; booleans; dates, with and without a
// time; links; sparse cells over sheets, one hidden, the last active.
func valuesWorkbook(t *testing.T, format Format, date1904 bool) *Workbook {
	t.Helper()

	wb, _ := NewWorkbook(format)
	check(t, wb.SetDate1904(date1904))
	check(t, wb.SetProperties(Properties{Title: "Values"}))
	s, _ := wb.AddSheet("Data")
	check(t, s.SetCellText("A1", "Name"))
	check(t, s.SetCellText("B1", "  two spaces\tand a tab"))
	check(t, s.SetCellText("C1", "line one\nline two"))
	check(t, s.SetCellNumber("A2", 42))
	check(t, s.SetCellNumber("B2", -3.25))
	check(t, s.SetCellNumber("C2", 1e-7))
	check(t, s.SetCellNumber("D2", 123456789012))
	check(t, s.SetCellBool("A3", true))
	check(t, s.SetCellBool("B3", false))
	check(t, s.SetCellDate("A4", time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)))
	check(t, s.SetCellDate("B4", time.Date(1999, 1, 31, 13, 45, 30, 0, time.UTC)))
	check(t, s.SetCellLink("A5", "kells", "https://example.com/kells"))
	check(t, s.SetCellText("Z100", "far"))
	hidden, _ := wb.AddSheet("Hidden")
	check(t, hidden.SetCellNumber("C3", 7))
	check(t, hidden.SetHidden(true))
	last, _ := wb.AddSheet("Last sheet")
	check(t, last.SetCellText("AA1", "after Z"))
	check(t, wb.SetActiveSheet(last))
	return wb
}

func TestReadWorkbookValues(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		for _, date1904 := range []bool{false, true} {
			written := valuesWorkbook(t, format, date1904)
			var b bytes.Buffer
			check(t, written.Write(&b))
			read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
			check(t, err)
			if read.Format() != format || read.Properties().Title != "Values" || read.Date1904() != date1904 {
				t.Errorf("%v 1904 %v: read as %v, title %q, 1904 %v", format, date1904, read.Format(), read.Properties().Title, read.Date1904())
			}
			if read.ActiveSheet().Name() != "Last sheet" {
				t.Errorf("%v: active %q", format, read.ActiveSheet().Name())
			}
			want, got := written.model.Sheets, read.model.Sheets
			if len(got) != len(want) {
				t.Fatalf("%v: %d sheets, want %d", format, len(got), len(want))
			}
			for i := range want {
				if !reflect.DeepEqual(*got[i], *want[i]) {
					t.Errorf("%v 1904 %v: sheet %q read differs:\n got %+v\nwant %+v", format, date1904, want[i].Name, *got[i], *want[i])
				}
			}
		}
	}
}

// TestReadWorkbookCells checks what the readers take of cells kells does
// not write: shared strings of rich text, inline strings, errors, dates of
// a number format, cells without references, repeated cells and rows.
func TestReadWorkbookCells(t *testing.T) {
	t.Parallel()

	const (
		main = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
		rel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
		ct   = "application/vnd.openxmlformats-officedocument.spreadsheetml."
	)
	src := buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/xl/workbook.xml" ContentType="`+ct+`sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="`+ct+`worksheet+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r" Type="`+rel+`officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml", `<workbook `+main+`><sheets><sheet name="S" sheetId="1" r:id="s1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="s1" Type="`+rel+`worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="ss" Type="`+rel+`sharedStrings" Target="sharedStrings.xml"/>`+
			`<Relationship Id="st" Type="`+rel+`styles" Target="styles.xml"/></Relationships>`,
		"xl/sharedStrings.xml", `<sst `+main+`><si><r><t>rich </t></r><r><rPr><b/></rPr><t>text</t></r><rPh><t>no</t></rPh></si></sst>`,
		"xl/styles.xml", `<styleSheet `+main+`><numFmts><numFmt numFmtId="170" formatCode="dd/mm/yyyy"/></numFmts>`+
			`<cellXfs><xf numFmtId="0"/><xf numFmtId="170"/><xf numFmtId="22"/><xf numFmtId="10"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml", `<worksheet `+main+`><sheetData>`+
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c t="inlineStr"><is><t>inline</t></is></c><c t="e"><v>#DIV/0!</v></c><c r="E1" t="str"><f>A1</f><v>result</v></c></row>`+
			`<row><c r="A2" s="1"><v>46374</v></c><c s="2"><v>46374.5</v></c><c s="3"><v>0.25</v></c><c><f>1+1</f><v>2</v></c></row>`+
			`</sheetData></worksheet>`)
	read, err := ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	got := read.model.Sheets[0].Rows
	for _, r := range got {
		for i := range r.Cells {
			r.Cells[i].Format = 0 // TestReadWorkbookStyles checks them
		}
	}
	want := []model.Row{
		{Index: 0, Cells: []model.Cell{{Col: 0, Type: model.TextCell, Text: "rich text"}, {Col: 1, Type: model.TextCell, Text: "inline"},
			{Col: 2, Type: model.TextCell, Text: "#DIV/0!"}, {Col: 4, Type: model.TextCell, Text: "result"}}},
		{Index: 1, Cells: []model.Cell{{Col: 0, Type: model.DateCell, Time: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)},
			{Col: 1, Type: model.DateCell, Time: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}, {Col: 2, Type: model.NumberCell, Number: 0.25},
			{Col: 3, Type: model.NumberCell, Number: 2}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("xlsx cells:\n got %+v\nwant %+v", got, want)
	}

	content := `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
		`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:calcext="urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0">` +
		`<office:body><office:spreadsheet><table:table table:name="S">` +
		`<table:table-row><table:table-cell office:value-type="float" office:value="1" table:number-columns-repeated="3"><text:p>1</text:p></table:table-cell>` +
		`<table:table-cell table:number-columns-repeated="2"/><table:table-cell office:value-type="time" office:time-value="PT13H30M"><text:p>13:30</text:p></table:table-cell></table:table-row>` +
		`<table:table-row table:number-rows-repeated="1048570"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>` +
		`<table:table-row table:number-rows-repeated="2"><table:table-cell office:value-type="string"><text:p>a <text:a xlink:href="https://example.com">link</text:a></text:p><text:p>second</text:p></table:table-cell>` +
		`<table:table-cell office:value-type="float" office:value="0" calcext:value-type="error"><text:p>#N/A</text:p></table:table-cell></table:table-row>` +
		`</table:table></office:spreadsheet></office:body></office:document-content>`
	src = buildZip(t, "mimetype", "application/vnd.oasis.opendocument.spreadsheet", "content.xml", content,
		"META-INF/manifest.xml", `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"/>`)
	read, err = ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	rows := read.model.Sheets[0].Rows
	if len(rows) != 3 || len(rows[0].Cells) != 4 || rows[0].Cells[2].Col != 2 || rows[0].Cells[3].Col != 5 ||
		!rows[0].Cells[3].Time.Equal(time.Date(1899, 12, 30, 13, 30, 0, 0, time.UTC)) {
		t.Fatalf("ods rows %+v", rows)
	}
	if r := rows[1]; r.Index != 1048571 || r.Cells[0].Text != "a link\nsecond" || r.Cells[0].Link != "https://example.com" || r.Cells[1].Text != "#N/A" {
		t.Errorf("ods row %+v", r)
	}
}
