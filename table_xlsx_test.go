package kells

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// tableXlsx returns an xlsx file whose sheet "Data" holds the numbers 1 to 5 in
// the rows of the columns A to C, under the titles "Item", "Qty" and "Price", and
// table, a table part, whose rels are its relationships. Its styles.xml holds
// styles.
func tableXlsx(t *testing.T, table, rels, styles string) []byte {
	t.Helper()

	const (
		office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
		main   = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
		packed = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	)
	var rows strings.Builder
	for row := range 6 {
		rows.WriteString(`<row>`)
		for col, title := range []string{"Item", "Qty", "Price"} {
			if row == 0 {
				rows.WriteString(`<c r="` + cellRef(0, col) + `" t="inlineStr"><is><t>` + title + `</t></is></c>`)
			} else {
				rows.WriteString(`<c r="` + cellRef(row, col) + `"><v>` + string(rune('0'+row)) + `</v></c>`)
			}
		}
		rows.WriteString(`</row>`)
	}
	return buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`+
			`<Override PartName="/xl/queryTables/queryTable1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.queryTable+xml"/></Types>`,
		"_rels/.rels", packed+`<Relationship Id="r" Type="`+office+`/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml", `<workbook `+main+` xmlns:r="`+office+`"><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", packed+`<Relationship Id="rId1" Type="`+office+`/worksheet" Target="worksheets/sheet1.xml"/>`+
			`<Relationship Id="rId2" Type="`+office+`/styles" Target="styles.xml"/></Relationships>`,
		"xl/styles.xml", `<styleSheet `+main+`>`+styles+`</styleSheet>`,
		"xl/worksheets/sheet1.xml", `<worksheet `+main+` xmlns:r="`+office+`"><sheetData>`+rows.String()+`</sheetData><tableParts count="1"><tablePart r:id="rId1"/></tableParts></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels", packed+`<Relationship Id="rId1" Type="`+office+`/table" Target="../tables/table3.xml"/></Relationships>`,
		"xl/tables/table3.xml", table,
		"xl/tables/_rels/table3.xml.rels", packed+rels+`</Relationships>`,
		"xl/queryTables/queryTable1.xml", `<queryTable `+main+` name="query" connectionId="1"/>`)
}

