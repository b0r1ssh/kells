// Package xlsx writes and reads the workbooks of Excel: xlsx.
package xlsx

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsMain = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"

	relWorksheet     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"
	relSharedStrings = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings"

	// ContentType is the content type of the main part of an xlsx file.
	ContentType       = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	typeWorksheet     = "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"
	typeStyles        = "application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"
	typeSharedStrings = "application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"

	workbookName      = "xl/workbook.xml"
	stylesName        = "xl/styles.xml"
	sharedStringsName = "xl/sharedStrings.xml"
	themeName         = "xl/theme/theme1.xml"
)

// Codec reads and writes xlsx files: see [codec.Codec].
type Codec struct{}

// Write writes wb to w as an xlsx file, with what it keeps of the xlsx file
// it was read from. opts.Dir is the folder of the file written, from which
// relative links to pictures become file URLs, or empty when unknown: see
// [opc.LinkTarget].
func (Codec) Write(w io.Writer, wb *model.Workbook, opts codec.Options) error {
	props, rels := opc.Properties(&wb.Meta)
	sheets := make([]*model.Sheet, len(wb.Sheets))
	for i, sh := range wb.Sheets {
		sheets[i] = sh.Titled()
	}
	if len(sheets) == 0 {
		sheets = []*model.Sheet{{Name: model.DefaultSheetName}}
	}
	// The names of the parts written, which those kept may not take.
	written := append([]opc.Part{{Name: workbookName}, {Name: opc.RelsName(workbookName)}, {Name: stylesName}, {Name: sharedStringsName}}, props...)
	tables := 0
	for i, sh := range sheets {
		written = append(written, opc.Part{Name: sheetName(i)}, opc.Part{Name: opc.RelsName(sheetName(i))})
		for range sh.Tables {
			tables++
			written = append(written, opc.Part{Name: tableName(tables)}, opc.Part{Name: opc.RelsName(tableName(tables))})
		}
	}
	original, themed := dml.WithTheme(wb.Original.Of(formatName), wb.Theme)
	if !themed {
		written = append(written, opc.Part{Name: themeName})
	}
	media := &mediaSet{}
	drawings := make([]*sheetDrawing, len(sheets))
	for i, sh := range sheets {
		drawings[i] = drawingOf(wb, sh, i, media, &written)
	}
	b := &bookWriter{wb: wb, kept: keptOf(original, sheets, written)}
	b.known = formula.Known{Names: map[string]bool{}, Tables: formula.TablesOf(sheets), Self: true, Scoped: true}
	var names map[string]string
	if b.kept != nil {
		names = b.kept.names
	}
	for _, d := range drawings {
		if d != nil {
			d.settle(original, b.kept)
		}
	}
	for _, n := range wb.Names {
		if b.states(&n) {
			b.known.Names[strings.ToUpper(n.Name)] = true
		}
	}
	if b.kept != nil {
		b.known.AnyName, b.known.Books = true, b.kept.book["externalReferences"] != nil
	}
	for _, sh := range sheets {
		b.sheets = append(b.sheets, formula.Stated(sh, b.known))
	}
	sheets = b.sheets
	styles := newStyleTable(wb, b.kept)
	b.tables = tablePartsOf(sheets, styles, &b.known, wb.Date1904)

	// The relationships of the workbook: the sheets first, whose IDs
	// workbook.xml gives, then the styles, the shared strings and those kept.
	b.ids = "rId"
	if b.kept != nil {
		b.ids = idPrefix(func(yield func(string) bool) {
			for _, r := range b.kept.rels {
				if !yield(r.ID) {
					return
				}
			}
		})
	}
	var bookRels []opc.Rel
	add := func(relType, target string) {
		bookRels = append(bookRels, opc.Rel{ID: b.ids + strconv.Itoa(len(bookRels)+1), Type: relType, Target: target})
	}
	for i := range sheets {
		add(relWorksheet, sheetName(i)[len("xl/"):])
	}
	add(opc.RelStyles, "styles.xml")
	text := hasText(sheets)
	if text {
		add(relSharedStrings, "sharedStrings.xml")
	}
	if b.kept != nil {
		bookRels = append(bookRels, b.kept.rels...)
	}
	if !themed {
		add(opc.RelTheme, themeName[len("xl/"):])
	}

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: workbookName}}, rels...)),
		{Name: workbookName, ContentType: ContentType, Write: opc.XML(b.writeWorkbook)},
		opc.RelsPart(workbookName, bookRels),
	}
	// The sheets put their texts in the shared strings, written after them.
	sst := &sharedStrings{index: map[string]int{}}
	for i := range sheets {
		rels := b.sheetRels(i)
		drawing := "" // the relationship of a drawing the sheet does not keep
		if d := drawings[i]; d != nil {
			if d.keptAs == "" {
				drawing = idPrefix(func(yield func(string) bool) {
					for _, r := range rels {
						if !yield(r.ID) {
							return
						}
					}
				}) + "1"
				rels = append(rels, opc.Rel{ID: drawing, Type: relDrawing, Target: opc.RelTarget(sheetName(i), d.part)})
			}
			parts = append(parts, d.parts(names, opts.Dir)...)
		}
		parts = append(parts, opc.Part{Name: sheetName(i), ContentType: typeWorksheet, Write: opc.XML(func(x *xmlx.Writer) {
			b.writeSheet(x, i, sst, styles, rels, drawing)
		})})
		if len(rels) > 0 {
			parts = append(parts, opc.RelsPart(sheetName(i), rels))
		}
		for _, t := range b.tables[i] {
			parts = append(parts, t.parts(names)...)
		}
	}
	parts = append(parts, media.parts()...)
	// The sheets gather the formats of their cells, which styles.xml,
	// written after them, lists.
	parts = append(parts, opc.Part{Name: stylesName, ContentType: typeStyles, Write: opc.XML(styles.write)})
	if text {
		parts = append(parts, opc.Part{Name: sharedStringsName, ContentType: typeSharedStrings, Write: opc.XML(sst.write)})
	}
	if b.kept != nil {
		parts = append(parts, b.kept.parts...)
	}
	if !themed {
		parts = append(parts, opc.Part{Name: themeName, ContentType: opc.TypeTheme, Write: opc.Static(dml.ThemeXML(wb.Theme, dml.DefaultColorMap))})
	}
	return opc.Write(w, append(parts, props...))
}

