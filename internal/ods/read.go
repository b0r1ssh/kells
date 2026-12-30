package ods

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// The most rows and columns a sheet holds; the most rows or columns of a
// value a repeated element stands for that the reader writes out, as
// office suites repeat empty rows and cells to the end of the sheet,
// which take no room; the most cells of a format alone it writes out in
// a sheet.
const (
	maxRows      = model.MaxRows
	maxColumns   = model.MaxColumns
	maxRepeated  = 1 << 12
	maxFormatted = 1 << 17
	// maxColumnsOfBook is the most columns of the sheets of a workbook: one
	// element may stand for all those of a sheet.
	maxColumnsOfBook = 1 << 22
)

// reader reads the parts of an ods file into a workbook.
type reader struct {
	zr       *zipx.Reader
	wb       *model.Workbook
	theme    model.Theme
	looks    looks // the styles of tables, columns and rows
	styles   *styles
	graphics *odf.GraphicStyles // of the drawings
	text     odf.TextStyles     // of their text
	conns    odf.Connections    // joins the connectors of the sheet read to their shapes
	// columns is how many more columns the sheets may hold, over the
	// workbook.
	columns int
	kept    map[string][]byte // what the writer needs of the file, by key
}

// table is what the reader knows of the table it reads: its columns, and
// how many more cells of a format alone, and merged ranges, it may write
// out.
type table struct {
	columns []span
	budget  int
	// placed are the drawings whose cells are known once all the sizes of
	// the sheet are: those placed on it, and those that keep their size or
	// are turned, from the top left corner of the cell they are in.
	placed []*model.Shape
	// z is the draw:z-index of each drawing that gives one.
	z map[*model.Shape]int
	// entries is how many more columns the sheets of the workbook may hold.
	entries *int
	// width is that of the columns no one changed, 0 for that of Excel.
	width int64
}

func name(space, local string) xml.Name { return xml.Name{Space: space, Local: local} }

func attr(se xml.StartElement, space, local string) string {
	v, _ := xmlx.Attr(se, space, local)
	return strings.TrimSpace(v)
}

// Read reads the workbook of the package of src, an ods file: its
// properties, its date system, its sheets in order with their cells, and
// the sheet shown first.
func (Codec) Read(src *codec.Source) (*model.Workbook, error) {
	zr := src.Zip
	r := &reader{zr: zr, wb: &model.Workbook{Calculated: true}, theme: model.DefaultTheme, looks: newLooks(), styles: newStyles(), graphics: odf.NewGraphicStyles(zr),
		text: odf.TextStyles{}, columns: maxColumnsOfBook, kept: map[string][]byte{}}
	// Properties damaged do not keep the workbook from being read, as
	// office suites open it.
	if m, err := odf.ReadMeta(zr); err == nil {
		r.wb.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	if zr.File("styles.xml") != nil {
		// Styles damaged leave the cells their values, as office suites
		// open them.
		_ = odf.ReadXML(zr, "styles.xml", r.readStyles)
	}
	if err := odf.ReadXML(zr, "content.xml", r.readContent); err != nil {
		return nil, err
	}
	formula.FreeNames(r.wb)
	formula.SettleTables(r.wb)
	// The font of the cells is that of the body of the theme: ODF has none for
	// themes.
	text := r.styles.resolve("Default", 0).f.Run()
	r.theme.Fonts[model.BodyFont], text.Font = text.Font, model.BodyFont.Name()
	r.wb.SetTheme(r.theme)
	r.wb.SetFont(text)
	odf.SettleLinks(r.wb)
	r.keep()
	r.wb.ModifyPassword = odf.ReadModifyPassword(zr)
	if zr.File("settings.xml") != nil {
		// Settings damaged keep the first sheet active, as office suites do.
		_ = odf.ReadXML(zr, "settings.xml", r.readSettings)
	}
	return r.wb, nil
}

// readContent reads content.xml: its font faces and automatic styles, then
// how formulas are computed, the date system and the sheets.
func (r *reader) readContent(x *xmlx.Reader) error {
	found := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.styles.fonts)
		case name(odf.NSOffice, "automatic-styles"):
			return r.readStyleList(x)
		case name(odf.NSOffice, "body"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name(odf.NSOffice, "spreadsheet") {
					return nil
				}
				found = true
				return x.Children(func(se xml.StartElement) error {
					switch se.Name {
					case name(odf.NSTable, "calculation-settings"):
						return r.readCalculation(x, se)
					case name(odf.NSTable, "named-expressions"):
						return r.readNames(x, nil)
					case name(odf.NSTable, "database-ranges"):
						return r.readTables(x)
					case name(odf.NSTable, "table"):
						style := attr(se, odf.NSTable, "style-name")
						sh := &model.Sheet{Name: attr(se, odf.NSTable, "name"), Hidden: r.looks.hidden[style]}
						if strings.HasPrefix(sh.Name, "'") && strings.Contains(sh.Name, "'#$") {
							return nil // the cells LibreOffice keeps of another file
						}
						if c, ok := r.looks.tabs[style]; ok {
							sh.TabColor = model.Some(c)
						}
						r.wb.Sheets = append(r.wb.Sheets, sh)
						t := &table{budget: maxFormatted, entries: &r.columns}
						row, col := 0, 0
						err := x.Children(func(se xml.StartElement) error {
							switch se.Name {
							case name(odf.NSTable, "table-column-group"), name(odf.NSTable, "table-columns"), name(odf.NSTable, "table-header-columns"):
								return r.readColumns(x, t, &col)
							case name(odf.NSTable, "table-column"):
								r.readColumn(se, t, &col)
							case name(odf.NSTable, "table-row-group"), name(odf.NSTable, "table-rows"), name(odf.NSTable, "table-header-rows"):
								return r.readRows(x, sh, t, &row)
							case name(odf.NSTable, "table-row"):
								return r.readRow(x, se, sh, t, &row)
							case name(odf.NSTable, "named-expressions"):
								return r.readNames(x, sh)
							case name(odf.NSTable, "shapes"):
								return x.Children(func(se xml.StartElement) error {
									return r.readDrawing(x, se, 0, func(s *model.Shape, se xml.StartElement) {
										t.order(s, se)
										s.Cells.Move = model.Fixed
										sh.Drawings = append(sh.Drawings, s)
										t.placed = append(t.placed, s)
									})
								})
							}
							return nil
						})
						r.conns.Resolve()
						t.settle(r, sh, row)
						t.settleDrawings(sh)
						sh.SettleSizes(t.width, t.entries)
						return err
					}
					return nil
				})
			})
		}
		return nil
	})
	if err == nil && !found {
		return fmt.Errorf("%w: the sheets are missing", errs.ErrCorrupt)
	}
	return err
}

