package kells

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// resaved returns wb written, then read.
func resaved(t *testing.T, wb *Workbook) *Workbook {
	t.Helper()
	var b bytes.Buffer
	check(t, wb.Write(&b))
	read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
	check(t, err)
	return read
}

// near reports whether two sizes are the same but for what the units of
// the files round: a 256th of a character, 36 EMU of ODF.
func near(a, b int64) bool { return a-b < 261 && b-a < 261 }

// sameSheets checks that the sheets of got are those of want, sizes near.
func sameSheets(t *testing.T, got, want *Workbook) {
	t.Helper()
	if len(got.model.Sheets) != len(want.model.Sheets) {
		t.Fatalf("%v: %d sheets, want %d", got.Format(), len(got.model.Sheets), len(want.model.Sheets))
	}
	for i, w := range want.model.Sheets {
		g := *got.model.Sheets[i]
		g.Columns, g.Rows = append([]model.Column(nil), g.Columns...), append([]model.Row(nil), g.Rows...)
		for j := range g.Columns {
			if j < len(w.Columns) && near(g.Columns[j].Width, w.Columns[j].Width) {
				g.Columns[j].Width = w.Columns[j].Width
			}
		}
		for j := range g.Rows {
			if j < len(w.Rows) && near(g.Rows[j].Height, w.Rows[j].Height) {
				g.Rows[j].Height = w.Rows[j].Height
			}
		}
		if !reflect.DeepEqual(g, *w) {
			t.Errorf("%v: sheet %q read differs:\n got %+v\nwant %+v", got.Format(), w.Name, g, *w)
		}
	}
}

func TestReadWorkbookLayout(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		written := layoutWorkbook(t, format)
		read := resaved(t, written)
		sameSheets(t, read, written)
		if read.ActiveSheet().Name() != "Other" {
			t.Errorf("%v: active %q", format, read.ActiveSheet().Name())
		}
		// Sizes do not drift from one save to the next.
		again := resaved(t, read)
		for i, sh := range read.model.Sheets {
			if !reflect.DeepEqual(again.model.Sheets[i], sh) {
				t.Errorf("%v: sheet %q changes once saved again:\n got %+v\nwant %+v", format, sh.Name, *again.model.Sheets[i], *sh)
			}
		}
	}
}

func TestReadWorkbookFormulas(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		written := formulasWorkbook(t, format)
		read := resaved(t, written)
		sameSheets(t, read, written)
		s, _ := read.Sheet("Data")
		if rng, f, ok := s.ArrayFormula("C2"); !ok || rng != "C1:C3" || f != "A1:A3*B1:B3" {
			t.Errorf("%v: array formula %q of %q, %v", format, f, rng, ok)
		}
	}
}

// handmadeXlsx returns an xlsx file of one sheet, whose part holds sheet.
func handmadeXlsx(t *testing.T, sheet string) []byte {
	t.Helper()
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	return buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r" Type="`+rel+`/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="`+rel+`"><sheets><sheet name="S" sheetId="1" r:id="s1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="s1" Type="`+rel+`/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="st" Type="`+rel+`/styles" Target="styles.xml"/></Relationships>`,
		"xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cellXfs><xf/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+sheet+`</worksheet>`)
}

// handmadeOds returns an ods file whose content.xml holds styles, then
// tables, with settings of the views of its tables.
func handmadeOds(t *testing.T, styles, tables, settings string) []byte {
	t.Helper()
	const office = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"`
	return buildZip(t, "mimetype", "application/vnd.oasis.opendocument.spreadsheet",
		"content.xml", `<office:document-content `+office+` xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" `+
			`xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">`+
			`<office:automatic-styles>`+styles+`</office:automatic-styles><office:body><office:spreadsheet>`+tables+`</office:spreadsheet></office:body></office:document-content>`,
		"settings.xml", `<office:document-settings `+office+` xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"><office:settings><config:config-item-set config:name="ooo:view-settings">`+
			`<config:config-item-map-indexed config:name="Views"><config:config-item-map-entry><config:config-item-map-named config:name="Tables">`+settings+
			`</config:config-item-map-named></config:config-item-map-entry></config:config-item-map-indexed></config:config-item-set></office:settings></office:document-settings>`,
		"META-INF/manifest.xml", `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"/>`)
}

