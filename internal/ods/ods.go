// Package ods writes and reads the spreadsheets of LibreOffice Calc: ods.
package ods

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Codec reads and writes ods files: see [codec.Codec].
type Codec struct{}

// Write writes wb to w as an ods file.
func (Codec) Write(w io.Writer, wb *model.Workbook, _ codec.Options) error {
	sheets := wb.Sheets
	if len(sheets) == 0 {
		sheets = []*model.Sheet{{Name: model.DefaultSheetName}}
	}
	known := formula.Known{Names: map[string]bool{}}
	for i := range wb.Names {
		if n := &wb.Names[i]; states(n) {
			known.Names[strings.ToUpper(n.Name)] = true
		}
	}
	original := sheets
	sheets = make([]*model.Sheet, len(original))
	for i, sh := range original {
		sheets[i] = formula.Stated(sh, known)
	}
	d := drawingsOf(sheets)
	parts := append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, wb, original, sheets, d) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, wb, d) })},
		odf.MetaPart(&wb.Meta),
	}, d.pictures.Parts()...)
	if active := wb.ActiveSheet(sheets); needsSettings(sheets, active) {
		parts = append(parts, odf.Part{Name: "settings.xml", Write: odf.XML(func(x *xmlx.Writer) { writeSettings(x, sheets, active) })})
	}
	parts = append(parts, odf.Kept(wb.Original, formatName, parts)...)
	return odf.Write(w, odf.MediaSpreadsheet, odf.WithModifyPassword(parts, model.ODFHash(wb.ModifyPassword)))
}

// writeContent writes content.xml: the styles of the cells, how formulas are
// computed and the date the workbook counts dates from, then the sheets, as
// the file states them, and the names, those of each sheet of original with
// it.
func writeContent(x *xmlx.Writer, wb *model.Workbook, original, sheets []*model.Sheet, d *drawings) {
	styles := newCellStyles(wb)
	d.addFonts(sheets, &styles.fonts)
	layout := newLayoutStyles(sheets)
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for i := range r.Cells {
				styles.add(&r.Cells[i])
			}
		}
		for _, r := range sh.Rows {
			styles.add(&model.Cell{Format: r.Format})
		}
		for _, c := range sh.Columns {
			styles.add(&model.Cell{Format: c.Format})
		}
		for _, m := range sh.Merges {
			styles.addMerged(sh, m, mergedCell(sh, m))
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
	x.Attr("xmlns:loext", odf.NSLoext)
	x.Attr("xmlns:draw", odf.NSDraw)
	if d.graphics.Extruded() {
		x.Attr("xmlns:dr3d", odf.NSDR3D)
	}
	if model.HasFormulas(sheets) || len(wb.Names) > 0 {
		// The namespace of the formulas, whose prefix, of:=, LibreOffice
		// reads as one.
		x.Attr("xmlns:of", nsOF)
	}
	if layout.tabColors() {
		x.Attr("xmlns:tableooo", nsTableOOo)
	}
	x.Attr("office:version", odf.Version)
	styles.fonts.Write(x)
	if len(styles.order) > 0 || !layout.empty() || d.count > 0 {
		x.Start("office:automatic-styles")
		layout.write(x)
		styles.write(x)
		d.graphics.Write(x)
		d.text.WriteStyles(x)
		x.End()
	}
	x.Start("office:body")
	x.Start("office:spreadsheet")
	writeCalculation(x, wb)
	for i, sh := range sheets {
		writeSheet(x, sh, styles, layout, wb.Date1904, d, func() { writeNames(x, wb.Names, original[i], sh.Name) })
	}
	writeNames(x, wb.Names, nil, sheets[0].Name)
	x.End()
	x.End()
	x.End()
}

// mergedCell returns the cell the merged range m of sh starts with.
func mergedCell(sh *model.Sheet, m model.CellRange) *model.Cell {
	if c := sh.Cell(m.Top, m.Left); c != nil {
		return c
	}
	return &model.Cell{Col: m.Left, Format: sh.FormatAt(m.Top, m.Left)}
}