// readRows reads the rows of a group of rows into sh, from row on.
func (r *reader) readRows(x *xmlx.Reader, sh *model.Sheet, t *table, row *int) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSTable, "table-row-group"), name(odf.NSTable, "table-rows"), name(odf.NSTable, "table-header-rows"):
			return r.readRows(x, sh, t, row)
		case name(odf.NSTable, "table-row"):
			return r.readRow(x, se, sh, t, row)
		}
		return nil
	})
}

// readRow reads a table-row, se, into sh at row, as many times as it
// stands for: its cells, its height, its format and whether it is hidden.
// Rows without value up to the end of the sheet, the last of which
// LibreOffice writes apart, format, size or hide the whole sheet, which the
// model does not hold.
func (r *reader) readRow(x *xmlx.Reader, se xml.StartElement, sh *model.Sheet, t *table, row *int) error {
	n := repeated(se, "number-rows-repeated")
	if *row >= maxRows {
		return nil
	}
	// draw reads the drawing se of the cell at col, which it is placed in.
	draw := func(se xml.StartElement, col int) error {
		return r.readDrawing(x, se, 0, func(s *model.Shape, se xml.StartElement) {
			if col >= maxColumns {
				return
			}
			t.order(s, se)
			c := &s.Cells
			c.From = model.CellPoint{Col: col, Row: *row}
			end, sized := parseCellName(attr(se, odf.NSTable, "end-cell-address"))
			if !sized {
				c.Move = model.MoveOnly
			}
			if sized && s.Rotation == 0 {
				end.X, _ = odf.ParseLength(attr(se, odf.NSTable, "end-x"))
				end.Y, _ = odf.ParseLength(attr(se, odf.NSTable, "end-y"))
				end.X, end.Y = max(end.X, 0), max(end.Y, 0)
				c.From.X, c.From.Y, c.To = max(s.Frame.X, 0), max(s.Frame.Y, 0), end
			} else {
				t.placed = append(t.placed, s)
			}
			sh.Drawings = append(sh.Drawings, s)
		})
	}
	cells, merges, arrays, values, format, err := r.readCells(x, t, attr(se, odf.NSTable, "default-cell-style-name"), draw)
	if err != nil {
		return err
	}
	height, hidden := r.looks.heights[attr(se, odf.NSTable, "style-name")], hides(se)
	times := min(n, maxRepeated, maxRows-*row)
	if !values && (n > 1 && sheetEnd(*row+n, 1<<16-1, 1<<16, maxRows-1) || *row == maxRows-1) {
		times = 0
	}
	// The cells of a format alone, as many as the sheet may hold yet.
	formatted := 0
	for _, c := range cells {
		if c.Type == model.NoValue {
			formatted++
		}
	}
	if formatted*times > t.budget {
		if !values {
			times = 0
		}
		kept := cells[:0]
		for _, c := range cells {
			if c.Type != model.NoValue {
				kept = append(kept, c)
			}
		}
		cells, formatted, format = kept, 0, 0
	}
	t.budget -= formatted * times
	for i := range times {
		for _, c := range cells {
			sh.SetCell(*row+i, c)
		}
		if height > 0 || hidden || format != 0 {
			e := sh.TouchRow(*row + i)
			e.Height, e.Hidden, e.Format = height, hidden, format
		}
		for _, m := range merges {
			if i > 0 && m.Bottom > 0 || t.budget == 0 {
				break // a range of several rows crosses those that follow
			}
			sh.Merges = append(sh.Merges, place(m, *row+i))
			t.budget--
		}
		for _, a := range arrays {
			if i > 0 && a.Bottom > 0 {
				break
			}
			sh.Arrays = append(sh.Arrays, place(a, *row+i))
		}
	}
	*row += n
	return nil
}