// readSheet returns the first sheet of the workbook src.
func readSheet(t *testing.T, src []byte) *Sheet {
	t.Helper()
	wb, err := ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	return wb.Sheets()[0]
}

// TestReadXlsxLayout checks layouts kells does not write: default sizes of
// the sheet, sizes Excel computed, columns up to the end of the sheet,
// split panes, merged ranges of one cell or that overlap.
func TestReadXlsxLayout(t *testing.T) {
	t.Parallel()

	s := readSheet(t, handmadeXlsx(t, `<sheetPr><tabColor indexed="10"/></sheetPr>`+
		`<sheetViews><sheetView workbookViewId="0"><pane xSplit="1" topLeftCell="B1" state="frozenSplit"/></sheetView><sheetView workbookViewId="1"><pane ySplit="4" state="frozen"/></sheetView></sheetViews>`+
		`<sheetFormatPr defaultColWidth="20" defaultRowHeight="24" customHeight="1"/>`+
		`<cols><col min="2" max="2" width="9.140625" style="1"/><col min="2" max="3" width="0" hidden="1" customWidth="1"/><col min="16383" max="16384" width="999" customWidth="1"/></cols>`+
		`<sheetData><row r="1" ht="45"><c r="A1"><v>1</v></c></row><row r="2" ht="12.75" customHeight="1" hidden="1"/><row r="3"><c r="D3"><v>2</v></c></row></sheetData>`+
		`<mergeCells count="4"><mergeCell ref="B5:C6"/><mergeCell ref="A5:B5"/><mergeCell ref="A1"/><mergeCell ref="B7:B7"/><mergeCell ref="C6:D7"/></mergeCells>`)).model
	twenty := int64(20 * 7 * 9525)
	columns := []model.Column{{Index: 0, Width: twenty}, {Index: 1, Width: twenty, Format: s.Columns[1].Format}, {Index: 2, Width: twenty, Hidden: true}, {Index: 3, Width: twenty},
		{Index: 16382, Width: int64(maxColumnWidth)}, {Index: 16383, Width: int64(maxColumnWidth)}}
	if !reflect.DeepEqual(s.Columns, columns) || columns[1].Format == 0 {
		t.Errorf("columns %+v, want %+v", s.Columns, columns)
	}
	if len(s.Rows) != 3 || s.Rows[0].Height != 24*12700 || s.Rows[1].Height != 161925 || !s.Rows[1].Hidden || s.Rows[2].Height != 24*12700 {
		t.Errorf("rows %+v", s.Rows)
	}
	if want := []model.CellRange{{Top: 4, Left: 0, Bottom: 4, Right: 1}, {Top: 5, Left: 2, Bottom: 6, Right: 3}}; !reflect.DeepEqual(s.Merges, want) {
		t.Errorf("merged ranges %+v, want %+v", s.Merges, want)
	}
	if s.FrozenCols != 1 || s.FrozenRows != 0 || s.TabColor != model.Some[model.Color](0xFF0000) {
		t.Errorf("%d columns and %d rows frozen, tab %+v", s.FrozenCols, s.FrozenRows, s.TabColor)
	}
	// The height Excel computed is that of the content.
	s = readSheet(t, handmadeXlsx(t, `<sheetViews><sheetView><pane xSplit="2000" ySplit="900" state="split"/></sheetView></sheetViews><sheetFormatPr defaultColWidth="9.140625" defaultRowHeight="15"/>`+
		`<sheetData><row r="1" ht="45"><c r="A1"><v>1</v></c></row></sheetData>`)).model
	if s.Rows[0].Height != 0 || s.Columns != nil || s.FrozenCols+s.FrozenRows != 0 {
		t.Errorf("height %d, columns %+v, %d and %d frozen", s.Rows[0].Height, s.Columns, s.FrozenCols, s.FrozenRows)
	}
}

