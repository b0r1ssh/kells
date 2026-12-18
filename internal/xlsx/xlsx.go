// Package xlsx writes the workbooks of Excel: xlsx.
package xlsx

import (
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsMain = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"

	relWorksheet     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"
	relStyles        = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	relSharedStrings = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings"
	relTheme         = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"
	relHyperlink     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"

	// ContentType is the content type of the main part of an xlsx file.
	ContentType       = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	typeWorksheet     = "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"
	typeStyles        = "application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"
	typeSharedStrings = "application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"

	workbookName      = "xl/workbook.xml"
	stylesName        = "xl/styles.xml"
	sharedStringsName = "xl/sharedStrings.xml"
)

// defaultSheet is the name of the sheet a workbook without sheets gets:
// Excel opens no workbook without one.
const defaultSheet = "Sheet1"

// Write writes wb to w as an xlsx file.
func Write(w io.Writer, wb *model.Workbook) error {
	props, rels := opc.Properties(&wb.Meta)
	sheets := wb.Sheets
	if len(sheets) == 0 {
		sheets = []*model.Sheet{{Name: defaultSheet}}
	}
	// The relationships of the workbook: the sheets first, whose IDs
	// workbook.xml gives, then the styles and the shared strings.
	var bookRels []opc.Rel
	for i := range sheets {
		bookRels = append(bookRels, opc.Rel{Type: relWorksheet, Target: sheetName(i)[len("xl/"):]})
	}
	bookRels = append(bookRels, opc.Rel{Type: relStyles, Target: "styles.xml"})
	text := hasText(sheets)
	if text {
		bookRels = append(bookRels, opc.Rel{Type: relSharedStrings, Target: "sharedStrings.xml"})
	}

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: workbookName}}, rels...)),
		{Name: workbookName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writeWorkbook(x, wb, sheets) })},
		opc.RelsPart(workbookName, bookRels),
	}
	// The sheets put their texts in the shared strings, written after them.
	sst := &sharedStrings{index: map[string]int{}}
	styles := newStyleTable(wb)
	for i, sh := range sheets {
		links := sheetLinks(sh)
		active := i == activeSheet(wb, sheets)
		parts = append(parts, opc.Part{Name: sheetName(i), ContentType: typeWorksheet, Write: opc.XML(func(x *xmlx.Writer) {
			writeSheet(x, sh, sst, styles, links, active, wb.Date1904)
		})})
		if len(links) > 0 {
			rels := make([]opc.Rel, len(links))
			for j, l := range links {
				rels[j] = opc.Rel{ID: l.id, Type: relHyperlink, Target: l.target, External: true}
			}
			parts = append(parts, opc.RelsPart(sheetName(i), rels))
		}
	}
	// The sheets gather the formats of their cells, which styles.xml,
	// written after them, lists.
	parts = append(parts, opc.Part{Name: stylesName, ContentType: typeStyles, Write: opc.XML(styles.write)})
	if text {
		parts = append(parts, opc.Part{Name: sharedStringsName, ContentType: typeSharedStrings, Write: opc.XML(sst.write)})
	}
	return opc.Write(w, append(parts, props...))
}

// sheetName returns the name of the part of sheet i, from 0.
func sheetName(i int) string { return "xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml" }

// hasText reports whether a cell of sheets holds text.
func hasText(sheets []*model.Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if formula.Stated(&c).Type == model.TextCell {
					return true
				}
			}
		}
	}
	return false
}

func writeWorkbook(x *xmlx.Writer, wb *model.Workbook, sheets []*model.Sheet) {
	x.Start("workbook")
	x.Attr("xmlns", nsMain)
	x.Attr("xmlns:r", opc.NSRelationship)
	if wb.Date1904 {
		x.Start("workbookPr")
		x.Attr("date1904", "1")
		x.End()
	}
	x.Start("bookViews")
	x.Start("workbookView")
	if active := activeSheet(wb, sheets); active > 0 {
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
		x.Attr("r:id", "rId"+strconv.Itoa(i+1))
		x.End()
	}
	x.End()
	if hasFormulas(sheets) {
		// The formulas hold no values: Excel computes them all on open.
		x.Raw(`<calcPr calcId="0" fullCalcOnLoad="1"/>`)
	}
	x.End()
}

// hasFormulas reports whether a cell of sheets holds a formula.
func hasFormulas(sheets []*model.Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if c.Type == model.FormulaCell {
					return true
				}
			}
		}
	}
	return false
}