// What a table keeps of its part: its IDs, which slicers and queries give, its
// filter and its order, as long as its cells are the same, and what kells does
// not model.
func TestKeepXlsxTables(t *testing.T) {
	t.Parallel()

	const (
		query  = `<Relationship Id="rId8" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/queryTable" Target="../queryTables/queryTable1.xml"/>`
		filter = `<autoFilter ref="A1:C5"><filterColumn colId="0"><filters><filter val="1"/></filters></filterColumn></autoFilter>`
		order  = `<sortState ref="A2:C5"><sortCondition ref="B2:B5"/></sortState>`
		ext    = `<extLst><ext xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" uri="{504A1905-F514-4f6f-8877-14C23A59335A}"><x14:table altText="Sales"/></ext></extLst>`
	)
	table := `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="7" name="ExternalData_1" displayName="Sales" ref="A1:C6" tableType="queryTable" totalsRowCount="1" ` +
		`headerRowDxfId="0" headerRowCellStyle="Heading">` + filter + order + `<tableColumns count="3"><tableColumn id="4" uniqueName="4" name="Item" totalsRowLabel="Total" queryTableFieldId="1"/>` +
		`<tableColumn id="2" name="Qty" totalsRowFunction="custom" dataDxfId="0"><calculatedColumnFormula>ROW()+Sales[[#This Row],[Item]]</calculatedColumnFormula><totalsRowFormula>SUM(Sales[Qty])/2</totalsRowFormula></tableColumn>` +
		`<tableColumn id="9" name="Price"/></tableColumns><tableStyleInfo name="Mine" showFirstColumn="0" showLastColumn="0" showRowStripes="1" showColumnStripes="0"/>` + ext + `</table>`
	const styles = `<dxfs count="2"><dxf><font><b/></font></dxf><dxf><fill><patternFill><bgColor rgb="FF00FF00"/></patternFill></fill></dxf></dxfs>` +
		`<tableStyles count="1" defaultTableStyle="Mine"><tableStyle name="Mine" pivot="0" count="1"><tableStyleElement type="wholeTable" dxfId="1"/></tableStyle></tableStyles>`
	src := tableXlsx(t, table, query, styles)

	wb := openBook(t, src)
	s := wb.Sheets()[0]
	sales, ok := s.Table("Sales")
	if !ok || sales.Style() != "Mine" || !sales.TotalRow() || !sales.BandedRows() || !sales.FilterButtons() {
		t.Fatalf("tables %+v", s.model.Tables)
	}
	got := written(t, wb)
	const five = `<totalsRowFormula>5</totalsRowFormula></tableColumn>` // what the cells of the total row hold
	wantIn(t, got, "xl/tables/table1.xml", ` id="7" name="ExternalData_1" displayName="Sales" ref="A1:C6" tableType="queryTable" headerRowDxfId="0" totalsRowCount="1">`+filter+order,
		`<tableColumn id="4" name="Item" uniqueName="4" queryTableFieldId="1" totalsRowFunction="custom">`+five,
		`<tableColumn id="2" name="Qty" dataDxfId="0" totalsRowFunction="custom"><calculatedColumnFormula>ROW()+Sales[[#This Row],[Item]]</calculatedColumnFormula>`+five,
		`<tableColumn id="9" name="Price" totalsRowFunction="custom">`+five+`</tableColumns><tableStyleInfo name="Mine" showFirstColumn="0" showLastColumn="0" showRowStripes="1" showColumnStripes="0"/>`+ext+`</table>`)
	wantIn(t, got, "xl/tables/_rels/table1.xml.rels", `Id="rId8"`, `Target="../queryTables/queryTable1.xml"`)
	wantIn(t, got, "xl/styles.xml", styles)

	// With a text and a formula in the cells, those are the label and the total.
	check(t, s.SetCellText("A6", "Total"))
	check(t, s.SetCellFormula("B6", "SUM(Sales[Qty])/2"))
	wantIn(t, written(t, wb), "xl/tables/table1.xml", `totalsRowLabel="Total"/>`, `totalsRowFunction="custom">`, `</calculatedColumnFormula><totalsRowFormula>SUM(Sales[Qty])/2</totalsRowFormula></tableColumn>`)

	// Without total row, what the columns showed in it is what they show again
	// once it is back.
	check(t, sales.SetTotalRow(false))
	got = written(t, wb)
	wantIn(t, got, "xl/tables/table1.xml", ` headerRowDxfId="0">`, `<filterColumn`, `totalsRowLabel="Total"/>`, `totalsRowFunction="custom">`, `<totalsRowFormula>SUM(Sales[Qty])/2</totalsRowFormula>`)
	wantIn(t, got, "xl/tables/table1.xml", `<autoFilter ref="A1:C6"><filterColumn`)

	// Of other columns, the filter and the order are of no use.
	check(t, sales.SetRef("A1:B6"))
	got = written(t, wb)
	wantIn(t, got, "xl/tables/table1.xml", `ref="A1:B6"`, `<autoFilter ref="A1:B6"/><tableColumns count="2"><tableColumn id="4"`)
	check(t, sales.SetRef("A1:C6"))
	wantIn(t, written(t, wb), "xl/tables/table1.xml", `<tableColumn id="4"`, `<tableColumn id="2"`, `<tableColumn id="1" name="Price"/>`)
	sales.SetFilterButtons(false)
	wantNone(t, written(t, wb), "xl/tables/table1.xml", "autoFilter")

	// Its buttons hidden one by one, a filter shows none.
	hidden := `<filterColumn colId="0" hiddenButton="1"/><filterColumn colId="1" hiddenButton="1"/><filterColumn colId="2" hiddenButton="1"/>`
	wb = openBook(t, tableXlsx(t, strings.Replace(table, filter, `<autoFilter ref="A1:C5">`+hidden+`</autoFilter>`, 1), query, styles))
	sales, _ = wb.Sheets()[0].Table("Sales")
	if sales.FilterButtons() {
		t.Error("a table whose buttons are hidden shows them")
	}
	wantIn(t, written(t, wb), "xl/tables/table1.xml", hidden)
	sales.SetFilterButtons(true)
	wantIn(t, written(t, wb), "xl/tables/table1.xml", `<autoFilter ref="A1:C5"/>`)
}