// bookWriter is what the parts of a workbook share.
type bookWriter struct {
	wb     *model.Workbook
	sheets []*model.Sheet // as the file states them
	tables [][]*tablePart // by sheet
	known  formula.Known  // what the formulas may refer to
	kept   *kept          // nil for a workbook not read from an xlsx file
	ids    string         // what the IDs of the relationships of the workbook start with
}

// sheetRels returns the relationships of sheet i: those it keeps, then its
// hyperlinks, in the order of its cells, and its tables.
func (b *bookWriter) sheetRels(i int) []opc.Rel {
	sh := b.sheets[i]
	var rels []opc.Rel
	if b.kept != nil {
		rels = relsOf(linksOf(sh.Original), sheetName(i), b.kept.names)
	}
	prefix, kept := "", rels
	add := func(r opc.Rel) {
		if prefix == "" {
			prefix = idPrefix(func(yield func(string) bool) {
				for _, r := range kept {
					if !yield(r.ID) {
						return
					}
				}
			})
		}
		r.ID = prefix + strconv.Itoa(len(rels)-len(kept)+1)
		rels = append(rels, r)
	}
	for _, r := range sh.Rows {
		for _, c := range r.Cells {
			if c.Type == model.TextCell && c.Link != "" {
				add(opc.Rel{Type: opc.RelHyperlink, Target: c.Link, External: true})
			}
		}
	}
	for _, t := range b.tables[i] {
		add(opc.Rel{Type: relTable, Target: opc.RelTarget(sheetName(i), t.name)})
	}
	return rels
}

// sheetName returns the name of the part of sheet i, from 0.
func sheetName(i int) string { return "xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml" }

// hasText reports whether a cell of sheets holds text.
func hasText(sheets []*model.Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if c.Type == model.TextCell {
					return true
				}
			}
		}
	}
	return false
}