// spans reports whether a run of columns that ends before end reaches the
// end of the sheet: the last of the columns the file has, as many as a
// version of an office suite holds, 256 up to Excel 2003.
func (t *table) spans(end int) bool {
	return sheetEnd(end, 1<<10, maxColumns) || end == 1<<8 && len(t.columns) > 0 && t.columns[len(t.columns)-1].end == end
}

// sheetEnd reports whether a run of rows or columns that ends before end
// reaches the end of a sheet, of one of the sizes limits.
func sheetEnd(end int, limits ...int) bool {
	return slices.Contains(limits, end) || end >= limits[len(limits)-1]
}

// repeated returns how many rows or columns se stands for, by its attribute
// local: 1 when it says none.
func repeated(se xml.StartElement, local string) int {
	n, err := strconv.Atoi(attr(se, odf.NSTable, local))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, maxRows)
}

// readCells reads the cells of a table-row, of the default style rowStyle:
// those of a value, with the format of their style, of the row or of their
// column, and those of a style of their own alone, in order. A style
// repeated up to the end of the row is the format of the row. merges and
// arrays are the merged ranges and array formulas that start in the row,
// their top 0, and values tells whether a cell holds a value or a formula.
func (r *reader) readCells(x *xmlx.Reader, t *table, rowStyle string, draw func(se xml.StartElement, col int) error) (cells []model.Cell, merges, arrays []model.CellRange, values bool, format uint32, err error) {
	// The runs of cells without value, whose formats depend on that of the
	// row, which the last one may give.
	type run struct {
		at, from, to int // before cells[at], the columns from to to
		style        string
	}
	var empty []run
	format = r.styles.id(r.wb, rowStyle, &model.Cell{})
	col := 0
	err = x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSTable, "table-cell") && se.Name != name(odf.NSTable, "covered-table-cell") {
			return nil
		}
		n := repeated(se, "number-columns-repeated")
		if col >= maxColumns {
			return nil
		}
		c, err := r.readCell(x, se, func(se xml.StartElement) error { return draw(se, col) })
		if err != nil {
			return err
		}
		if a, ok := setFormula(&c, se, col); ok {
			arrays = append(arrays, a)
		}
		if m, ok := spanned(se, col); ok && se.Name.Local == "table-cell" {
			merges = append(merges, m)
		}
		style := attr(se, odf.NSTable, "style-name")
		if style == "" {
			style = rowStyle
		}
		switch {
		case c.Type != model.NoValue:
			values = true
			for i := range min(n, maxRepeated, maxColumns-col) {
				c.Col = col + i
				own := style
				if own == "" {
					own = columnStyle(t.columns, c.Col)
				}
				c.Format = r.styles.id(r.wb, own, &c)
				cells = append(cells, c)
			}
		case n > 1 && t.spans(col+n):
			if style != "" {
				format = r.styles.id(r.wb, style, &c)
			}
		default:
			empty = append(empty, run{len(cells), col, min(col+n, maxColumns), style})
		}
		col += n
		return nil
	})
	if len(empty) == 0 || err != nil {
		return cells, merges, arrays, values, format, err
	}
	// The empty cells of another format than the one they would take.
	var all []model.Cell
	added, done := 0, 0
	for _, e := range empty {
		all, done = append(all, cells[done:e.at]...), e.at
		if e.style == "" && format == 0 {
			continue // all of the format of their column
		}
		for c := e.from; c < e.to; c++ {
			inherited := format
			column := columnStyle(t.columns, c)
			if inherited == 0 {
				inherited = r.styles.id(r.wb, column, &model.Cell{})
			}
			own := e.style
			if own == "" {
				own = column
			}
			if id := r.styles.id(r.wb, own, &model.Cell{}); id != inherited && added < t.budget {
				all = append(all, model.Cell{Col: c, Format: id})
				added++
			}
		}
	}
	return append(all, cells[done:]...), merges, arrays, values, format, nil
}

