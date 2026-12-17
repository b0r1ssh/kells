// Package ods writes the spreadsheets of LibreOffice Calc: ods.
package ods

import (
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// defaultSheet is the name of the sheet a workbook without sheets gets:
// office suites open no workbook without one.
const defaultSheet = "Sheet1"

// Write writes wb to w as an ods file.
func Write(w io.Writer, wb *model.Workbook) error {
	sheets := wb.Sheets
	if len(sheets) == 0 {
		sheets = []*model.Sheet{{Name: defaultSheet}}
	}
	return odf.Write(w, odf.MediaSpreadsheet, []odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, sheets) })},
		odf.MetaPart(&wb.Meta),
	})
}

func writeContent(x *xmlx.Writer, sheets []*model.Sheet) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:table", odf.NSTable)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("office:version", odf.Version)
	x.Start("office:body")
	x.Start("office:spreadsheet")
	for _, sh := range sheets {
		writeSheet(x, sh)
	}
	x.End()
	x.End()
	x.End()
}

// writeSheet writes the table of sh: its columns, then its rows, the empty
// ones and the empty cells between those with values each written once
// with the number of times they repeat. ODF requires a column and a row in
// every table, even an empty one.
func writeSheet(x *xmlx.Writer, sh *model.Sheet) {
	x.Start("table:table")
	x.Attr("table:name", sh.Name)
	cols := 1
	for _, r := range sh.Rows {
		if n := len(r.Cells); n > 0 {
			cols = max(cols, r.Cells[n-1].Col+1)
		}
	}
	x.Start("table:table-column")
	repeat(x, "table:number-columns-repeated", cols)
	x.End()
	next := 0 // the next row to write
	for _, r := range sh.Rows {
		if r.Index > next {
			x.Start("table:table-row")
			repeat(x, "table:number-rows-repeated", r.Index-next)
			x.Start("table:table-cell")
			x.End()
			x.End()
		}
		writeRow(x, r)
		next = r.Index + 1
	}
	if next == 0 {
		x.Start("table:table-row")
		x.Start("table:table-cell")
		x.End()
		x.End()
	}
	x.End()
}

func writeRow(x *xmlx.Writer, r model.Row) {
	x.Start("table:table-row")
	next := 0 // the next column to write
	for _, c := range r.Cells {
		if c.Col > next {
			x.Start("table:table-cell")
			repeat(x, "table:number-columns-repeated", c.Col-next)
			x.End()
		}
		writeCell(x, c)
		next = c.Col + 1
	}
	if next == 0 {
		x.Start("table:table-cell")
		x.End()
	}
	x.End()
}

// writeCell writes a cell with a value: its type, its value, and its text
// as LibreOffice shows it, a paragraph per line.
func writeCell(x *xmlx.Writer, c model.Cell) {
	x.Start("table:table-cell")
	text := c.Text
	switch c.Type {
	case model.TextCell:
		x.Attr("office:value-type", "string")
	case model.NumberCell:
		text = strconv.FormatFloat(c.Number, 'g', -1, 64)
		x.Attr("office:value-type", "float")
		x.Attr("office:value", text)
	}
	for _, line := range strings.Split(text, "\n") {
		x.Start("text:p")
		odf.WriteText(x, line, true)
		x.End()
	}
	x.End()
}

// repeat states that an element stands for n columns or rows, when n > 1.
func repeat(x *xmlx.Writer, attr string, n int) {
	if n > 1 {
		x.AttrInt(attr, int64(n))
	}
}