// writeWorkbook writes workbook.xml: the date system, the sheet shown
// first, the sheets and the names, with what the workbook keeps between
// them.
func (b *bookWriter) writeWorkbook(x *xmlx.Writer) {
	wb, sheets := b.wb, b.sheets
	raw := func(names ...string) {
		for _, n := range names {
			if b.kept != nil {
				x.Raw(string(b.kept.book[n]))
			}
		}
	}
	x.Start("workbook")
	x.Attr("xmlns", nsMain)
	x.Attr("xmlns:r", opc.NSRelationship)
	calc := ""
	if b.kept != nil {
		x.RawAttrs(string(b.kept.book[opc.NamespacesKey]))
		calc = string(b.kept.book[calcPrKey])
	}
	var keptSharing []byte
	if b.kept != nil {
		keptSharing = b.kept.book["fileSharing"]
	}
	writeFileSharing(x, keptSharing, wb)
	if wb.Date1904 {
		x.Start("workbookPr")
		x.Attr("date1904", "1")
		x.End()
	}
	raw("workbookProtection")
	x.Start("bookViews")
	x.Start("workbookView")
	if active := wb.ActiveSheet(sheets); active > 0 {
		x.AttrInt("activeTab", int64(active))
	}
	x.End()
	x.End()
	x.Start("sheets")
	for i, sh := range sheets {
		x.Start("sheet")
		x.Attr("name", sh.Name)
		x.AttrInt("sheetId", int64(i+1))
		if sh.Hidden {
			x.Attr("state", "hidden")
		}
		x.Attr("r:id", b.ids+strconv.Itoa(i+1))
		x.End()
	}
	x.End()
	raw("functionGroups", "externalReferences")
	b.writeNames(x)
	if formulas := model.HasFormulas(sheets); formulas || calc != "" || wb.Calculation != (model.Calculation{}) {
		x.Start("calcPr")
		if formulas {
			// Excel computes again the results of a version older than its own;
			// the attribute that asks it to says that they are not to be trusted.
			x.Attr("calcId", "0")
			if !b.wb.Calculated {
				x.Attr("fullCalcOnLoad", "1")
			}
		}
		x.RawAttrs(calc)
		writeCalculation(x, wb.Calculation)
		x.End()
	}
	raw("pivotCaches", "extLst")
	x.End()
}

// writeCalculation writes the attributes of calcPr that say how formulas
// are computed.
func writeCalculation(x *xmlx.Writer, c model.Calculation) {
	if c.Iterate {
		x.Attr("iterate", "1")
	}
	if c.MaxIterations.Set {
		x.AttrInt("iterateCount", int64(c.MaxIterations.Value))
	}
	if c.MaxChange.Set {
		x.Attr("iterateDelta", strconv.FormatFloat(c.MaxChange.Value, 'g', -1, 64))
	}
	if c.AsDisplayed {
		x.Attr("fullPrecision", "0")
	}
}

// states reports whether the file may state the name n: any of an xlsx file
// read, and, of another one, those Excel takes.
func (b *bookWriter) states(n *model.Name) bool {
	if b.kept != nil {
		return true
	}
	l := formula.LinksOf(n.Formula)
	return formula.ValidName(n.Name) && !l.Files && !l.Books && !l.Bare
}

// writeNames writes the names of the workbook, those of a sheet no longer
// in it left out.
func (b *bookWriter) writeNames(x *xmlx.Writer) {
	places := make(map[*model.Sheet]int, len(b.wb.Sheets))
	for i, sh := range b.wb.Sheets {
		places[sh] = i
	}
	open := false
	for _, n := range b.wb.Names {
		place, ok := places[n.Sheet]
		if n.Sheet != nil && !ok || !b.states(&n) {
			continue
		}
		if !open {
			x.Start("definedNames")
			open = true
		}
		x.Start("definedName")
		x.Attr("name", n.Name)
		if n.Comment != "" {
			x.Attr("comment", n.Comment)
		}
		if n.Sheet != nil {
			x.AttrInt("localSheetId", int64(place))
		}
		if n.Hidden {
			x.Attr("hidden", "1")
		}
		x.Text(formula.Prefix(b.known.Tables.Written(n.Formula, nil)))
		x.End()
	}
	if open {
		x.End()
	}
}

