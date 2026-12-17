// Package ods writes the spreadsheets of LibreOffice Calc: ods.
package ods

import (
	"io"
	"strconv"
	"strings"
	"time"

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
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, wb, sheets) })},
		odf.MetaPart(&wb.Meta),
	})
}

// writeContent writes content.xml: the styles of the dates, the date the
// workbook counts dates from when it is not the usual one, then the
// sheets.
func writeContent(x *xmlx.Writer, wb *model.Workbook, sheets []*model.Sheet) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:table", odf.NSTable)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:number", nsNumber)
	x.Attr("xmlns:xlink", odf.NSXLink)
	x.Attr("office:version", odf.Version)
	if hasDates(sheets) {
		x.Start("office:automatic-styles")
		x.Raw(dateStyles)
		x.End()
	}
	x.Start("office:body")
	x.Start("office:spreadsheet")
	if wb.Date1904 {
		x.Raw(`<table:calculation-settings><table:null-date table:date-value="1904-01-01"/></table:calculation-settings>`)
	}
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
// as LibreOffice shows it, a paragraph per line, in a hyperlink when the
// cell has one.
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
	case model.BoolCell:
		text = "FALSE"
		if c.Bool {
			text = "TRUE"
		}
		x.Attr("office:value-type", "boolean")
		x.Attr("office:boolean-value", strconv.FormatBool(c.Bool))
	case model.DateCell:
		value, style := c.Time.Format("2006-01-02T15:04:05.999999999"), "ce2"
		text = c.Time.Format(time.DateTime)
		if c.Time.Equal(c.Time.Truncate(24 * time.Hour)) {
			value, style, text = c.Time.Format(time.DateOnly), "ce1", c.Time.Format(time.DateOnly)
		}
		x.Attr("table:style-name", style)
		x.Attr("office:value-type", "date")
		x.Attr("office:date-value", value)
	}
	for _, line := range strings.Split(text, "\n") {
		x.Start("text:p")
		if c.Link != "" {
			x.Start("text:a")
			x.Attr("xlink:type", "simple")
			x.Attr("xlink:href", c.Link)
		}
		odf.WriteText(x, line, true)
		if c.Link != "" {
			x.End()
		}
		x.End()
	}
	x.End()
}

const nsNumber = "urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"

// dateStyles are the styles of the cells of dates, ISO as kells shows
// them: ce1 for a date, ce2 for a date and time.
const dateStyles = `<number:date-style style:name="N1"><number:year number:style="long"/><number:text>-</number:text>` +
	`<number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/></number:date-style>` +
	`<number:date-style style:name="N2"><number:year number:style="long"/><number:text>-</number:text>` +
	`<number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/><number:text> </number:text>` +
	`<number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/><number:text>:</number:text>` +
	`<number:seconds number:style="long"/></number:date-style>` +
	`<style:style style:name="ce1" style:family="table-cell" style:data-style-name="N1"/>` +
	`<style:style style:name="ce2" style:family="table-cell" style:data-style-name="N2"/>`

// hasDates reports whether a cell of sheets holds a date.
func hasDates(sheets []*model.Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if c.Type == model.DateCell {
					return true
				}
			}
		}
	}
	return false
}

// repeat states that an element stands for n columns or rows, when n > 1.
func repeat(x *xmlx.Writer, attr string, n int) {
	if n > 1 {
		x.AttrInt(attr, int64(n))
	}
}