// TestReadXlsxFormulas checks formulas kells does not write: shared ones,
// tables of data, those that refer to other workbooks and tables, and the
// values they had.
func TestReadXlsxFormulas(t *testing.T) {
	t.Parallel()

	src := handmadeXlsx(t, `<sheetData>`+
		`<row r="1"><c r="A1"><f t="shared" ref="A1:A3" si="0">_xlfn.CONCAT(B1,$C$1)</f></c><c r="B1" t="str"><f>"a"</f><v>a</v></c><c r="C1" s="1"><f>TODAY()</f><v>46374</v></c><c r="D1" t="b"><f>1=1</f><v>1</v></c></row>`+
		`<row r="2"><c r="A2" t="str"><f t="shared" si="0"/><v>x</v></c><c r="B2"><f t="shared" si="9"/><v>7</v></c><c r="C2"><f t="dataTable" ref="C2:C3" r1="A1"/><v>8</v></c><c r="D2"><f>SUM(A1</f><v>9</v></c></row>`+
		`<row r="3"><c r="A3" t="e"><f t="shared" si="0"/><v>#N/A</v></c><c r="B3"><f>[1]Data!A1+1</f><v>10</v></c><c r="C3"><f>SUM(Sales[Total])</f><v>11</v></c></row>`+
		`<row r="4"><c r="A4"><f t="array" ref="A4:B5">B1:C2*2</f><v>1</v></c><c r="B4"><v>2</v></c></row><row r="5"><c r="A5"><v>3</v></c><c r="B5"><v>4</v></c></row>`+
		`<row r="6"><c r="A6"><f t="array" ref="A6:B6">Sales[#All]</f><v>5</v></c><c r="B6"><v>6</v></c></row>`+
		`</sheetData>`)
	wb, err := ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	s := wb.Sheets()[0]
	for ref, want := range map[string]Cell{
		"A1": {Type: FormulaCell, Formula: "CONCAT(B1,$C$1)"},
		"A2": {Type: FormulaCell, Formula: "CONCAT(B2,$C$1)", Result: TextCell, Text: "x"},
		"A3": {Type: FormulaCell, Formula: "CONCAT(B3,$C$1)", Result: TextCell, Text: "#N/A"},
		"B1": {Type: FormulaCell, Formula: `"a"`, Result: TextCell, Text: "a"},
		"C1": {Type: FormulaCell, Formula: "TODAY()", Result: DateCell, Time: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)},
		"D1": {Type: FormulaCell, Formula: "1=1", Result: BoolCell, Bool: true},
		"B2": {Type: NumberCell, Number: 7}, "C2": {Type: NumberCell, Number: 8}, "D2": {Type: NumberCell, Number: 9},
		"B3": {Type: FormulaCell, Formula: "[1]Data!A1+1", Result: NumberCell, Number: 10},
		"C3": {Type: FormulaCell, Formula: "SUM(Sales[Total])", Result: NumberCell, Number: 11},
		"A4": {Type: FormulaCell, Formula: "B1:C2*2", Result: NumberCell, Number: 1},
		"B4": {Type: EmptyCell, Result: NumberCell, Number: 2}, "B5": {Type: EmptyCell, Result: NumberCell, Number: 4},
		"A6": {Type: FormulaCell, Formula: "Sales[#All]", Result: NumberCell, Number: 5}, "B6": {Type: EmptyCell, Result: NumberCell, Number: 6},
		"C4": {Type: EmptyCell},
	} {
		if got, err := s.Cell(ref); err != nil || got != want {
			t.Errorf("%s: %+v, %v, want %+v", ref, got, err, want)
		}
	}
	if rng, f, ok := s.ArrayFormula("B5"); !ok || rng != "A4:B5" || f != "B1:C2*2" {
		t.Errorf("array formula %q of %q, %v", f, rng, ok)
	}
	// A formula that refers to what kells does not write gives its value; the
	// others keep their results.
	for _, format := range []Format{Xlsx, Ods} {
		read := resaved(t, &Workbook{file[*model.Workbook]{format: format, model: wb.model, formats: workbookFormats}}).Sheets()[0]
		for ref, want := range map[string]Cell{
			"B3": {Type: NumberCell, Number: 10}, "C3": {Type: NumberCell, Number: 11},
			"A6": {Type: NumberCell, Number: 5}, "B6": {Type: NumberCell, Number: 6},
			"A1": {Type: FormulaCell, Formula: "CONCAT(B1,$C$1)"},
			"A2": {Type: FormulaCell, Formula: "CONCAT(B2,$C$1)", Result: TextCell, Text: "x"},
			"A3": {Type: FormulaCell, Formula: "CONCAT(B3,$C$1)", Result: TextCell, Text: "#N/A"},
			"C1": {Type: FormulaCell, Formula: "TODAY()", Result: DateCell, Time: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)},
			"D1": {Type: FormulaCell, Formula: "1=1", Result: BoolCell, Bool: true},
			"B4": {Type: EmptyCell, Result: NumberCell, Number: 2},
		} {
			if got, err := read.Cell(ref); err != nil || got != want {
				t.Errorf("%v: %s: %+v, %v, want %+v", format, ref, got, err, want)
			}
		}
	}
	// A value in the place of the array formula clears its results.
	check(t, s.SetCellNumber("A4", 1))
	if got, _ := s.Cell("B5"); got != (Cell{Type: EmptyCell}) {
		t.Errorf("B5 after its array formula: %+v", got)
	}
}