// Excel opens a file without the tables it takes for damaged.
func TestReadDamagedXlsxTables(t *testing.T) {
	t.Parallel()

	const root = `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" `
	for name, table := range map[string]string{
		"no cells":     root + `/>`,
		"bad cells":    root + `ref="A0:B"/>`,
		"no row":       root + `ref="A1:C1"/>`,
		"no XML":       `<table`,
		"another part": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`,
	} {
		wb := openBook(t, tableXlsx(t, table, "", ""))
		if n := len(wb.Sheets()[0].Tables()); n != 0 {
			t.Errorf("%s: %d tables", name, n)
		}
		if c, _ := wb.Sheets()[0].Cell("B2"); c.Number != 1 {
			t.Errorf("%s: B2 is %+v", name, c)
		}
	}
	// Without what else it should hold.
	wb := openBook(t, tableXlsx(t, root+`ref="A1:C3" headerRowCount="0"/>`, "", ""))
	wantIn(t, written(t, wb), "xl/tables/table1.xml", `ref="A1:C3" headerRowCount="0"><tableColumns count="3"><tableColumn id="1" name="Column1"/><tableColumn id="2" name="Column2"/>`)
}

// The definitions of the table styles of a file stay as they are, but those of
// the styles that changed.
func TestXlsxTableStyles(t *testing.T) {
	t.Parallel()

	const (
		dxfs = `<dxf><font><b/><sz val="20"/><color theme="4" tint="-0.249977111117893"/><name val="Arial"/></font><fill><patternFill patternType="none"><bgColor indexed="13"/></patternFill></fill>` +
			`<alignment horizontal="center" vertical="top"/><border><top style="thin"><color rgb="FFFF0000"/></top><bottom/><horizontal style="hair"/></border></dxf>` +
			`<dxf><fill><patternFill patternType="solid"><fgColor rgb="FFFF0000"/><bgColor indexed="13"/></patternFill></fill></dxf>`
		mine  = `<tableStyle name="Mine" pivot="0" count="2"><tableStyleElement type="wholeTable" dxfId="0"/><tableStyleElement type="firstRowStripe" size="3" dxfId="1"/></tableStyle>`
		other = `<tableStyle name="Été&#10;2" pivot="0" count="1"><tableStyleElement type="headerRow" dxfId="1"/></tableStyle>`
		pivot = `<tableStyle name="Pivot" table="0" count="1"><tableStyleElement type="pageFieldLabels" dxfId="0"/></tableStyle>`
	)
	styles := `<dxfs count="2">` + dxfs + `</dxfs><tableStyles count="3" defaultTableStyle="Mine">` + mine + pivot + other + `</tableStyles>`
	table := `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" ref="A1:C6"><tableStyleInfo name="Été_x000a_2"/></table>`
	src := tableXlsx(t, table, "", styles)
	wb := openBook(t, src)
	if n := len(wb.TableStyles()); n != 2 {
		t.Fatalf("%d table styles", n)
	}
	if s := wb.Sheets()[0].Tables()[0].Style(); s != "Été\n2" {
		t.Errorf("the table has the style %q", s)
	}
	style, ok := wb.TableStyle("mine")
	if !ok {
		t.Fatal("no style Mine")
	}
	whole, _ := style.Part(TableWhole)
	odd, _ := style.Part(TableOddRows)
	if c, _ := whole.Color(); c.Hex() != "104861" {
		t.Errorf("the text is of color %v", c)
	} else if to, linked := c.Theme(); !linked || to != Accent1 {
		t.Errorf("the text is linked to %v, %v", to, linked)
	}
	if line, c, set := whole.Border(BorderTop); line != BorderThin || c != RGB(255, 0, 0) || !set {
		t.Errorf("its top line: %v %v %v", line, c, set)
	}
	if line, _, set := whole.Border(BorderBottom); line != BorderNone || !set {
		t.Errorf("its bottom line, taken off: %v %v", line, set)
	}
	size, _ := whole.Size()
	if a, _ := whole.Alignment(); whole.Font() != "Arial" || size != Pt(20) || a != AlignCenter {
		t.Errorf("a text in %s of %v, aligned %v", whole.Font(), size, a)
	}
	if c, ok := odd.FillColor(); !ok || c != RGB(255, 255, 0) {
		t.Errorf("the odd rows are filled with %v", c)
	}
	if rows, _ := style.BandSizes(); rows != 3 {
		t.Errorf("bands of %d rows", rows)
	}
	got := written(t, wb)
	wantIn(t, got, "xl/styles.xml", `<dxfs count="2">`+dxfs+`</dxfs><tableStyles count="3" defaultTableStyle="Mine">`+mine+other+pivot+`</tableStyles></styleSheet>`)
	wantIn(t, got, "xl/tables/table1.xml", `<tableStyleInfo name="Été_x000a_2"`)

	// One changed, one added and one of Excel.
	odd.SetFillColor(RGB(0, 0, 255))
	header, err := style.Part(TableHeaderRow)
	check(t, err)
	header.RemoveFill()
	header.SetBold(true)
	header.SetFont("Arial")
	check(t, header.SetBorder(BorderBottom, BorderThick, RGB(1, 2, 3)))
	check(t, header.SetBorder(BorderInsideVertical, BorderNone, Color{}))
	added, err := wb.AddTableStyle("Added")
	check(t, err)
	check(t, added.SetBasedOn("Mine"))
	total, _ := added.Part(TableTotalRow)
	total.SetColor(RGB(9, 9, 9))
	check(t, wb.Sheets()[0].Tables()[0].SetStyle(StyleTableMedium2))
	got = written(t, wb)
	const (
		wholeDxf = `<dxf><font><b/><sz val="20"/><color theme="4" tint="-0.249977111117893"/><name val="Arial"/><family val="2"/></font><fill><patternFill patternType="none"/></fill><alignment horizontal="center"/>` +
			`<border><top style="thin"><color rgb="FFFF0000"/></top><bottom/><horizontal style="thin"><color rgb="FF000000"/></horizontal></border></dxf>`
		headerDxf = `<dxf><font><b/><name val="Arial"/><family val="2"/></font><fill><patternFill patternType="none"/></fill><border><bottom style="thick"><color rgb="FF010203"/></bottom><vertical/></border></dxf>`
		oddDxf    = `<dxf><fill><patternFill patternType="solid"><fgColor rgb="FF0000FF"/><bgColor rgb="FF0000FF"/></patternFill></fill></dxf>`
		totalDxf  = `<dxf><font><color rgb="FF090909"/></font></dxf>`
	)
	wantIn(t, got, "xl/styles.xml", `<dxfs count="9">`+dxfs+wholeDxf+headerDxf+oddDxf+wholeDxf+headerDxf+totalDxf+oddDxf+`</dxfs>`, `<tableStyles count="4" defaultTableStyle="Mine">`+other+
		`<tableStyle name="Mine" pivot="0" count="3"><tableStyleElement type="wholeTable" dxfId="2"/><tableStyleElement type="headerRow" dxfId="3"/><tableStyleElement type="firstRowStripe" size="3" dxfId="4"/></tableStyle>`+
		`<tableStyle name="Added" pivot="0" count="4"><tableStyleElement type="wholeTable" dxfId="5"/><tableStyleElement type="headerRow" dxfId="6"/><tableStyleElement type="totalRow" dxfId="7"/><tableStyleElement type="firstRowStripe" size="3" dxfId="8"/></tableStyle>`+pivot+`</tableStyles>`)
	wantNone(t, got, "xl/styles.xml", "TableStyleMedium2")

	// Read again, they are the same, and nothing changes any more.
	again := resaved(t, wb)
	index, read := wb.model.TableStyles.Index(), again.model.TableStyles.Index()
	for _, s := range wb.model.TableStyles {
		got := read.Style(s.Name)
		if got == nil {
			t.Errorf("the style %q is lost", s.Name)
			continue
		}
		for part, want := range index.Parts(s) {
			if got.Parts[part] != want.OnSheet() {
				t.Errorf("the %v of the style %q read again are\n%+v\nwant\n%+v", TablePart(part), s.Name, got.Parts[part], want.OnSheet())
			}
		}
	}
	if twice := written(t, again); !bytes.Equal(twice["xl/styles.xml"], got["xl/styles.xml"]) {
		t.Errorf("the styles change once saved again:\n%s\nwas\n%s", twice["xl/styles.xml"], got["xl/styles.xml"])
	}
}

// Excel shows its own table styles whatever a file defines under their names:
// those kells read are its own too, and those it changes take another name.
func TestXlsxOwnTableStyles(t *testing.T) {
	t.Parallel()

	const definitions = `<tableStyle name="tablestylemedium2" pivot="0" count="1"><tableStyleElement type="wholeTable" dxfId="0"/></tableStyle>` +
		`<tableStyle name="TableStyleMedium3 2" table="0" count="1"><tableStyleElement type="wholeTable" dxfId="0"/></tableStyle>`
	kept := `<dxfs count="1"><dxf><font><b/></font></dxf></dxfs><tableStyles count="2" defaultTableStyle="TableStyleMedium9">` + definitions + `</tableStyles>`
	table := `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" ref="A1:C6"><tableStyleInfo name="TableStyleMedium2"/></table>`
	wb := openBook(t, tableXlsx(t, table, "", kept))
	read, ok := wb.TableStyle("tableStyleMedium2")
	if !ok || len(wb.TableStyles()) != 1 {
		t.Fatalf("styles %+v", wb.TableStyles())
	}
	part := func(s *TableStyle, p TablePart) *TableStylePart {
		t.Helper()
		f, err := s.Part(p)
		check(t, err)
		return f
	}
	if c, ok := part(read, TableHeaderRow).FillColor(); !ok || c != wb.ThemeColor(Accent1) || c.Hex() != "156082" {
		t.Errorf("the header row is filled with %v", c)
	}
	got := written(t, wb)
	wantIn(t, got, "xl/styles.xml", kept)

	// Two of them changed.
	s := wb.Sheets()[0]
	check(t, s.SetCellText("E1", "Other"))
	other, err := s.AddTable("E1:E3", "Other")
	check(t, err)
	check(t, other.SetStyle(StyleTableMedium3))
	third, _ := wb.TableStyle(StyleTableMedium3)
	for _, changed := range []*TableStyle{read, third} {
		part(changed, TableHeaderRow).SetFillColor(RGB(1, 2, 3))
	}
	got = written(t, wb)
	wantIn(t, got, "xl/styles.xml", `<tableStyle name="TableStyleMedium2 2" pivot="0"`, `<tableStyle name="TableStyleMedium3 3" pivot="0"`, definitions)
	wantIn(t, got, "xl/tables/table1.xml", `<tableStyleInfo name="TableStyleMedium2 2"`)
	wantIn(t, got, "xl/tables/table2.xml", `<tableStyleInfo name="TableStyleMedium3 3"`)
	if n := read.Name(); n != StyleTableMedium2 {
		t.Errorf("once written, the style is called %q", n)
	}
	again := resaved(t, wb)
	for i, table := range again.Sheets()[0].Tables() {
		style, ok := again.TableStyle(table.Style())
		if !ok {
			t.Fatalf("table %d has lost its style", i)
		}
		if c, _ := part(style, TableHeaderRow).FillColor(); c != RGB(1, 2, 3) {
			t.Errorf("the header row of table %d is filled with %v", i, c)
		}
	}
}

// What a file keeps that needs its tables: the slicers that filter them, and the
// pivot tables made from them. The filter of a sheet gives way to a table.
func TestXlsxPartsOfTables(t *testing.T) {
	t.Parallel()

	const (
		slicer = `<slicerCacheDefinition xmlns="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" name="Slicer_Qty" sourceName="Qty"><extLst><x:ext xmlns:x="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:x15="http://schemas.microsoft.com/office/spreadsheetml/2010/11/main" uri="{2F2917AC-EB37-4324-AD4E-5DD8C200BD13}"><x15:tableSlicerCache tableId="1" column="2"/></x:ext></extLst></slicerCacheDefinition>`
		pivot = `<pivotCacheDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" refreshOnLoad="1"><cacheSource type="worksheet"><worksheetSource name="SALES"/></cacheSource>` +
			`<cacheFields count="1"><cacheField name="Sales" numFmtId="0"/></cacheFields></pivotCacheDefinition>`
	)
	wb, s, _ := salesBook(t, Xlsx)
	check(t, s.SetCellNumber("A10", 1))
	parts := written(t, wb)
	edit(t, parts, "xl/_rels/workbook.xml.rels", `</Relationships>`, `<Relationship Id="s" Type="http://schemas.microsoft.com/office/2007/relationships/slicerCache" Target="slicerCaches/slicerCache1.xml"/>`+
		`<Relationship Id="p" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition" Target="pivotCache/pivotCacheDefinition1.xml"/></Relationships>`)
	edit(t, parts, "xl/workbook.xml", `</workbook>`, `<pivotCaches><pivotCache cacheId="1" r:id="p"/></pivotCaches></workbook>`)
	edit(t, parts, "[Content_Types].xml", `</Types>`, `<Override PartName="/xl/slicerCaches/slicerCache1.xml" ContentType="application/vnd.ms-excel.slicerCache+xml"/>`+
		`<Override PartName="/xl/pivotCache/pivotCacheDefinition1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"/></Types>`)
	edit(t, parts, "xl/worksheets/sheet1.xml", `</sheetData>`, `</sheetData><autoFilter ref="A10:C20"><filterColumn colId="0"/></autoFilter>`)
	names := slices.Sorted(maps.Keys(parts))
	src := rebuild(t, parts, names, "xl/slicerCaches/slicerCache1.xml", slicer, "xl/pivotCache/pivotCacheDefinition1.xml", pivot)

	wb = openBook(t, src)
	s, _ = wb.Sheet("Data")
	table, _ := s.Table("sales")
	for name, err := range map[string]error{
		"removing the table": s.RemoveTable(table),
		"removing its sheet": wb.RemoveSheet("Data"),
		"leaving its column": table.SetRef("B2:B6"),
	} {
		if err == nil || !strings.Contains(err.Error(), "slicer") {
			t.Errorf("%s: %v", name, err)
		}
	}
	check(t, table.SetRef("B2:C6"))
	check(t, table.SetName("Orders"))
	got := written(t, wb)
	wantIn(t, got, "xl/pivotCache/pivotCacheDefinition1.xml", `<worksheetSource name="Orders"/>`, `<cacheField name="Sales"`)
	wantIn(t, got, "xl/slicerCaches/slicerCache1.xml", `tableId="1" column="2"`)
	wantIn(t, got, "xl/tables/table1.xml", ` id="1" name="Orders" displayName="Orders" ref="B2:C6"`, `<tableColumn id="2" name="Qty"`)
	wantIn(t, got, "xl/worksheets/sheet1.xml", `</sheetData><autoFilter ref="A10:C20"><filterColumn colId="0"/></autoFilter><tableParts`)
	over, err := s.AddTable("C15:D25", "")
	check(t, err)
	if over.Name() != "Table1" {
		t.Errorf("a table called %q", over.Name())
	}
	wantNone(t, written(t, wb), "xl/worksheets/sheet1.xml", "autoFilter")
	check(t, s.RemoveTable(over))
	wantIn(t, written(t, wb), "xl/worksheets/sheet1.xml", `<autoFilter ref="A10:C20">`)
}

// The table of a file says what each cell of its total row holds, which Excel
// asks for. It takes but texts and formulas there: another value is written as a
// formula, and read as a value.
func TestXlsxTotalRow(t *testing.T) {
	t.Parallel()

	const custom = `name="Qty" totalsRowFunction="custom"><totalsRowFormula>`
	for _, tt := range []struct {
		set         func(wb *Workbook, s *Sheet) error
		cell, table string
	}{
		{func(_ *Workbook, s *Sheet) error { return s.SetCellNumber("C6", -4.5) }, `><f>-4.5</f><v>-4.5</v></c>`, custom + `-4.5<`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellNumber("C6", 1e300) }, `><f>1e+300</f><v>1e+300</v></c>`, custom + `1e+300<`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellBool("C6", true) }, ` t="b"><f>TRUE</f><v>1</v></c>`, custom + `TRUE<`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellBool("C6", false) }, ` t="b"><f>FALSE</f><v>0</v></c>`, custom + `FALSE<`},
		{func(_ *Workbook, s *Sheet) error {
			return s.SetCellDate("C6", time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC))
		}, `><f>46380.75</f><v>46380.75</v></c>`, custom + `46380.75<`},
		{func(wb *Workbook, s *Sheet) error {
			wb.model.Date1904 = true
			return s.SetCellDate("C6", time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
		}, `><f>44918</f><v>44918</v></c>`, custom + `44918<`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellFormula("C6", "C5*2") }, `><f>C5*2</f></c>`, custom + `C5*2<`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellFormula("C6", "SUBTOTAL(101,Sales[Qty])") }, `><f>SUBTOTAL(101,Sales[Qty])</f></c>`, `name="Qty" totalsRowFunction="average"/>`},
		{func(_ *Workbook, s *Sheet) error { return s.SetArrayFormula("C6", "SUBTOTAL(101,Sales[Qty])") },
			`><f t="array" ref="C6:C6">SUBTOTAL(101,Sales[Qty])</f></c>`, `name="Qty" totalsRowFunction="custom"><totalsRowFormula array="1">SUBTOTAL(101,Sales[Qty])<`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellText("C6", "42") }, ` t="s"><v>`, `name="Qty" totalsRowLabel="42"/>`},
		{func(_ *Workbook, s *Sheet) error { return s.SetCellText("C6", "") }, ` t="s"><v>`, `name="Qty"/>`},
		{func(_ *Workbook, s *Sheet) error { return s.ClearCell("C6") }, ``, `name="Qty"/>`},
	} {
		wb, s, _ := salesBook(t, Xlsx)
		check(t, tt.set(wb, s))
		check(t, s.SetCellNumber("E6", 7)) // beside the table
		got := written(t, wb)
		cells := []string{`<c r="B6" t="s">`, `<c r="E6"><v>7</v></c>`}
		if tt.cell != "" {
			cells = slices.Insert(cells, 1, `<c r="C6"`, tt.cell)
		}
		wantIn(t, got, "xl/worksheets/sheet1.xml", cells...)
		wantIn(t, got, "xl/tables/table1.xml", ` totalsRowCount="1">`, tt.table)
		read, _ := resaved(t, wb).Sheet("Data")
		was, _ := s.Cell("C6")
		if got, _ := read.Cell("C6"); got != was {
			t.Errorf("%s: read again, C6 is %+v, was %+v", tt.table, got, was)
		}
	}
}

