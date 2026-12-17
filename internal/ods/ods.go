// Package ods writes the spreadsheets of LibreOffice Calc: ods.
package ods

import (
	"io"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// defaultSheet is the name of the sheet a workbook without sheets gets:
// office suites open no workbook without one.
const defaultSheet = "Sheet1"

// Write writes wb to w as an ods file.
func Write(w io.Writer, wb *model.Workbook) error {
	return odf.Write(w, odf.MediaSpreadsheet, []odf.Part{
		{Name: "content.xml", Write: odf.XML(writeContent)},
		odf.MetaPart(&wb.Meta, counts(wb)),
	})
}

// counts returns the counts of the content of wb that meta.xml states: its
// sheets, as tables, its cells and its objects.
func counts(wb *model.Workbook) []odf.Count {
	return []odf.Count{{Attr: "meta:table-count", N: 1}, {Attr: "meta:cell-count"}, {Attr: "meta:object-count"}}
}

// writeContent writes content.xml: one empty sheet, whose table holds the
// column and the row that ODF requires.
func writeContent(x *xmlx.Writer) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:table", odf.NSTable)
	x.Attr("office:version", odf.Version)
	x.Start("office:body")
	x.Start("office:spreadsheet")
	x.Start("table:table")
	x.Attr("table:name", defaultSheet)
	x.Start("table:table-column")
	x.End()
	x.Start("table:table-row")
	x.Start("table:table-cell")
	x.End()
	x.End()
	x.End()
	x.End()
	x.End()
	x.End()
}
