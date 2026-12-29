package kells

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// richXlsx returns an xlsx file that holds what kells does not model: a
// theme, names, a link to another workbook, protection, a table, comments,
// a chart, conditional formats with their styles, a data validation, the
// setup of pages, and what depends on cells written again.
func richXlsx(t *testing.T) []byte {
	t.Helper()
	const (
		office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
		main   = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + office + `"`
		ct     = "application/vnd.openxmlformats-officedocument."
		mc     = ` xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" mc:Ignorable="x14ac" xmlns:x14ac="http://schemas.microsoft.com/office/spreadsheetml/2009/9/ac"`
	)
	override := func(name, typ string) string {
		return `<Override PartName="/` + name + `" ContentType="` + ct + typ + `+xml"/>`
	}
	rels := func(list ...string) string {
		var b strings.Builder
		b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
		for i := 0; i < len(list); i += 3 {
			b.WriteString(`<Relationship Id="` + list[i] + `" Type="` + office + "/" + list[i+1] + `" Target="` + list[i+2] + `"`)
			if strings.Contains(list[i+2], "://") {
				b.WriteString(` TargetMode="External"`)
			}
			b.WriteString(`/>`)
		}
		return b.String() + `</Relationships>`
	}
	return buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="bin" ContentType="`+ct+`spreadsheetml.printerSettings"/>`+
			`<Default Extension="vml" ContentType="`+ct+`vmlDrawing"/>`+
			override("xl/workbook.xml", "spreadsheetml.sheet.main")+override("xl/worksheets/sheet1.xml", "spreadsheetml.worksheet")+override("xl/worksheets/sheet2.xml", "spreadsheetml.worksheet")+
			override("xl/styles.xml", "spreadsheetml.styles")+override("xl/theme/theme1.xml", "theme")+override("xl/calcChain.xml", "spreadsheetml.calcChain")+
			override("xl/externalLinks/externalLink1.xml", "spreadsheetml.externalLink")+override("xl/tables/table1.xml", "spreadsheetml.table")+
			override("xl/comments1.xml", "spreadsheetml.comments")+override("xl/drawings/drawing1.xml", "drawing")+override("xl/charts/chart1.xml", "drawingml.chart")+`</Types>`,
		"_rels/.rels", rels("r", "officeDocument", "xl/workbook.xml"),
		"xl/workbook.xml", `<workbook `+main+`><workbookProtection lockStructure="1"/><bookViews><workbookView/></bookViews>`+
			`<sheets><sheet name="Data" sheetId="3" r:id="rId9"/><sheet name="Old" sheetId="7" r:id="rId2"/></sheets>`+
			`<externalReferences><externalReference r:id="rId3"/></externalReferences><definedNames><definedName name="_xlnm.Print_Area" localSheetId="0">Data!$A$1:$C$9</definedName>`+
			`<definedName name="Gone" localSheetId="1">Old!$A$1</definedName><definedName name="Rate" comment="VAT">Data!$C$1</definedName><definedName name="Was" hidden="1">Old!$A$1*2</definedName></definedNames>`+
			`<calcPr calcId="191029" iterate="1" iterateCount="7"/></workbook>`,
		"xl/_rels/workbook.xml.rels", rels("rId9", "worksheet", "worksheets/sheet1.xml", "rId2", "worksheet", "worksheets/sheet2.xml", "rId3", "externalLink", "externalLinks/externalLink1.xml",
			"rId4", "theme", "theme/theme1.xml", "rId5", "styles", "styles.xml", "rId6", "calcChain", "calcChain.xml"),
		"xl/externalLinks/externalLink1.xml", `<externalLink `+main+`><externalBook r:id="rId1"/></externalLink>`,
		"xl/externalLinks/_rels/externalLink1.xml.rels", rels("rId1", "externalLinkPath", "file:///C:/other.xlsx"),
		"xl/theme/theme1.xml", `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Mine"/>`,
		"xl/calcChain.xml", `<calcChain `+main+`><c r="B2" i="3"/></calcChain>`,
		"xl/styles.xml", `<styleSheet `+main+`><numFmts count="2"><numFmt numFmtId="170" formatCode="0.0&quot; kg&quot;"/><numFmt numFmtId="171" formatCode="mm-dd-yy"/></numFmts>`+
			`<fonts><font><sz val="11"/><name val="Calibri"/></font></fonts><cellXfs><xf/><xf numFmtId="16"/><xf numFmtId="14"/><xf numFmtId="171"/><xf numFmtId="170"/></cellXfs>`+
			`<dxfs count="1"><dxf><font><color rgb="FF9C0006"/></font></dxf></dxfs><tableStyles count="0" defaultTableStyle="TableStyleMedium2"/></styleSheet>`,
		"xl/worksheets/sheet1.xml", `<worksheet `+main+mc+`><sheetPr codeName="Sheet1"><tabColor rgb="FF00FF00"/><pageSetUpPr fitToPage="1"/></sheetPr><dimension ref="A1:C9"/>`+
			`<sheetViews><sheetView showGridLines="0" tabSelected="1" zoomScale="85" topLeftCell="A4" workbookViewId="0"><selection activeCell="B9"/></sheetView></sheetViews><sheetFormatPr defaultRowHeight="12.75" x14ac:dyDescent="0.2"/>`+
			`<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Item</t></is></c><c r="B1" t="inlineStr"><is><t xml:space="preserve">Unit
price</t></is></c><c r="C1"><v>0.2</v></c></row>`+
			`<row r="2"><c r="A2" t="inlineStr"><is><t>a</t></is></c><c r="B2"><f>Rate*2</f><v>0.4</v></c><c r="C2"><f>SUM(Items[Item])</f><v>3</v></c></row>`+
			`<row r="3"><c r="A3" t="inlineStr"><is><t>b</t></is></c><c r="B3"><f>[1]Other!A1</f><v>5</v></c><c r="C3" s="1"><v>46374</v></c></row>`+
			`<row r="4"><c r="A4" s="2"><v>46374</v></c><c r="B4" s="3"><v>46374</v></c><c r="C4" s="4"><v>2</v></c></row></sheetData>`+
			`<sheetProtection sheet="1"/><phoneticPr fontId="7"/><conditionalFormatting sqref="C1"><cfRule type="expression" dxfId="0" priority="1"><formula>Old!$A$1&gt;1</formula></cfRule></conditionalFormatting>`+
			`<conditionalFormatting sqref="C2"><cfRule type="cellIs" dxfId="0" priority="2" operator="equal"><formula>3</formula></cfRule></conditionalFormatting>`+
			`<dataValidations count="1"><dataValidation type="list" sqref="C9"><formula1>"a,b"</formula1></dataValidation></dataValidations>`+
			`<hyperlinks><hyperlink ref="A2" r:id="rId1"/></hyperlinks><pageMargins left="1" right="1" top="1" bottom="1" header="0.3" footer="0.3"/>`+
			`<pageSetup orientation="landscape" r:id="rId2"/><drawing r:id="rId3"/><legacyDrawing r:id="rId4"/><picture r:id="rId77"/><tableParts count="1"><tablePart r:id="rId5"/></tableParts></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels", rels("rId1", "hyperlink", "https://example.com/a", "rId2", "printerSettings", "../printerSettings/printerSettings1.bin", "rId3", "drawing", "../drawings/drawing1.xml",
			"rId4", "vmlDrawing", "../drawings/vmlDrawing1.vml", "rId5", "table", "../tables/table1.xml", "rId6", "comments", "../comments1.xml"),
		"xl/worksheets/sheet2.xml", `<worksheet `+main+`><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData><pageMargins left="2" right="2" top="2" bottom="2" header="0" footer="0"/></worksheet>`,
		"xl/printerSettings/printerSettings1.bin", "printer",
		"xl/drawings/drawing1.xml", `<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"/>`,
		"xl/drawings/_rels/drawing1.xml.rels", rels("rId1", "chart", "../charts/chart1.xml", "rId2", "hyperlink", "#Data!A1"),
		"xl/charts/chart1.xml", `<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:f>Old!$A$1:$A$3</c:f><c:f>Data!$C$1</c:f></c:chartSpace>`,
		"xl/drawings/vmlDrawing1.vml", `<xml/>`,
		"xl/comments1.xml", `<comments `+main+`><authors><author>me</author></authors><commentList/></comments>`,
		"xl/tables/table1.xml", `<table `+main+` id="1" name="Items" displayName="Items" ref="A1:B3" headerRowCellStyle="Heading 1"><autoFilter ref="A1:B3"/><tableColumns count="2"><tableColumn id="1" name="Item"/>`+
			`<tableColumn id="2" name="Unit_x000a_price" dataCellStyle="Currency"/></tableColumns></table>`)
}