// The ready-made styles take the colors of the theme of the workbook, which its
// file has: that of kells, or the one of the file it was read from, an xls file
// for instance. An xlsx file without a theme has that of Excel, and gets it once
// saved.
func TestXlsxTheme(t *testing.T) {
	t.Parallel()

	wb, _, _ := salesBook(t, Xlsx)
	wantIn(t, written(t, wb), "xl/theme/theme1.xml", `name="Kells"`, `<a:accent1><a:srgbClr val="4472C4"/></a:accent1>`)
	if th := resaved(t, wb).model.Theme; th != nil {
		t.Errorf("the theme of kells is read %+v", th)
	}

	for c, to := range map[ThemeColor]Color{Accent1: RGB(0x5B, 0x9B, 0xD5), FollowedHyperlink: RGB(0x80, 0, 0x80)} {
		check(t, wb.SetThemeColor(c, to))
	}
	theme := model.DefaultTheme
	theme.Colors[model.Accent1], theme.Colors[model.FollowedHyperlinkColor] = 0x5B9BD5, 0x800080
	got := written(t, wb)
	wantIn(t, got, "xl/theme/theme1.xml", `<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>`, `<a:accent1><a:srgbClr val="5B9BD5"/></a:accent1>`,
		`<a:folHlink><a:srgbClr val="800080"/></a:folHlink>`)
	wantIn(t, got, "xl/_rels/workbook.xml.rels", `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"`)
	wantIn(t, got, "[Content_Types].xml", `<Override PartName="/xl/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	back := resaved(t, wb)
	if th := back.model.Theme; th == nil || *th != theme {
		t.Errorf("the theme read again is %+v, want %+v", th, theme)
	}
	again := written(t, back)
	if !bytes.Equal(again["xl/theme/theme1.xml"], got["xl/theme/theme1.xml"]) {
		t.Error("the theme changes once saved again")
	}

	none := openBook(t, tableXlsx(t, `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="T" displayName="T" ref="A1:C6"><tableColumns count="3">`+
		`<tableColumn id="1" name="Item"/><tableColumn id="2" name="Qty"/><tableColumn id="3" name="Price"/></tableColumns><tableStyleInfo name="TableStyleMedium2"/></table>`, "",
		`<fills count="1"><fill><patternFill patternType="solid"><fgColor theme="5"/></patternFill></fill></fills><cellXfs count="1"><xf fillId="0"/></cellXfs>`))
	s, _ := none.Sheet("Data")
	if f := none.model.Format(s.model.Cell(1, 0).Format); f.Fill != model.Some(none.ThemeColor(Accent2).model()) || none.ThemeColor(Accent2).Hex() != "E97132" {
		t.Errorf("without a theme, accent 2 is %+v", f.Fill)
	}
	if style := none.model.TableStyles.Index().Style("TableStyleMedium2"); style == nil ||
		style.Parts[model.HeaderRow].Fill != model.FillOf(model.Some(none.ThemeColor(Accent1).model())) || none.ThemeColor(Accent1).Hex() != "156082" {
		t.Errorf("without a theme, TableStyleMedium2 is %+v", style)
	}
	wantIn(t, written(t, none), "xl/theme/theme1.xml", `<a:accent1><a:srgbClr val="156082"/></a:accent1><a:accent2><a:srgbClr val="E97132"/></a:accent2>`)
}