// readCell reads a table-cell, se: its value, of its type, and its text,
// a line per paragraph, with the target of its first hyperlink; that of a
// formula is the value it had when saved.
func (r *reader) readCell(x *xmlx.Reader, se xml.StartElement, other func(se xml.StartElement) error) (model.Cell, error) {
	var c model.Cell
	typ := attr(se, odf.NSOffice, "value-type")
	if typ == "" || attr(se, nsCalcExt, "value-type") == "error" {
		typ = attr(se, nsCalcExt, "value-type") // an error shows as its text, as in xlsx
	}
	text, link, err := readText(x, other)
	if err != nil {
		return c, err
	}
	switch typ {
	case "float", "percentage", "currency":
		if v, err := strconv.ParseFloat(attr(se, odf.NSOffice, "value"), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			c.Type, c.Number = model.NumberCell, v
		}
	case "boolean":
		c.Type, c.Bool = model.BoolCell, attr(se, odf.NSOffice, "boolean-value") == "true"
	case "date":
		if t, ok := xmlx.ParseDate(attr(se, odf.NSOffice, "date-value")); ok {
			if !r.wb.Date1904 && t.Truncate(24*time.Hour).Equal(day0) {
				t = t.AddDate(0, 0, 1)
			}
			c.Type, c.Time = model.DateCell, t
		}
	case "time":
		if days, ok := parseTime(attr(se, odf.NSOffice, "time-value")); ok {
			c.Type, c.Number = model.NumberCell, days
			if t, ok := numfmt.Time(days, r.wb.Date1904); ok {
				c.Type, c.Number, c.Time = model.DateCell, 0, t
			}
		}
	case "error":
		c.Type, c.Text = model.TextCell, text
	case "string":
		if v, ok := xmlx.Attr(se, odf.NSOffice, "string-value"); ok {
			text = v
		}
		c.Type, c.Text, c.Link = model.TextCell, text, link
	case "":
		if text != "" { // text of no type, as some producers write it
			c.Type, c.Text, c.Link = model.TextCell, text, link
		}
	}
	return c, nil
}

// nsCalcExt is the namespace of the value types LibreOffice adds, of errors
// among them.
const nsCalcExt = "urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0"

// readText reads the paragraphs of a cell: their text, a line each, and
// the target of their first hyperlink.
func readText(x *xmlx.Reader, other func(se xml.StartElement) error) (text, link string, err error) {
	var lines []string
	err = x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSText, "p") && se.Name != name(odf.NSText, "h") {
			if other != nil {
				return other(se)
			}
			return nil
		}
		line, l, err := readLine(x)
		if link == "" {
			link = l
		}
		lines = append(lines, line)
		return err
	})
	return strings.Join(lines, "\n"), link, err
}

// readLine reads the text of a paragraph, and the target of its first
// hyperlink.
func readLine(x *xmlx.Reader) (line, link string, err error) {
	{
		t := odf.NewText()
		var read func() error
		read = func() error {
			return x.Mixed(func(se xml.StartElement) error {
				if se.Name.Space != odf.NSText {
					return nil
				}
				switch se.Name.Local {
				case "s":
					c, err := strconv.Atoi(attr(se, odf.NSText, "c"))
					if err != nil || c < 1 {
						c = 1
					}
					t.Spaces(min(c, 1<<16))
				case "tab":
					t.Special('\t')
				case "line-break":
					t.Special('\n')
				case "a":
					if link == "" {
						link = odf.Unhref(attr(se, odf.NSXLink, "href"))
					}
					return read()
				case "note", "annotation", "bookmark", "bookmark-start", "bookmark-end", "change", "change-start", "change-end":
					return nil
				default:
					return read()
				}
				return nil
			}, t.Data)
		}
		err := read()
		return t.Take(), link, err
	}
}

// parseTime returns the days of an ISO 8601 duration such as PT12H30M15S,
// which ODF gives times as.
func parseTime(v string) (days float64, ok bool) {
	neg := strings.HasPrefix(v, "-")
	v = strings.TrimPrefix(v, "-")
	if !strings.HasPrefix(v, "P") {
		return 0, false
	}
	seconds := 0.0
	inTime := false
	num := ""
	for _, ch := range v[1:] {
		switch {
		case ch == 'T':
			inTime = true
		case ch >= '0' && ch <= '9' || ch == '.':
			num += string(ch)
		default:
			f, err := strconv.ParseFloat(num, 64)
			if err != nil || f > 1e9 {
				return 0, false
			}
			num = ""
			unit := map[rune]float64{'D': 86400, 'H': 3600, 'M': 60, 'S': 1}[ch]
			if ch == 'M' && !inTime || unit == 0 {
				return 0, false // months and years, which no time holds
			}
			seconds += f * unit
		}
	}
	if neg {
		seconds = -seconds
	}
	return seconds / 86400, true
}
