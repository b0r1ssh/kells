// Package xlsx writes the workbooks of Excel: xlsx.
package xlsx

import (
	"io"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsMain = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"

	relWorksheet = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"
	relStyles    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"

	// ContentType is the content type of the main part of an xlsx file.
	ContentType   = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	typeWorksheet = "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"
	typeStyles    = "application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"

	workbookName = "xl/workbook.xml"
	sheetName    = "xl/worksheets/sheet1.xml"
	stylesName   = "xl/styles.xml"
)

// defaultSheet is the name of the sheet a workbook without sheets gets:
// Excel opens no workbook without one.
const defaultSheet = "Sheet1"

// stylesXML holds the styles every workbook needs: the default font, the
// two fills Excel reserves, no border, and the Normal cell style.
const stylesXML = xmlx.Declaration + `<styleSheet xmlns="` + nsMain + `">` +
	`<fonts count="1"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

// Write writes wb to w as an xlsx file.
func Write(w io.Writer, wb *model.Workbook) error {
	// Excel states no counts in the extended properties of a workbook.
	props, rels := opc.Properties(&wb.Meta, nil)
	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: workbookName}}, rels...)),
		{Name: workbookName, ContentType: ContentType, Write: opc.XML(writeWorkbook)},
		opc.RelsPart(workbookName, []opc.Rel{
			{Type: relWorksheet, Target: "worksheets/sheet1.xml"},
			{Type: relStyles, Target: "styles.xml"},
		}),
		{Name: sheetName, ContentType: typeWorksheet, Write: opc.XML(writeSheet)},
		{Name: stylesName, ContentType: typeStyles, Write: opc.Static(stylesXML)},
	}
	return opc.Write(w, append(parts, props...))
}

func writeWorkbook(x *xmlx.Writer) {
	x.Start("workbook")
	x.Attr("xmlns", nsMain)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Start("bookViews")
	x.Start("workbookView")
	x.End()
	x.End()
	x.Start("sheets")
	x.Start("sheet")
	x.Attr("name", defaultSheet)
	x.Attr("sheetId", "1")
	x.Attr("r:id", "rId1")
	x.End()
	x.End()
	x.End()
}

func writeSheet(x *xmlx.Writer) {
	x.Start("worksheet")
	x.Attr("xmlns", nsMain)
	x.Start("sheetData")
	x.End()
	x.End()
}