// writeSheet writes sheet i: the color of its tab, its view, its columns, its
// cells, row by row, their texts as indexes into sst and their dates as
// serial numbers, then its merged cells and its hyperlinks, with what it
// keeps between them. rels are its relationships.
func (b *bookWriter) writeSheet(x *xmlx.Writer, i int, sst *sharedStrings, styles *styleTable, rels []opc.Rel, drawing string) {
	sh, date1904 := b.sheets[i], b.wb.Date1904
	raw := func(names ...string) {
		for _, n := range names {
			kept := fragment(sh.Original, n)
			switch {
			case n == "drawing" && drawing != "":
				kept = `<drawing r:id="` + drawing + `"/>`
			case n == "autoFilter" && filtersTable(sh, kept):
				kept = ""
			}
			x.Raw(kept)
		}
	}
	x.Start("worksheet")
	x.Attr("xmlns", nsMain)
	if namespaces := fragment(sh.Original, opc.NamespacesKey); len(rels) > 0 || namespaces != "" {
		x.Attr("xmlns:r", opc.NSRelationship)
		x.RawAttrs(namespaces)
	}
	if attrs, inside := fragment(sh.Original, sheetPrAttrs), fragment(sh.Original, sheetPrKey); sh.TabColor.Set || attrs != "" || inside != "" {
		x.Start("sheetPr")
		x.RawAttrs(attrs)
		if sh.TabColor.Set {
			writeColor(x, "tabColor", sh.TabColor.Value)
		}
		x.Raw(inside)
		x.End()
	}
	writeSheetView(x, sh, i == b.wb.ActiveSheet(b.sheets))
	raw("sheetFormatPr")
	writeColumns(x, sh.Columns, styles)
	x.Start("sheetData")
	totals := totalsOf(b.tables[i])
	var ref []byte
	for _, r := range sh.Rows {
		row := strconv.Itoa(r.Index + 1)
		rowTotals := totals[r.Index]
		x.Start("row")
		x.Attr("r", row)
		if r.Height > 0 {
			x.Attr("ht", model.FormatPoints(r.Height))
			x.Attr("customHeight", "1")
		}
		if r.Hidden {
			x.Attr("hidden", "1")
		}
		if r.Format != 0 {
			x.AttrInt("s", int64(styles.cell(&model.Cell{Format: r.Format})))
			x.Attr("customFormat", "1")
		}
		for i := range r.Cells {
			c := &r.Cells[i]
			ref = append(appendColumn(ref[:0], c.Col), row...)
			x.Start("c")
			x.Attr("r", string(ref))
			// LibreOffice gives a cell that states no style that of its row or
			// column, and Excel the first one.
			if s := styles.cell(c); s != 0 || sh.Inherited(&r, c.Col) != 0 {
				x.AttrInt("s", int64(s))
			}
			total := rowTotals[c.Col]
			switch c.Type {
			case model.TextCell:
				x.Attr("t", "s")
				x.Leaf("v", strconv.Itoa(sst.add(c.Text)))
			case model.NumberCell, model.DateCell:
				if total != "" {
					x.Leaf("f", total)
				}
				x.Leaf("v", constant(c, date1904))
			case model.BoolCell:
				x.Attr("t", "b")
				if total != "" {
					x.Leaf("f", total)
				}
				if c.Bool {
					x.Leaf("v", "1")
				} else {
					x.Leaf("v", "0")
				}
			case model.FormulaCell:
				typ, result := b.result(c)
				if typ != "" {
					x.Attr("t", typ)
				}
				x.Start("f")
				if a, ok := sh.ArrayAt(r.Index, c.Col); ok {
					x.Attr("t", "array")
					x.Attr("ref", rangeRef(a))
				}
				x.Text(formula.Prefix(cmp.Or(total, c.Text)))
				x.End()
				if typ != "" || result != "" {
					x.Leaf("v", result)
				}
			case model.NoValue:
				typ, result := b.result(c)
				if typ != "" {
					x.Attr("t", typ)
				}
				if typ != "" || result != "" {
					x.Leaf("v", result)
				}
			}
			x.End()
		}
		x.End()
	}
	x.End()
	raw(afterData...)
	if len(sh.Merges) > 0 {
		x.Start("mergeCells")
		x.AttrInt("count", int64(len(sh.Merges)))
		for _, m := range sh.Merges {
			x.Start("mergeCell")
			x.Attr("ref", rangeRef(m))
			x.End()
		}
		x.End()
	}
	raw(afterMerges...)
	writeLinks(x, sh, rels)
	raw(afterLinks...)
	writeTables(x, rels)
	raw(afterTables...)
	x.End()
}