// TestReadOdsLayout checks layouts kells does not write: the columns of
// LibreOffice up to the end of the sheet, groups, rows filtered out, sizes
// that follow the content, merged rows repeated, panes split.
func TestReadOdsLayout(t *testing.T) {
	t.Parallel()

	src := handmadeOds(t, `<style:style style:name="co1" style:family="table-column"><style:table-column-properties style:column-width="2.258cm"/></style:style>`+
		`<style:style style:name="co2" style:family="table-column"><style:table-column-properties style:column-width="5cm"/></style:style>`+
		`<style:style style:name="ro1" style:family="table-row"><style:table-row-properties style:row-height="0.452cm" style:use-optimal-row-height="true"/></style:style>`+
		`<style:style style:name="ro2" style:family="table-row"><style:table-row-properties style:row-height="1cm" style:use-optimal-row-height="false"/></style:style>`+
		`<style:style style:name="ta1" style:family="table"><style:table-properties table:display="true" table:tab-color="#00ff00"/></style:style>`,
		`<table:table table:name="S" table:style-name="ta1"><table:table-column table:style-name="co2"/>`+
			`<table:table-column-group><table:table-column table:style-name="co1" table:visibility="collapse" table:number-columns-repeated="2"/></table:table-column-group>`+
			`<table:table-column table:style-name="co1" table:number-columns-repeated="1021"/>`+
			`<table:table-row table:style-name="ro1"><table:table-cell table:number-columns-repeated="4"/><table:table-cell office:value-type="float" office:value="1"/></table:table-row>`+
			`<table:table-row table:style-name="ro2" table:number-rows-repeated="2"><table:table-cell table:number-columns-spanned="2" table:number-rows-spanned="1"/><table:covered-table-cell/></table:table-row>`+
			`<table:table-row table:style-name="ro1" table:visibility="filter"><table:table-cell table:number-columns-spanned="1" table:number-rows-spanned="3"/></table:table-row>`+
			`<table:table-row table:style-name="ro2" table:visibility="collapse" table:number-rows-repeated="1048572"><table:table-cell table:number-columns-repeated="1024"/></table:table-row></table:table>`,
		`<config:config-item-map-entry config:name="S"><config:config-item config:name="HorizontalSplitMode">1</config:config-item><config:config-item config:name="HorizontalSplitPosition">900</config:config-item>`+
			`<config:config-item config:name="VerticalSplitMode">2</config:config-item><config:config-item config:name="VerticalSplitPosition">1</config:config-item></config:config-item-map-entry>`)
	s := readSheet(t, src).model
	width := int64(812880)
	if want := []model.Column{{Index: 0, Width: 1800000}, {Index: 1, Width: width, Hidden: true}, {Index: 2, Width: width, Hidden: true},
		{Index: 3, Width: width}, {Index: 4, Width: width}}; !reflect.DeepEqual(s.Columns, want) {
		t.Errorf("columns %+v, want %+v", s.Columns, want)
	}
	if len(s.Rows) != 4 || s.Rows[0].Height != 0 || s.Rows[1].Height != 360000 || s.Rows[2].Height != 360000 || s.Rows[3].Height != 0 || !s.Rows[3].Hidden {
		t.Errorf("rows %+v", s.Rows)
	}
	if want := []model.CellRange{{Top: 1, Bottom: 1, Right: 1}, {Top: 2, Bottom: 2, Right: 1}, {Top: 3, Bottom: 5}}; !reflect.DeepEqual(s.Merges, want) {
		t.Errorf("merged ranges %+v, want %+v", s.Merges, want)
	}
	if s.FrozenRows != 1 || s.FrozenCols != 0 || s.TabColor != model.Some[model.Color](0x00FF00) {
		t.Errorf("%d rows and %d columns frozen, tab %+v", s.FrozenRows, s.FrozenCols, s.TabColor)
	}
}

