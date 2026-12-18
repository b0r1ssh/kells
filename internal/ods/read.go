package ods

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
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
	maxRows      = 1 << 20
	maxColumns   = 1 << 14
	maxRepeated  = 1 << 12
	maxFormatted = 1 << 17
	// maxColumnsOfBook is the most columns of the sheets of a workbook: one
	// element may stand for all those of a sheet.
	maxColumnsOfBook = 1 << 22
)

// reader reads the parts of an ods file into a workbook.
type reader struct {
	zr     *zipx.Reader
	wb     *model.Workbook
	looks  looks // the styles of tables, columns and rows
	styles *styles
	// columns is how many more columns the sheets may hold, over the
	// workbook.
	columns int
}

// table is what the reader knows of the table it reads: its columns, and
// how many more cells of a format alone, and merged ranges, it may write
// out.
type table struct {
	columns []span
	budget  int
	// entries is how many more columns the sheets of the workbook may hold.
	entries *int
}

func name(space, local string) xml.Name { return xml.Name{Space: space, Local: local} }

func attr(se xml.StartElement, space, local string) string {
	v, _ := xmlx.Attr(se, space, local)
	return strings.TrimSpace(v)
}

// Read reads the workbook of zr, an ods file: its properties, its date
// system, its sheets in order with their cells, and the sheet shown first.
func Read(zr *zipx.Reader) (*model.Workbook, error) {
	r := &reader{zr: zr, wb: &model.Workbook{}, looks: newLooks(), styles: newStyles(), columns: maxColumnsOfBook}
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
		_ = r.readXML("styles.xml", r.readStyles)
	}
	if err := r.readXML("content.xml", r.readContent); err != nil {
		return nil, err
	}
	base := r.styles.resolve("Default", 0)
	r.wb.SetFont(base.f.Run())
	r.keep()
	if zr.File("settings.xml") != nil {
		// Settings damaged keep the first sheet active, as office suites do.
		_ = r.readXML("settings.xml", r.readSettings)
	}
	return r.wb, nil
}

// readXML reads the XML part called name with fn, inside its root.
func (r *reader) readXML(part string, fn func(x *xmlx.Reader) error) error {
	rc, err := r.zr.Open(part)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	x := xmlx.NewReader(rc)
	if _, err := x.Root(); err != nil {
		return fmt.Errorf("%s: %w", part, err)
	}
	if err := fn(x); err != nil {
		return fmt.Errorf("%s: %w", part, err)
	}
	return nil
}

// readContent reads content.xml: its font faces and automatic styles,
// then the date system and the sheets.
func (r *reader) readContent(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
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
				return x.Children(func(se xml.StartElement) error {
					switch se.Name {
					case name(odf.NSTable, "calculation-settings"):
						return x.Children(func(se xml.StartElement) error {
							if se.Name == name(odf.NSTable, "null-date") {
								r.wb.Date1904 = attr(se, odf.NSTable, "date-value") == "1904-01-01"
							}
							return nil
						})
					case name(odf.NSTable, "named-expressions"):
						return r.readNames(x, nil)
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
							}
							return nil
						})
						t.settle(r, sh)
						return err
					}
					return nil
				})
			})
		}
		return nil
	})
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
// stands for: its cells, its height, its format and whether it is hidden. Rows without
// value repeated up to the end of the sheet format, size or hide the whole
// sheet, which the model does not hold.
func (r *reader) readRow(x *xmlx.Reader, se xml.StartElement, sh *model.Sheet, t *table, row *int) error {
	n := repeated(se, "number-rows-repeated")
	if *row >= maxRows {
		return nil
	}
	cells, merges, arrays, values, format, err := r.readCells(x, t, attr(se, odf.NSTable, "default-cell-style-name"))
	if err != nil {
		return err
	}
	height, hidden := r.looks.heights[attr(se, odf.NSTable, "style-name")], hides(se)
	times := min(n, maxRepeated, maxRows-*row)
	if !values && n > 1 && sheetEnd(*row+n, 1<<16, maxRows) {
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

// sheetEnd reports whether a run of rows or columns that ends before end
// reaches the end of a sheet, of one of the sizes limits.
func sheetEnd(end int, limits ...int) bool {
	for _, l := range limits {
		if end == l {
			return true
		}
	}
	return end >= limits[len(limits)-1]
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
func (r *reader) readCells(x *xmlx.Reader, t *table, rowStyle string) (cells []model.Cell, merges, arrays []model.CellRange, values bool, format uint32, err error) {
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
		c, err := r.readCell(x, se)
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
		case n > 1 && sheetEnd(col+n, 1<<10, maxColumns):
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
func (r *reader) readCell(x *xmlx.Reader, se xml.StartElement) (model.Cell, error) {
	var c model.Cell
	typ := attr(se, odf.NSOffice, "value-type")
	if typ == "" || attr(se, nsCalcExt, "value-type") == "error" {
		typ = attr(se, nsCalcExt, "value-type") // an error shows as its text, as in xlsx
	}
	text, link, err := readText(x)
	if err != nil {
		return c, err
	}
	switch typ {
	case "float", "percentage", "currency":
		if v, err := strconv.ParseFloat(attr(se, odf.NSOffice, "value"), 64); err == nil {
			c.Type, c.Number = model.NumberCell, v
		}
	case "boolean":
		c.Type, c.Bool = model.BoolCell, attr(se, odf.NSOffice, "boolean-value") == "true"
	case "date":
		if t, ok := parseDate(attr(se, odf.NSOffice, "date-value")); ok {
			c.Type, c.Time = model.DateCell, t
		}
	case "time":
		if d, ok := parseDuration(attr(se, odf.NSOffice, "time-value")); ok {
			c.Type, c.Time = model.DateCell, time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(d)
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
func readText(x *xmlx.Reader) (text, link string, err error) {
	var lines []string
	err = x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSText, "p") && se.Name != name(odf.NSText, "h") {
			return nil
		}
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
		lines = append(lines, t.Take())
		return err
	})
	return strings.Join(lines, "\n"), link, err
}

// parseDate returns the date of an ISO 8601 value, with or without a time,
// as its clock shows it.
func parseDate(v string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05.999999999Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC), true
		}
	}
	return time.Time{}, false
}

// parseDuration returns the duration of an ISO 8601 value such as
// PT12H30M15S, which ODF gives times as.
func parseDuration(v string) (time.Duration, bool) {
	neg := strings.HasPrefix(v, "-")
	v = strings.TrimPrefix(v, "-")
	if !strings.HasPrefix(v, "P") {
		return 0, false
	}
	var d time.Duration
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
			if err != nil || f > 1e6 {
				return 0, false
			}
			num = ""
			unit := map[rune]time.Duration{'D': 24 * time.Hour, 'H': time.Hour, 'M': time.Minute, 'S': time.Second}[ch]
			if ch == 'M' && !inTime || unit == 0 {
				return 0, false // months and years, which no time holds
			}
			d += time.Duration(f * float64(unit))
		}
	}
	if neg {
		d = -d
	}
	return d.Round(time.Millisecond), true
}