func TestKeepXlsxParts(t *testing.T) {
	t.Parallel()

	wb := openBook(t, richXlsx(t))
	s, _ := wb.Sheet("Data")
	check(t, s.SetCellNumber("C1", 0.25)) // an edit out of the table
	got := written(t, wb)
	wantIn(t, got, "xl/workbook.xml", `<workbookProtection lockStructure="1"/>`, `<sheets><sheet name="Data"`, `</sheets><externalReferences><externalReference r:id="rId3"/></externalReferences><definedNames>`,
		`<definedName name="_xlnm.Print_Area" localSheetId="0">Data!$A$1:$C$9</definedName>`, `<definedName name="Gone" localSheetId="1">Old!$A$1</definedName>`,
		`<definedName name="Rate" comment="VAT">Data!$C$1</definedName>`, `<definedName name="Was" hidden="1">Old!$A$1*2</definedName></definedNames>`,
		`<calcPr calcId="0" fullCalcOnLoad="1" iterate="1" iterateCount="7"/>`)
	wantIn(t, got, "xl/worksheets/sheet1.xml", `mc:Ignorable="x14ac"`, `<sheetPr codeName="Sheet1"><tabColor rgb="FF00FF00"/><pageSetUpPr fitToPage="1"/></sheetPr>`,
		`<sheetView showGridLines="0" zoomScale="85" tabSelected="1" workbookViewId="0"/>`, `<sheetFormatPr defaultRowHeight="12.75" x14ac:dyDescent="0.2"/>`, `<sheetData>`,
		`<c r="B2"><f>Rate*2</f></c><c r="C2"><f>SUM(Items[Item])</f></c>`, `<c r="B3"><f>[1]Other!A1</f></c>`, `</sheetData><sheetProtection sheet="1"/><conditionalFormatting sqref="C1">`,
		`<conditionalFormatting sqref="C2">`, `<dataValidations count="1">`, `<hyperlinks><hyperlink ref="A2" r:id="`, `<pageMargins left="1"`, `<pageSetup orientation="landscape" r:id="rId2"/>`,
		`<drawing r:id="rId3"/><legacyDrawing r:id="rId4"/><tableParts count="1"><tablePart r:id="rIdK2"/></tableParts></worksheet>`)
	wantNone(t, got, "xl/worksheets/sheet1.xml", "phoneticPr", "<picture", "topLeftCell", "activeCell")
	wantIn(t, got, "xl/styles.xml", `<numFmt numFmtId="170" formatCode="0.0&quot; kg&quot;"/><numFmt numFmtId="171" formatCode="mm-dd-yy"/>`, `<xf numFmtId="16"`, `<xf numFmtId="14"`, `<xf numFmtId="171"`, `<xf numFmtId="170"`,
		`</cellStyles><dxfs count="1">`, `</dxfs><tableStyles count="0" defaultTableStyle="TableStyleMedium2"/></styleSheet>`)
	wantIn(t, got, "xl/theme/theme1.xml", `name="Mine"`)
	wantIn(t, got, "xl/tables/table1.xml", ` id="1" name="Items" displayName="Items" ref="A1:B3"><autoFilter ref="A1:B3"/><tableColumns count="2"><tableColumn id="1" name="Item"/>`+
		`<tableColumn id="2" name="Unit_x000a_price"/></tableColumns><tableStyleInfo showFirstColumn="0"`)
	wantNone(t, got, "xl/tables/table1.xml", "CellStyle")
	wantIn(t, got, "xl/drawings/_rels/drawing1.xml.rels", `Target="../charts/chart1.xml"`, `Target="#Data!A1"`)
	for _, n := range []string{"xl/comments1.xml", "xl/drawings/vmlDrawing1.vml", "xl/printerSettings/printerSettings1.bin", "xl/charts/chart1.xml", "xl/externalLinks/externalLink1.xml"} {
		if got[n] == nil {
			t.Errorf("%s was lost", n)
		}
	}
	if got["xl/calcChain.xml"] != nil {
		t.Error("the order of the formulas was kept")
	}

	// Read and saved again, the file stays the same.
	again := written(t, resaved(t, wb))
	for n, data := range got {
		if n != "docProps/core.xml" && !bytes.Equal(again[n], data) {
			t.Errorf("%s changes once saved again:\n%s\nwas\n%s", n, again[n], data)
		}
	}
	// As ods, the names the formulas of cells may use, and none of the parts.
	wb.format = Ods
	ods := written(t, wb)
	wantIn(t, ods, "content.xml", `<table:table-cell table:formula="of:=Rate*2"/>`, `<table:named-expressions><table:named-range table:name="Gone" table:base-cell-address="$Old.$A$1" table:cell-range-address="$Old.$A$1"/></table:named-expressions></table:table>`,
		`<table:named-expressions><table:named-range table:name="Rate" table:base-cell-address="$Data.$A$1" table:cell-range-address="$Data.$C$1"/><table:named-expression table:name="Was" table:base-cell-address="$Data.$A$1" table:expression="of:=[$Old.$A$1]*2"/></table:named-expressions>`+
			`<table:database-ranges><table:database-range table:name="Items" table:target-range-address="Data.A1:Data.B3" table:display-filter-buttons="true"/></table:database-ranges></office:spreadsheet>`)
	wantNone(t, ods, "content.xml", "_xlnm", "Items[", "Other")
}