// TestReadOdsFormulas checks the formulas of ods files, their older syntax
// included, and the values they had.
func TestReadOdsFormulas(t *testing.T) {
	t.Parallel()

	s := readSheet(t, handmadeOds(t, "", `<table:table table:name="S"><table:table-row>`+
		`<table:table-cell table:formula="of:=SUM([.B1:.C1];[$'Other sheet'.$A$1])" office:value-type="float" office:value="3"><text:p>3</text:p></table:table-cell>`+
		`<table:table-cell table:formula="oooc:=[.A1]*2" office:value-type="percentage" office:value="0.5"/>`+
		`<table:table-cell table:formula="msoxl:=_xlfn.CONCAT(A1,B1)" office:value-type="string" office:string-value="ab"/>`+
		`<table:table-cell table:formula="of:=[.A1]/0" office:value-type="string" office:string-value="" xmlns:calcext="urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0" calcext:value-type="error"><text:p>#DIV/0!</text:p></table:table-cell>`+
		`<table:table-cell table:formula="of:=SUM([.A1]" office:value-type="float" office:value="4"/></table:table-row>`+
		`<table:table-row><table:table-cell table:formula="of:=[.A1:.B1]*2" table:number-matrix-columns-spanned="2" table:number-matrix-rows-spanned="1" office:value-type="float" office:value="6"/>`+
		`<table:table-cell office:value-type="float" office:value="1"/><table:table-cell table:formula="of:=['file:///tmp/b.ods'#$Sheet1.A1]" office:value-type="float" office:value="5"/></table:table-row></table:table>`, ""))
	for ref, want := range map[string]Cell{
		"A1": {Type: FormulaCell, Formula: "SUM(B1:C1,'Other sheet'!$A$1)", Result: NumberCell, Number: 3},
		"B1": {Type: FormulaCell, Formula: "A1*2", Result: NumberCell, Number: 0.5},
		"C1": {Type: FormulaCell, Formula: "CONCAT(A1,B1)", Result: TextCell, Text: "ab"},
		"D1": {Type: FormulaCell, Formula: "A1/0", Result: TextCell, Text: "#DIV/0!"},
		"E1": {Type: NumberCell, Number: 4},
		"A2": {Type: FormulaCell, Formula: "A1:B1*2", Result: NumberCell, Number: 6},
		"B2": {Type: EmptyCell, Result: NumberCell, Number: 1},
		"C2": {Type: FormulaCell, Formula: "'[file:///tmp/b.ods]Sheet1'!A1", Result: NumberCell, Number: 5},
	} {
		if got, err := s.Cell(ref); err != nil || got != want {
			t.Errorf("%s: %+v, %v, want %+v", ref, got, err, want)
		}
	}
}

