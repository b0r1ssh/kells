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

// The most rows and columns a sheet holds, and the most rows or columns
// of a value a repeated element stands for that the reader writes out:
// office suites repeat empty rows and cells to the end of the sheet,
// which take no room.
const (
	maxRows     = 1 << 20
	maxColumns  = 1 << 14
	maxRepeated = 1 << 12
)

// reader reads the parts of an ods file into a workbook.
type reader struct {
	zr     *zipx.Reader
	wb     *model.Workbook
	hidden map[string]bool // the styles of tables that hide them
}

func name(space, local string) xml.Name { return xml.Name{Space: space, Local: local} }

func attr(se xml.StartElement, space, local string) string {
	v, _ := xmlx.Attr(se, space, local)
	return strings.TrimSpace(v)
}

// Read reads the workbook of zr, an ods file: its properties, its date
// system, its sheets in order with their cells, and the sheet shown first.
func Read(zr *zipx.Reader) (*model.Workbook, error) {
	r := &reader{zr: zr, wb: &model.Workbook{}, hidden: map[string]bool{}}
	// Properties damaged do not keep the workbook from being read, as
	// office suites open it.
	if m, err := odf.ReadMeta(zr); err == nil {
		r.wb.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	if err := r.readXML("content.xml", r.readContent); err != nil {
		return nil, err
	}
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

// readContent reads content.xml: the styles that hide sheets, then the
// date system and the sheets.
func (r *reader) readContent(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "automatic-styles"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name(odf.NSStyle, "style") || attr(se, odf.NSStyle, "family") != "table" {
					return nil
				}
				n := attr(se, odf.NSStyle, "name")
				return x.Children(func(se xml.StartElement) error {
					if se.Name == name(odf.NSStyle, "table-properties") && attr(se, odf.NSTable, "display") == "false" {
						r.hidden[n] = true
					}
					return nil
				})
			})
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
					case name(odf.NSTable, "table"):
						sh := &model.Sheet{Name: attr(se, odf.NSTable, "name"), Hidden: r.hidden[attr(se, odf.NSTable, "style-name")]}
						r.wb.Sheets = append(r.wb.Sheets, sh)
						row := 0
						return r.readRows(x, sh, &row)
					}
					return nil
				})
			})
		}
		return nil
	})
}

// readRows reads the rows of a table, or of a group of rows, into sh, from
// row on.
func (r *reader) readRows(x *xmlx.Reader, sh *model.Sheet, row *int) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSTable, "table-row-group"), name(odf.NSTable, "table-rows"), name(odf.NSTable, "table-header-rows"):
			return r.readRows(x, sh, row)
		case name(odf.NSTable, "table-row"):
			n := repeated(se, "number-rows-repeated")
			if *row >= maxRows {
				return nil
			}
			cells, err := r.readCells(x)
			if err != nil {
				return err
			}
			if len(cells) > 0 {
				for i := range min(n, maxRepeated, maxRows-*row) {
					for _, c := range cells {
						sh.SetCell(*row+i, c)
					}
				}
			}
			*row += n
		}
		return nil
	})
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

// readCells reads the cells of a table-row: those of a value, in order.
func (r *reader) readCells(x *xmlx.Reader) ([]model.Cell, error) {
	var cells []model.Cell
	col := 0
	err := x.Children(func(se xml.StartElement) error {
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
		if c.Type != model.NoValue {
			for i := range min(n, maxRepeated, maxColumns-col) {
				c.Col = col + i
				cells = append(cells, c)
			}
		}
		col += n
		return nil
	})
	return cells, err
}

// readCell reads a table-cell, se: its value, of its type, and its text,
// a line per paragraph, with the target of its first hyperlink. A formula
// gives the value it had when saved.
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

// readSettings reads settings.xml: the sheet active, by its name.
func (r *reader) readSettings(x *xmlx.Reader) error {
	var walk func() error
	walk = func() error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name == name(nsConfig, "config-item") && attr(se, nsConfig, "name") == "ActiveTable" {
				v, err := x.Text()
				for i, sh := range r.wb.Sheets {
					if sh.Name == strings.TrimSpace(v) {
						r.wb.Active = i
						break
					}
				}
				return err
			}
			return walk()
		})
	}
	return walk()
}