// result returns the type, "" for a number, and the value of the result of c, a
// formula or a cell an array formula shows its results in, "" twice when the file
// is to state none: one unknown, one of a workbook changed since, or an error of
// LibreOffice alone.
func (b *bookWriter) result(c *model.Cell) (typ, value string) {
	if !b.wb.Calculated {
		return "", ""
	}
	switch v := c.ResultValue(); v.Type {
	case model.TextCell:
		switch {
		case formula.IsError(v.Text):
			return "e", v.Text
		case strings.HasPrefix(v.Text, "Err:"):
			return "", ""
		}
		return "str", escape(v.Text, false)
	case model.BoolCell:
		if v.Bool {
			return "b", "1"
		}
		return "b", "0"
	case model.NumberCell, model.DateCell:
		return "", constant(&v, b.wb.Date1904)
	}
	return "", ""
}

// constant returns the value of c, a number, a date or a boolean, as a formula
// has it: a date as its number, counted from 1904 when date1904 is set.
func constant(c *model.Cell, date1904 bool) string {
	n := c.Number
	switch c.Type {
	case model.BoolCell:
		return c.Written()
	case model.DateCell:
		n = numfmt.Serial(c.Time, date1904)
	}
	return strconv.FormatFloat(n, 'g', -1, 64)
}

