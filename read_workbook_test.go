package kells

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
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
			if format == Xlsx {
				// The lines of a text show in Excel for the cell wraps.
				want[0].Cell(0, 2).Format = written.model.FormatID(model.CellFormat{Wrap: model.Some(true)})
			}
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

// formatted is a cell with its format rather than the id of its format.
type formatted struct {
	row  int
	cell model.Cell
	f    model.CellFormat
}

// formattedCells returns the cells of the sheets of wb with their formats.
func formattedCells(wb *Workbook) [][]formatted {
	out := make([][]formatted, 0, len(wb.model.Sheets))
	for _, sh := range wb.model.Sheets {
		var cells []formatted
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				f := wb.model.Format(c.Format)
				c.Format = 0
				cells = append(cells, formatted{r.Index, c, f})
			}
		}
		out = append(out, cells)
	}
	return out
}

// numberCodes are number formats that read back as they are written, in
// both formats.
var numberCodes = []string{
	"0", "0.00", "#,##0", "#,##0.00", "0%", "0.00%", "0.00E+00", "##0.0E+0", "# ?/?", "# ??/??", "?/8", "@",
	"dd/mm/yyyy", "d mmmm yyyy", "dddd d mmm yy", "hh:mm:ss", "[h]:mm:ss", "h:mm AM/PM", "mm:ss.0",
	`"Total: "0`, "0.00;[Red]-0.00", "#,##0;(#,##0)", "0;-0;;@", `#,##0.00 [$€-40C]`, `[$$-409]#,##0.00`,
	"[$-40C]d mmmm yyyy", "[$-F800]dddd, mmmm dd, yyyy", "yyyy-mm-dd hh:mm", "0.0,,", "000-00-0000",
	"[Blue]0;[Red]-0", "[>=100]0;0.00", "/@", "_(@_)", "0_);(0)", `"/ "#,##0.00`,
	"[$-409]mmmm d, yyyy", "[Color10]0.0;[Color46]-0.0",
}