func TestKeepOdsFiles(t *testing.T) {
	t.Parallel()

	src := handmadeOds(t, "", `<table:table table:name="Data"><table:table-row><table:table-cell office:value-type="float" office:value="1"/>`+
		`<table:table-cell table:formula="of:=Rate+Shifted+Local" office:value-type="float" office:value="3"/></table:table-row>`+
		`<table:named-expressions><table:named-range table:name="Local" table:base-cell-address="$Data.$A$1" table:cell-range-address=".$A$1:.$A$2"/></table:named-expressions></table:table>`+
		`<table:table table:name="&apos;file:///tmp/b.ods&apos;#$Sheet1"><table:table-row><table:table-cell office:value-type="float" office:value="9"/></table:table-row></table:table>`+
		`<table:named-expressions><table:named-range table:name="Rate" table:base-cell-address="$Data.$B$5" table:cell-range-address="$Data.$A$1"/>`+
		`<table:named-expression table:name="Shifted" table:base-cell-address="$Data.$B$5" table:expression="of:=[$Data.C6]*2"/>`+
		`<table:named-expression table:name="Out" table:base-cell-address="$Data.$B$5" table:expression="[$Data.A1]"/>`+
		`<table:named-expression table:name="Bare" table:base-cell-address="$Data.$A$1" table:expression="OFFSET([.$A$1];1;0)"/></table:named-expressions>`,
		`<config:config-item-map-entry config:name="Data"><config:config-item config:name="ZoomValue" config:type="int">85</config:config-item><config:config-item config:name="ShowGrid" config:type="boolean">false</config:config-item></config:config-item-map-entry>`)
	files, entries := readZip(t, src)
	src = rebuild(t, files, entries, "Configurations2/accelerator/current.xml", "<keys/>")
	wb := openBook(t, src)
	if n := sheetNames(wb); !reflect.DeepEqual(n, []string{"*Data"}) {
		t.Errorf("sheets %v", n)
	}
	want := []model.Name{{Name: "Local", Sheet: wb.model.Sheets[0], Formula: "Data!$A$1:$A$2"}, {Name: "Rate", Formula: "Data!$A$1"},
		{Name: "Shifted", Formula: "Data!B2*2"}, {Name: "Bare", Formula: "OFFSET($A$1,1,0)"}}
	if !reflect.DeepEqual(wb.model.Names, want) {
		t.Errorf("names\n%+v, want\n%+v", wb.model.Names, want)
	}
	got := written(t, wb)
	wantIn(t, got, "settings.xml", `<config:config-item-map-entry config:name="Data"><config:config-item config:name="ZoomValue" config:type="int">85</config:config-item><config:config-item config:name="ShowGrid" config:type="boolean">false</config:config-item></config:config-item-map-entry>`)
	if string(got["Configurations2/accelerator/current.xml"]) != "<keys/>" {
		t.Error("a file of the package was lost")
	}
	if again := resaved(t, wb); len(again.model.Names) != 4 || again.model.Names[2].Formula != "Data!B2*2" {
		t.Errorf("names once saved %+v", again.model.Names)
	}
	// In xlsx, but the name Excel refuses.
	wb.format = Xlsx
	x := written(t, wb)
	wantIn(t, x, "xl/workbook.xml", `<definedNames><definedName name="Local" localSheetId="0">Data!$A$1:$A$2</definedName><definedName name="Rate">Data!$A$1</definedName><definedName name="Shifted">Data!B2*2</definedName></definedNames>`)
	wantIn(t, x, "xl/worksheets/sheet1.xml", `<f>Rate+Shifted+Local</f>`)
}