// TestMergedColumnOds checks that rows a merged range covers are written
// once, however many they are.
func TestMergedColumnOds(t *testing.T) {
	t.Parallel()

	wb, _ := NewWorkbook(Ods)
	s, _ := wb.AddSheet("S")
	check(t, s.SetCellText("B500000", "x"))
	r, _ := s.Range("A1:A1048576")
	check(t, r.Merge())
	var b bytes.Buffer
	check(t, wb.Write(&b))
	got, _ := readZip(t, b.Bytes())
	if n := strings.Count(string(got["content.xml"]), "<table:table-row"); n != 4 {
		t.Errorf("%d rows written", n)
	}
	sameSheets(t, resaved(t, wb), wb)
}

// TestMergedBorders checks the borders of merged cells: Excel draws them
// from the cells at the edges of the range, LibreOffice all from its first
// cell.
func TestMergedBorders(t *testing.T) {
	t.Parallel()

	const line = `"0.74pt solid #000000"`
	for _, format := range []Format{Xlsx, Ods} {
		written, _ := NewWorkbook(format)
		s, _ := written.AddSheet("S")
		check(t, s.SetCellText("B2", "boxed"))
		for _, ref := range []string{"B2:C3", "E2:G2"} { // the second one without a value
			r, _ := s.Range(ref)
			check(t, r.Merge())
			check(t, r.SetBorder(BorderOutline, BorderThin, RGB(0, 0, 0)))
		}
		var b bytes.Buffer
		check(t, written.Write(&b))
		if format == Ods {
			got, _ := readZip(t, b.Bytes())
			if want := `<style:table-cell-properties fo:border-top=` + line + ` fo:border-bottom=` + line + ` fo:border-left=` + line + ` fo:border-right=` + line + `/>`; !strings.Contains(string(got["content.xml"]), want) {
				t.Errorf("no cell has the four borders of its range:\n%s", got["content.xml"])
			}
		}
		if got, want := formattedCells(resaved(t, written)), formattedCells(written); !reflect.DeepEqual(got, want) {
			t.Errorf("%v:\n got %+v\nwant %+v", format, got, want)
		}
	}

	// As LibreOffice writes them: the cells covered state nothing.
	s := readSheet(t, handmadeOds(t, `<style:style style:name="ce1" style:family="table-cell"><style:table-cell-properties xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" `+
		`fo:border-top="none" fo:border-bottom="0.74pt solid #ff0000" fo:border-left="0.74pt solid #00ff00" fo:border-right="0.74pt solid #0000ff"/></style:style>`,
		`<table:table table:name="S"><table:table-row><table:table-cell table:style-name="ce1" table:number-columns-spanned="3" table:number-rows-spanned="2"/><table:covered-table-cell table:number-columns-repeated="2"/></table:table-row>`+
			`<table:table-row><table:covered-table-cell table:number-columns-repeated="3"/></table:table-row></table:table>`, ""))
	borders := map[string]string{}
	for _, ref := range []string{"A1", "B1", "C1", "A2", "B2", "C2"} {
		r, _ := s.Range(ref)
		for side, name := range map[BorderSides]string{BorderTop: "t", BorderBottom: "b", BorderLeft: "l", BorderRight: "r"} {
			if style, _ := r.Border(side); style != BorderNone {
				borders[ref] += name
			}
		}
	}
	for ref, want := range map[string][]string{"A1": {"l"}, "B1": {""}, "C1": {"r"}, "A2": {"bl", "lb"}, "B2": {"b"}, "C2": {"br", "rb"}} {
		if !slices.Contains(want, borders[ref]) {
			t.Errorf("%s has borders %q, want %q", ref, borders[ref], want)
		}
	}
}