// writeLinks writes the hyperlinks of sh, whose relationships are those of
// rels, in the order of its cells.
func writeLinks(x *xmlx.Writer, sh *model.Sheet, rels []opc.Rel) {
	var ids []string
	for _, r := range rels {
		if r.Type == opc.RelHyperlink {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	x.Start("hyperlinks")
	for _, r := range sh.Rows {
		for _, c := range r.Cells {
			if c.Type != model.TextCell || c.Link == "" {
				continue
			}
			x.Start("hyperlink")
			x.Attr("ref", string(appendRef(nil, r.Index, c.Col)))
			x.Attr("r:id", ids[0])
			x.End()
			ids = ids[1:]
		}
	}
	x.End()
}

// writeTables writes the tables among rels, which their parts describe.
func writeTables(x *xmlx.Writer, rels []opc.Rel) {
	var ids []string
	for _, r := range rels {
		if r.Type == relTable && !r.External {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	x.Start("tableParts")
	x.AttrInt("count", int64(len(ids)))
	for _, id := range ids {
		x.Start("tablePart")
		x.Attr("r:id", id)
		x.End()
	}
	x.End()
}

// appendColumn appends the letters of column col, from 0, to b: A for 0,
// Z for 25, AA for 26.
func appendColumn(b []byte, col int) []byte {
	var letters [3]byte
	i := len(letters)
	for col++; col > 0; col = (col - 1) / 26 {
		i--
		letters[i] = byte('A' + (col-1)%26)
	}
	return append(b, letters[i:]...)
}

// sharedStrings is the table of the texts of the cells, each once.
type sharedStrings struct {
	index map[string]int
	texts []string
	count int // cells that refer to the table
}

// add returns the index of text in the table, adding it when new.
func (s *sharedStrings) add(text string) int {
	s.count++
	if i, ok := s.index[text]; ok {
		return i
	}
	i := len(s.texts)
	s.index[text] = i
	s.texts = append(s.texts, text)
	return i
}

func (s *sharedStrings) write(x *xmlx.Writer) {
	x.Start("sst")
	x.Attr("xmlns", nsMain)
	x.AttrInt("count", int64(s.count))
	x.AttrInt("uniqueCount", int64(len(s.texts)))
	for _, t := range s.texts {
		x.Start("si")
		x.Start("t")
		if t != strings.TrimSpace(t) {
			x.Attr("xml:space", "preserve")
		}
		x.Text(escape(t, false))
		x.End()
		x.End()
	}
	x.End()
}

// writeSheetView writes the view of sh when it has something to show:
// its tab selected when the sheet is active, and its frozen panes.
func writeSheetView(x *xmlx.Writer, sh *model.Sheet, active bool) {
	rows, cols := sh.FrozenRows, sh.FrozenCols
	look := fragment(sh.Original, sheetViewKey)
	if !active && rows == 0 && cols == 0 && look == "" {
		return
	}
	x.Start("sheetViews")
	x.Start("sheetView")
	x.RawAttrs(look)
	if active {
		x.Attr("tabSelected", "1")
	}
	x.Attr("workbookViewId", "0")
	if rows > 0 || cols > 0 {
		pane := "bottomRight"
		switch {
		case cols == 0:
			pane = "bottomLeft"
		case rows == 0:
			pane = "topRight"
		}
		x.Start("pane")
		if cols > 0 {
			x.AttrInt("xSplit", int64(cols))
		}
		if rows > 0 {
			x.AttrInt("ySplit", int64(rows))
		}
		x.Attr("topLeftCell", string(appendRef(nil, rows, cols)))
		x.Attr("activePane", pane)
		x.Attr("state", "frozen")
		x.End()
		x.Start("selection")
		x.Attr("pane", pane)
		x.End()
	}
	x.End()
	x.End()
}

// writeColumns writes the columns of a width or a format of their own, or
// hidden, those that follow each other alike in one element. Excel measures widths in
// characters of the widest digit of the default font, 7 pixels of Calibri
// 11, to the 256th.
func writeColumns(x *xmlx.Writer, cols []model.Column, styles *styleTable) {
	if len(cols) == 0 {
		return
	}
	x.Start("cols")
	for i := 0; i < len(cols); {
		c := cols[i]
		j := i + 1
		for j < len(cols) && cols[j].Index == cols[j-1].Index+1 && cols[j].Width == c.Width && cols[j].Hidden == c.Hidden && cols[j].Format == c.Format {
			j++
		}
		x.Start("col")
		x.AttrInt("min", int64(c.Index+1))
		x.AttrInt("max", int64(cols[j-1].Index+1))
		if c.Width > 0 {
			chars := math.Trunc(float64(c.Width)/model.Pixel/7*256) / 256
			x.Attr("width", strconv.FormatFloat(chars, 'f', -1, 64))
			x.Attr("customWidth", "1")
		}
		if c.Format != 0 {
			if c.Width == 0 {
				x.Attr("width", "9.140625") // that of Excel, which a format needs
			}
			x.AttrInt("style", int64(styles.cell(&model.Cell{Format: c.Format})))
		}
		if c.Hidden {
			x.Attr("hidden", "1")
		}
		x.End()
		i = j
	}
	x.End()
}

// appendRef appends the reference of the cell at row and col, from 0,
// such as B2, to b, after a colon when b holds one already.
func appendRef(b []byte, row, col int) []byte {
	if len(b) > 0 {
		b = append(b, ':')
	}
	return strconv.AppendInt(appendColumn(b, col), int64(row+1), 10)
}

// rangeRef returns the reference of r, such as "B2:C4".
func rangeRef(r model.CellRange) string {
	return string(appendRef(appendRef(nil, r.Top, r.Left), r.Bottom, r.Right))
}

// writeFileSharing writes the fileSharing element of wb: as kept, the
// element of the file read, while it gives the hash of the password to
// modify that wb has, or neither gives one; or else from that hash, as
// Excel writes it.
func writeFileSharing(x *xmlx.Writer, kept []byte, wb *model.Workbook) {
	h := model.OfficeHash(wb.ModifyPassword)
	if kept != nil {
		old, password := keptFileSharing(kept)
		if !password && h == nil || old != nil && h != nil && samePasswordHash(old, h) {
			x.Raw(string(kept))
			return
		}
	}
	if h == nil {
		return
	}
	// Excel names who reserved the workbook in the dialog that asks the
	// password, and repairs a workbook that names none.
	user := "kells"
	switch {
	case wb.Meta.LastModifiedBy != "":
		user = wb.Meta.LastModifiedBy
	case wb.Meta.Author != "":
		user = wb.Meta.Author
	}
	x.Start("fileSharing")
	x.Attr("userName", user)
	x.Attr("algorithmName", h.Algorithm)
	x.Attr("hashValue", base64.StdEncoding.EncodeToString(h.Hash))
	x.Attr("saltValue", base64.StdEncoding.EncodeToString(h.Salt))
	x.AttrInt("spinCount", int64(h.Count))
	x.End()
}

// keptFileSharing returns the hash of the password that the fileSharing
// element kept gives, and whether it asks a password at all, of SHA or
// the old hash of 16 bits.
func keptFileSharing(kept []byte) (*model.PasswordHash, bool) {
	d := xml.NewDecoder(bytes.NewReader(kept))
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, false
		}
		if se, ok := tok.(xml.StartElement); ok {
			h := fileSharingHash(se)
			return h, h != nil || attr(se, "hashValue") != "" || attr(se, "reservationPassword") != ""
		}
	}
}

// samePasswordHash reports whether a and b are the same hash.
func samePasswordHash(a, b *model.PasswordHash) bool {
	return a.Algorithm == b.Algorithm && a.Count == b.Count && bytes.Equal(a.Salt, b.Salt) && bytes.Equal(a.Hash, b.Hash)
}