func TestReadWorkbookFormats(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		written := styledWorkbook(t, format)
		s, _ := written.Sheet("Data")
		for i, code := range numberCodes {
			// A number of a date format is a date in xlsx.
			ref := fmt.Sprintf("B%d", i+3)
			if numfmt.IsDate(code) {
				check(t, s.SetCellDate(ref, time.Date(2026, 12, 18, 13, 45, 30, 0, time.UTC)))
			} else {
				check(t, s.SetCellNumber(ref, -1234.5))
			}
			r, _ := s.Range(ref)
			check(t, r.SetNumberFormat(code))
		}
		// The other formats of text, borders and alignments.
		for i, set := range []func(r *Range) error{
			func(r *Range) error {
				r.SetItalic(true)
				r.SetStrikethrough(true)
				return r.SetUnderline(UnderlineSingle)
			},
			func(r *Range) error { r.SetBold(false); return r.SetUnderline(UnderlineDouble) },
			func(r *Range) error { return r.SetBorder(BorderAll, BorderMedium, RGB(0x12, 0x34, 0x56)) },
			func(r *Range) error { return r.SetBorder(BorderLeft, BorderThick, RGB(0, 0x80, 0)) },
			func(r *Range) error { return r.SetBorder(BorderRight, BorderDashed, RGB(0, 0, 0)) },
			func(r *Range) error { return r.SetBorder(BorderTop, BorderDotted, RGB(0xFF, 0, 0)) },
			func(r *Range) error { r.SetWrapText(false); return r.SetAlignment(AlignLeft) },
			func(r *Range) error { return r.SetUnderline(UnderlineNone) },
			func(r *Range) error { return r.SetAlignment(AlignRight) },
			func(r *Range) error { return r.SetAlignment(AlignJustify) },
			func(r *Range) error { return r.SetVerticalAlignment(AlignTop) },
			func(r *Range) error { return r.SetVerticalAlignment(AlignBottom) },
		} {
			ref := fmt.Sprintf("D%d", i+3)
			check(t, s.SetCellText(ref, "text"))
			r, _ := s.Range(ref)
			check(t, set(r))
		}
		var b bytes.Buffer
		check(t, written.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		want, got := formattedCells(written), formattedCells(read)
		if len(got) != len(want) {
			t.Fatalf("%v: %d sheets, want %d", format, len(got), len(want))
		}
		for i := range want {
			if len(got[i]) != len(want[i]) {
				t.Errorf("%v: %d cells, want %d", format, len(got[i]), len(want[i]))
				continue
			}
			for j, w := range want[i] {
				if g := got[i][j]; !reflect.DeepEqual(g, w) {
					t.Errorf("%v: cell read differs:\n got %+v\nwant %+v", format, g, w)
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
			{Col: 2, Type: model.TextCell, Text: "#DIV/0!"}, {Col: 4, Type: model.FormulaCell, Text: "A1", Result: model.TextCell, Link: "result"}}},
		{Index: 1, Cells: []model.Cell{{Col: 0, Type: model.DateCell, Time: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)},
			{Col: 1, Type: model.DateCell, Time: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}, {Col: 2, Type: model.NumberCell, Number: 0.25},
			{Col: 3, Type: model.FormulaCell, Text: "1+1", Result: model.NumberCell, Number: 2}}},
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
		!rows[0].Cells[3].Time.Equal(time.Date(1899, 12, 31, 13, 30, 0, 0, time.UTC)) {
		t.Fatalf("ods rows %+v", rows)
	}
	if r := rows[1]; r.Index != 1048571 || r.Cells[0].Text != "a link\nsecond" || r.Cells[0].Link != "https://example.com" || r.Cells[1].Text != "#N/A" {
		t.Errorf("ods row %+v", r)
	}
}

// TestReadWorkbookStyles checks what the readers take of formats kells
// does not write: colors of themes, tints and palettes, patterns and
// gradients, borders and alignments of other kinds, fonts like the
// default one; in ods, styles that inherit, the Default style, the
// default styles of columns, cells of a style alone up to the end of the
// row or of the sheet.
func TestReadWorkbookStyles(t *testing.T) {
	t.Parallel()

	const (
		main = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
		rel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
		ct   = "application/vnd.openxmlformats-officedocument.spreadsheetml."
	)
	src := buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/xl/workbook.xml" ContentType="`+ct+`sheet.main+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r" Type="`+rel+`officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml", `<workbook `+main+`><sheets><sheet name="S" sheetId="1" r:id="s1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="s1" Type="`+rel+`worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="st" Type="`+rel+`styles" Target="styles.xml"/>`+
			`<Relationship Id="th" Type="`+rel+`theme" Target="theme/theme1.xml"/></Relationships>`,
		"xl/theme/theme1.xml", `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="T">`+
			`<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>`+
			`<a:dk2><a:srgbClr val="44546A"/></a:dk2><a:lt2><a:srgbClr val="E7E6E6"/></a:lt2><a:accent1><a:srgbClr val="4472C4"/></a:accent1>`+
			`</a:clrScheme></a:themeElements></a:theme>`,
		"xl/styles.xml", `<styleSheet `+main+`>`+
			`<fonts><font><sz val="10"/><color theme="1"/><name val="Arial"/></font><font><b/><sz val="10"/><color theme="4" tint="0.39997558519241921"/><name val="Arial"/></font>`+
			`<font><i val="0"/><u val="doubleAccounting"/><sz val="14"/><color indexed="10"/><name val="Arial"/></font>`+
			`<font><sz val="10"/><color rgb="FF000000"/><name val="Arial"/></font><font><color theme="1"/><name val="Arial"/><sz val="10"/></font></fonts>`+
			`<fills><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>`+
			`<fill><patternFill patternType="solid"><fgColor theme="0" tint="-0.249977111117893"/><bgColor indexed="64"/></patternFill></fill>`+
			`<fill><patternFill patternType="darkGray"><fgColor rgb="FF0000FF"/></patternFill></fill>`+
			`<fill><gradientFill degree="90"><stop position="0"><color rgb="FF000000"/></stop><stop position="1"><color rgb="FFFFFFFF"/></stop></gradientFill></fill></fills>`+
			`<borders><border/><border><start style="hair"><color auto="1"/></start><end style="mediumDashDot"><color indexed="8"/></end>`+
			`<top style="slantDashDot"/><bottom style="medium"><color theme="4"/></bottom><diagonal style="thin"/></border></borders>`+
			`<cellXfs><xf/><xf fontId="1" fillId="2" borderId="1"><alignment horizontal="centerContinuous" vertical="distributed" wrapText="0"/></xf>`+
			`<xf fontId="2" fillId="3"><alignment horizontal="general"/></xf><xf fontId="0" fillId="4"/><xf fontId="9" fillId="1" borderId="7"/><xf fontId="3"/><xf fontId="4"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml", `<worksheet `+main+`><sheetData><row r="1"><c r="A1"><v>1</v></c><c r="B1" s="1"><v>2</v></c>`+
			`<c r="C1" s="2"/><c r="D1" s="3"/><c r="E1" s="4"/><c r="F1" s="99"/><c r="G1" s="0"/><c r="H1" s="5"/><c r="I1" s="6"/></row></sheetData></worksheet>`)
	read, err := ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	accent := model.DefaultTheme.At(model.Accent1)
	lighter := model.Color(0x8EA9DB).Linked(model.ColorLink{To: model.Accent1, Change: model.Lighter, Amount: 40000})
	darker := model.Color(0xBFBFBF).Linked(model.ColorLink{To: model.Background1, Change: model.Darker, Amount: 25000})
	want := []formatted{
		{0, model.Cell{Col: 0, Type: model.NumberCell, Number: 1}, model.CellFormat{}},
		{0, model.Cell{Col: 1, Type: model.NumberCell, Number: 2}, model.CellFormat{
			Bold: model.Some(true), Color: model.Some(lighter), Fill: model.Some(darker),
			Left: model.Border{Style: model.BorderThin}, Right: model.Border{Style: model.BorderDashed},
			Top: model.Border{Style: model.BorderDashed}, Bottom: model.Border{Style: model.BorderMedium, Color: accent},
			Align: model.Some(model.AlignCenter), VAlign: model.Some(model.VAlignTop), Wrap: model.Some(false),
		}},
		{0, model.Cell{Col: 2}, model.CellFormat{Size: model.Some[int64](14 * 12700), Italic: model.Some(false),
			Underline: model.Some(model.UnderlineDouble), Color: model.Some[model.Color](0xFF0000), Fill: model.Some[model.Color](0x4040FF)}},
		{0, model.Cell{Col: 3}, model.CellFormat{Fill: model.Some[model.Color](0x808080)}},
		{0, model.Cell{Col: 4}, model.CellFormat{Fill: model.Some[model.Color](0xDFDFDF)}},
		// A black that is not that of the default font, by the way it is stated.
		{0, model.Cell{Col: 7}, model.CellFormat{Color: model.Some[model.Color](0)}},
	}
	if got := formattedCells(read)[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("xlsx formats:\n got %+v\nwant %+v", got, want)
	}

	const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
		`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
		`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0" ` +
		`xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"`
	styles := `<office:document-styles ` + ns + `><office:font-face-decls><style:font-face style:name="Liberation Sans" svg:font-family="&apos;Liberation Sans&apos;"/></office:font-face-decls><office:styles>` +
		`<style:default-style style:family="table-cell"><style:text-properties style:font-name="Liberation Sans" fo:font-size="10pt"/></style:default-style>` +
		`<number:number-style style:name="N4"><number:number number:decimal-places="2" number:min-decimal-places="2" number:min-integer-digits="1" number:grouping="true"/></number:number-style>` +
		`<style:style style:name="Default" style:family="table-cell"/>` +
		`<style:style style:name="Heading" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N4">` +
		`<style:table-cell-properties fo:background-color="#ffff00" fo:border="0.06pt solid #000000"/><style:text-properties fo:font-size="16pt" fo:font-weight="bold"/></style:style>` +
		`</office:styles></office:document-styles>`
	content := `<office:document-content ` + ns + `><office:automatic-styles>` +
		`<number:percentage-style style:name="N11"><number:number number:decimal-places="1" number:min-integer-digits="1"/><number:text>%</number:text></number:percentage-style>` +
		`<style:style style:name="ce1" style:family="table-cell" style:parent-style-name="Heading"><style:table-cell-properties fo:background-color="transparent" fo:border-bottom="2.5pt solid #ff0000" style:vertical-align="middle" style:text-align-source="value-type"/>` +
		`<style:paragraph-properties fo:text-align="end"/><style:text-properties style:font-name="Liberation Sans" fo:font-size="10pt" fo:font-style="italic"/></style:style>` +
		`<style:style style:name="ce2" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N11"><style:paragraph-properties fo:text-align="center"/></style:style>` +
		`<style:style style:name="ce3" style:family="table-cell"><style:table-cell-properties fo:border="0.06pt solid #000000"/></style:style>` +
		`</office:automatic-styles><office:body><office:spreadsheet><table:table table:name="S">` +
		`<table:table-column table:default-cell-style-name="Default"/><table:table-column table:default-cell-style-name="ce2" table:number-columns-repeated="2"/><table:table-column table:number-columns-repeated="1021"/>` +
		`<table:table-row><table:table-cell table:style-name="Heading" office:value-type="float" office:value="1"><text:p>1.00</text:p></table:table-cell>` +
		`<table:table-cell table:style-name="ce1" office:value-type="float" office:value="2"><text:p>2</text:p></table:table-cell>` +
		`<table:table-cell office:value-type="percentage" office:value="0.5"><text:p>50.0%</text:p></table:table-cell>` +
		`<table:table-cell table:style-name="ce3" table:number-columns-repeated="2"/><table:table-cell table:style-name="ce3" table:number-columns-repeated="1019"/></table:table-row>` +
		`<table:table-row table:number-rows-repeated="2"><table:table-cell table:style-name="Default"/><table:table-cell table:style-name="ce3"/></table:table-row>` +
		`<table:table-row><table:table-cell table:number-columns-repeated="1023"/><table:table-cell table:style-name="ce3"/></table:table-row>` +
		`<table:table-row table:number-rows-repeated="1048572"><table:table-cell table:style-name="ce3" table:number-columns-repeated="1024"/></table:table-row>` +
		`</table:table></office:spreadsheet></office:body></office:document-content>`
	src = buildZip(t, "mimetype", "application/vnd.oasis.opendocument.spreadsheet", "styles.xml", styles, "content.xml", content,
		"META-INF/manifest.xml", `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"/>`)
	read, err = ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	thin := model.Border{Style: model.BorderThin}
	heading := model.CellFormat{Size: model.Some[int64](16 * 12700), Bold: model.Some(true), Fill: model.Some[model.Color](0xFFFF00),
		Top: thin, Bottom: thin, Left: thin, Right: thin, NumFmt: "#,##0.00"}
	boxed := model.CellFormat{Top: thin, Bottom: thin, Left: thin, Right: thin}
	want = []formatted{
		{0, model.Cell{Col: 0, Type: model.NumberCell, Number: 1}, heading},
		{0, model.Cell{Col: 1, Type: model.NumberCell, Number: 2}, model.CellFormat{Bold: model.Some(true), Italic: model.Some(true),
			Top: thin, Bottom: model.Border{Style: model.BorderThick, Color: 0xFF0000}, Left: thin, Right: thin, VAlign: model.Some(model.VAlignMiddle), NumFmt: "#,##0.00"}},
		{0, model.Cell{Col: 2, Type: model.NumberCell, Number: 0.5}, model.CellFormat{Align: model.Some(model.AlignCenter), NumFmt: "0.0%"}},
		// The rest of the row is boxed: its own format, not that of its cells.
		{1, model.Cell{Col: 1}, boxed}, {2, model.Cell{Col: 1}, boxed}, {3, model.Cell{Col: 1023}, boxed},
	}
	if got := formattedCells(read)[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("ods formats:\n got %+v\nwant %+v", got, want)
	}
	sh := read.model.Sheets[0]
	if f := read.model.Format(sh.Row(0).Format); f != boxed || sh.Row(1).Format != 0 {
		t.Errorf("row 1 of format %+v, row 2 of %d", f, sh.Row(1).Format)
	}
	percent := model.CellFormat{Align: model.Some(model.AlignCenter), NumFmt: "0.0%"}
	if len(sh.Columns) != 2 || sh.Columns[0].Index != 1 || read.model.Format(sh.Columns[0].Format) != percent || sh.Columns[1].Format != sh.Columns[0].Format {
		t.Errorf("columns %+v", sh.Columns)
	}
}