// writeSheet writes the color of the tab of sh, its view, its columns, its
// cells, row by row, their texts as indexes into sst and their dates as
// serial numbers, then its merged cells and its hyperlinks.
func writeSheet(x *xmlx.Writer, sh *model.Sheet, sst *sharedStrings, styles *styleTable, links []link, active, date1904 bool) {
	x.Start("worksheet")
	x.Attr("xmlns", nsMain)
	if len(links) > 0 {
		x.Attr("xmlns:r", opc.NSRelationship)
	}
	if sh.TabColor.Set {
		x.Start("sheetPr")
		x.Start("tabColor")
		x.Attr("rgb", argb(sh.TabColor.Value))
		x.End()
		x.End()
	}
	writeSheetView(x, sh, active)
	writeColumns(x, sh.Columns)
	x.Start("sheetData")
	var ref []byte
	for _, r := range sh.Rows {
		row := strconv.Itoa(r.Index + 1)
		x.Start("row")
		x.Attr("r", row)
		if r.Height > 0 {
			x.Attr("ht", points(r.Height))
			x.Attr("customHeight", "1")
		}
		if r.Hidden {
			x.Attr("hidden", "1")
		}
		for i := range r.Cells {
			c := &r.Cells[i]
			ref = append(appendColumn(ref[:0], c.Col), row...)
			x.Start("c")
			x.Attr("r", string(ref))
			if s := styles.cell(c); s != 0 {
				x.AttrInt("s", int64(s))
			}
			switch c := formula.Stated(c); c.Type {
			case model.TextCell:
				x.Attr("t", "s")
				x.Leaf("v", strconv.Itoa(sst.add(c.Text)))
			case model.NumberCell:
				x.Leaf("v", strconv.FormatFloat(c.Number, 'g', -1, 64))
			case model.BoolCell:
				x.Attr("t", "b")
				if c.Bool {
					x.Leaf("v", "1")
				} else {
					x.Leaf("v", "0")
				}
			case model.DateCell:
				x.Leaf("v", strconv.FormatFloat(numfmt.Serial(c.Time, date1904), 'g', -1, 64))
			case model.FormulaCell:
				// No value: Excel computes it when it opens the file.
				x.Start("f")
				if a, ok := sh.ArrayAt(r.Index, c.Col); ok {
					x.Attr("t", "array")
					x.Attr("ref", string(appendRef(appendRef(nil, a.Top, a.Left), a.Bottom, a.Right)))
				}
				x.Text(formula.Prefix(c.Text))
				x.End()
			}
			x.End()
		}
		x.End()
	}
	x.End()
	if len(sh.Merges) > 0 {
		x.Start("mergeCells")
		x.AttrInt("count", int64(len(sh.Merges)))
		for _, m := range sh.Merges {
			x.Start("mergeCell")
			x.Attr("ref", string(appendRef(appendRef(nil, m.Top, m.Left), m.Bottom, m.Right)))
			x.End()
		}
		x.End()
	}
	if len(links) > 0 {
		x.Start("hyperlinks")
		for _, l := range links {
			x.Start("hyperlink")
			x.Attr("ref", l.ref)
			x.Attr("r:id", l.id)
			x.End()
		}
		x.End()
	}
	x.End()
}

// link is a hyperlink of a cell of a sheet.
type link struct {
	ref, id, target string
}

// sheetLinks returns the hyperlinks of the cells of sh, each with its own
// relationship.
func sheetLinks(sh *model.Sheet) []link {
	var links []link
	for _, r := range sh.Rows {
		for _, c := range r.Cells {
			if c.Type != model.TextCell || c.Link == "" {
				continue
			}
			ref := string(appendColumn(nil, c.Col)) + strconv.Itoa(r.Index+1)
			links = append(links, link{ref: ref, id: "rId" + strconv.Itoa(len(links)+1), target: c.Link})
		}
	}
	return links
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
		x.Text(t)
		x.End()
		x.End()
	}
	x.End()
}

// activeSheet returns the sheet of sheets shown when the workbook opens:
// the active one, unless it is out of sheets or hidden, then the first
// one shown.
func activeSheet(wb *model.Workbook, sheets []*model.Sheet) int {
	if a := wb.Active; a >= 0 && a < len(sheets) && !sheets[a].Hidden {
		return a
	}
	for i, sh := range sheets {
		if !sh.Hidden {
			return i
		}
	}
	return 0
}

// writeSheetView writes the view of sh when it has something to show:
// its tab selected when the sheet is active, and its frozen panes.
func writeSheetView(x *xmlx.Writer, sh *model.Sheet, active bool) {
	rows, cols := sh.FrozenRows, sh.FrozenCols
	if !active && rows == 0 && cols == 0 {
		return
	}
	x.Start("sheetViews")
	x.Start("sheetView")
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

// writeColumns writes the columns of a width of their own or hidden, those
// that follow each other alike in one element. Excel measures widths in
// characters of the widest digit of the default font, 7 pixels of Calibri
// 11, to the 256th.
func writeColumns(x *xmlx.Writer, cols []model.Column) {
	if len(cols) == 0 {
		return
	}
	x.Start("cols")
	for i := 0; i < len(cols); {
		c := cols[i]
		j := i + 1
		for j < len(cols) && cols[j].Index == cols[j-1].Index+1 && cols[j].Width == c.Width && cols[j].Hidden == c.Hidden {
			j++
		}
		x.Start("col")
		x.AttrInt("min", int64(c.Index+1))
		x.AttrInt("max", int64(cols[j-1].Index+1))
		if c.Width > 0 {
			chars := math.Trunc(float64(c.Width)/9525/7*256) / 256
			x.Attr("width", strconv.FormatFloat(chars, 'f', -1, 64))
			x.Attr("customWidth", "1")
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

// points returns emu in points, to the hundredth.
func points(emu int64) string {
	return strconv.FormatFloat(math.Round(float64(emu)/127)/100, 'f', -1, 64)
}