// writeCell writes a cell as element, a table:table-cell or a
// table:covered-table-cell: its style, by its place, 0 for none, the cells
// it spans when it starts
// the merged range m, its type, its value, and its text as its number
// format shows it, a paragraph per line, in a hyperlink when the cell has
// one.
func writeCell(x *xmlx.Writer, element string, c *model.Cell, style int, styles *cellStyles, date1904 bool, m, array *model.CellRange, inside func()) {
	x.Start(element)
	defer func() {
		if inside != nil {
			inside() // the drawings of the cell, after its text
		}
		x.End()
	}()
	if m != nil {
		x.AttrInt("table:number-columns-spanned", int64(m.Right-m.Left+1))
		x.AttrInt("table:number-rows-spanned", int64(m.Bottom-m.Top+1))
	}
	var f model.CellFormat
	typ := "float"
	switch {
	case style > 0:
		f, typ = styles.order[style-1], styles.types[style-1]
		x.Attr("table:style-name", styles.names[style-1])
	case style == reset:
		x.Attr("table:style-name", "Default")
	}
	text := c.Text
	switch c.Type {
	case model.NoValue:
		return
	case model.FormulaCell:
		// No value nor text: office suites compute the formula on open,
		// LibreOffice all those of a file it did not write.
		x.Attr("table:formula", formula.ToODF(c.Text))
		if array != nil {
			x.AttrInt("table:number-matrix-columns-spanned", int64(array.Right-array.Left+1))
			x.AttrInt("table:number-matrix-rows-spanned", int64(array.Bottom-array.Top+1))
		}
		return
	case model.TextCell:
		x.Attr("office:value-type", "string")
	case model.NumberCell:
		value := strconv.FormatFloat(c.Number, 'g', -1, 64)
		text = value
		if f.NumFmt != "" {
			text = numfmt.Format(c.Number, f.NumFmt, date1904)
		}
		if typ != "percentage" {
			typ = "float"
		}
		x.Attr("office:value-type", typ)
		x.Attr("office:value", value)
	case model.BoolCell:
		text = "FALSE"
		if c.Bool {
			text = "TRUE"
		}
		x.Attr("office:value-type", "boolean")
		x.Attr("office:boolean-value", strconv.FormatBool(c.Bool))
	case model.DateCell:
		days := numfmt.Serial(c.Time, date1904)
		text = numfmt.Format(days, f.NumFmt, date1904)
		if typ == "time" && days < 61 {
			// A time of day or a duration, such as 36:00:00: before March
			// 1900, LibreOffice counts dates from another day than Excel.
			x.Attr("office:value-type", "time")
			x.Attr("office:time-value", formatDuration(days))
			break
		}
		t := c.Time
		if !date1904 && days >= 0 && days < 1 {
			t = t.AddDate(0, 0, -1) // to day0
		}
		x.Attr("office:value-type", "date")
		if t.Equal(t.Truncate(24 * time.Hour)) {
			x.Attr("office:date-value", t.Format(time.DateOnly))
		} else {
			x.Attr("office:date-value", t.Format("2006-01-02T15:04:05.999999999"))
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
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
}

// day0 is the date LibreOffice gives a time of day alone. That of Excel,
// whose 1900 has a 29 February, is the next day.
var day0 = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

// formatDuration returns days as the value of an office:time-value, to the
// millisecond: PT36H00M00S for 1.5.
func formatDuration(days float64) string {
	ms := int64(math.Round(days * 86400000))
	sign := ""
	if ms < 0 {
		sign, ms = "-", -ms
	}
	s := fmt.Sprintf("%sPT%02dH%02dM%02d", sign, ms/3600000, ms/60000%60, ms/1000%60)
	if ms%1000 != 0 {
		s += fmt.Sprintf(".%03d", ms%1000)
	}
	return s + "S"
}

const (
	nsOF     = "urn:oasis:names:tc:opendocument:xmlns:of:1.2"
	nsNumber = "urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"
)

// repeat states that an element stands for n columns or rows, when n > 1.
func repeat(x *xmlx.Writer, attr string, n int) {
	if n > 1 {
		x.AttrInt(attr, int64(n))
	}
}

// writeStyles writes styles.xml: the default format of the cells, that of
// wb, or Calibri of 11 points as in the xlsx files kells writes, which
// LibreOffice shows with Carlito, of the same size. It is written as the
// style Default too, as LibreOffice takes but the font and the size of the
// default style of a family.
func writeStyles(x *xmlx.Writer, wb *model.Workbook, d *drawings) {
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:draw", odf.NSDraw) // for the markers of arrowheads, the dashes of outlines and gradients
	if odf.Gradiented(d.graphics) {
		x.Attr("xmlns:loext", odf.NSLoext)
	}
	if odf.FillImaged(d.graphics) {
		x.Attr("xmlns:xlink", odf.NSXLink)
	}
	x.Attr("office:version", odf.Version)
	f := wb.CellText(model.RunFormat{})
	f.EastAsianFont, f.ComplexFont = f.Font, f.Font
	var fonts odf.Fonts
	fonts.Add(f)
	fonts.Write(x)
	x.Start("office:styles")
	odf.WriteDrawStyles(x, d.graphics)
	if d.count > 0 {
		// The text of shapes in the font of the cells, as in xlsx.
		x.Start("style:default-style")
		x.Attr("style:family", "graphic")
		odf.WriteTextProperties(x, model.RunFormat{Font: f.Font, Size: f.Size})
		x.End()
	}
	x.Start("style:default-style")
	x.Attr("style:family", "table-cell")
	odf.WriteTextProperties(x, f)
	x.End()
	x.Start("style:style")
	x.Attr("style:name", "Default")
	x.Attr("style:family", "table-cell")
	odf.WriteTextProperties(x, f)
	x.End()
	x.End()
	x.End()
}
