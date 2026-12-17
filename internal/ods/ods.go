// Package ods writes the spreadsheets of LibreOffice Calc: ods.
package ods

import (
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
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
		{Name: "styles.xml", Write: odf.XML(writeStyles)},
		odf.MetaPart(&wb.Meta),
	})
}

// writeContent writes content.xml: the styles of the dates, the date the
// workbook counts dates from when it is not the usual one, then the
// sheets.
func writeContent(x *xmlx.Writer, wb *model.Workbook, sheets []*model.Sheet) {
	styles := newCellStyles(wb)
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for i := range r.Cells {
				styles.add(&r.Cells[i])
			}
		}
	}
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:table", odf.NSTable)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:number", nsNumber)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:xlink", odf.NSXLink)
	x.Attr("xmlns:loext", nsLoext)
	x.Attr("office:version", odf.Version)
	styles.fonts.Write(x)
	if len(styles.order) > 0 {
		x.Start("office:automatic-styles")
		styles.write(x)
		x.End()
	}
	x.Start("office:body")
	x.Start("office:spreadsheet")
	if wb.Date1904 {
		x.Raw(`<table:calculation-settings><table:null-date table:date-value="1904-01-01"/></table:calculation-settings>`)
	}
	for _, sh := range sheets {
		writeSheet(x, sh, styles, wb.Date1904)
	}
	x.End()
	x.End()
	x.End()
}

// writeSheet writes the table of sh: its columns, then its rows, the empty
// ones and the empty cells between those with values each written once
// with the number of times they repeat. ODF requires a column and a row in
// every table, even an empty one.
func writeSheet(x *xmlx.Writer, sh *model.Sheet, styles *cellStyles, date1904 bool) {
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
		writeRow(x, r, styles, date1904)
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

func writeRow(x *xmlx.Writer, r model.Row, styles *cellStyles, date1904 bool) {
	x.Start("table:table-row")
	next := 0 // the next column to write
	for i := range r.Cells {
		c := &r.Cells[i]
		if c.Col > next {
			x.Start("table:table-cell")
			repeat(x, "table:number-columns-repeated", c.Col-next)
			x.End()
		}
		writeCell(x, c, styles, date1904)
		next = c.Col + 1
	}
	if next == 0 {
		x.Start("table:table-cell")
		x.End()
	}
	x.End()
}

// writeCell writes a cell: its style, its type, its value, and its text
// as its number format shows it, a paragraph per line, in a hyperlink when
// the cell has one.
func writeCell(x *xmlx.Writer, c *model.Cell, styles *cellStyles, date1904 bool) {
	x.Start("table:table-cell")
	var f model.CellFormat
	if i := styles.add(c); i != 0 {
		f = styles.order[i-1]
		x.Attr("table:style-name", styles.names[i-1])
	}
	text := c.Text
	switch c.Type {
	case model.NoValue:
		x.End()
		return
	case model.TextCell:
		x.Attr("office:value-type", "string")
	case model.NumberCell:
		value := strconv.FormatFloat(c.Number, 'g', -1, 64)
		text = value
		if f.NumFmt != "" {
			text = numfmt.Format(c.Number, f.NumFmt, date1904)
		}
		if valueType(f.NumFmt) == "percentage" {
			x.Attr("office:value-type", "percentage")
		} else {
			x.Attr("office:value-type", "float")
		}
		x.Attr("office:value", value)
	case model.BoolCell:
		text = "FALSE"
		if c.Bool {
			text = "TRUE"
		}
		x.Attr("office:value-type", "boolean")
		x.Attr("office:boolean-value", strconv.FormatBool(c.Bool))
	case model.DateCell:
		x.Attr("office:value-type", "date")
		if c.Time.Equal(c.Time.Truncate(24 * time.Hour)) {
			x.Attr("office:date-value", c.Time.Format(time.DateOnly))
		} else {
			x.Attr("office:date-value", c.Time.Format("2006-01-02T15:04:05.999999999"))
		}
		text = numfmt.Format(numfmt.Serial(c.Time, date1904), f.NumFmt, date1904)
	}
	for _, line := range strings.Split(text, "\n") {
		x.Start("text:p")
		if c.Link != "" {
			x.Start("text:a")
			x.Attr("xlink:type", "simple")
			x.Attr("xlink:href", odf.Href(c.Link))
		}
		odf.WriteText(x, line, true)
		if c.Link != "" {
			x.End()
		}
		x.End()
	}
	x.End()
}

const (
	nsNumber = "urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"
	nsLoext  = "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"
)

// repeat states that an element stands for n columns or rows, when n > 1.
func repeat(x *xmlx.Writer, attr string, n int) {
	if n > 1 {
		x.AttrInt(attr, int64(n))
	}
}

// writeStyles writes styles.xml: the default format of the cells,
// Calibri of 11 points as in the xlsx files kells writes, which
// LibreOffice shows with Carlito, of the same size.
func writeStyles(x *xmlx.Writer) {
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("office:version", odf.Version)
	x.Raw(`<office:font-face-decls><style:font-face style:name="Calibri" svg:font-family="Calibri"/></office:font-face-decls>`)
	x.Start("office:styles")
	x.Raw(`<style:default-style style:family="table-cell"><style:text-properties style:font-name="Calibri" fo:font-size="11pt"` +
		` style:font-name-asian="Calibri" style:font-size-asian="11pt" style:font-name-complex="Calibri" style:font-size-complex="11pt"/></style:default-style>`)
	x.End()
	x.End()
}
