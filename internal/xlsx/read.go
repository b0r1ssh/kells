package xlsx

import (
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// The most rows and columns a sheet holds, those of Excel.
const (
	maxRows    = 1 << 20
	maxColumns = 1 << 14
)

// reader reads the parts of an xlsx file into a workbook.
type reader struct {
	zr *zipx.Reader
	wb *model.Workbook
	// strings are the shared strings; numFmts the number format of each
	// cell format of styles.xml, by its index.
	strings []string
	numFmts []string
}

func name(local string) xml.Name { return xml.Name{Space: nsMain, Local: local} }

func attr(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, "", local)
	return strings.TrimSpace(v)
}

// sheetRef is a sheet that workbook.xml lists: its name, whether it is
// hidden, and its relationship.
type sheetRef struct {
	name, rel string
	hidden    bool
}

// Read reads the workbook of zr, an xlsx file: its properties, its date
// system, its sheets in order with their cells, and the sheet shown first.
func Read(zr *zipx.Reader) (*model.Workbook, error) {
	main, _, err := opc.MainPart(zr)
	if err != nil {
		return nil, err
	}
	rels, err := opc.ReadRels(zr, main)
	if err != nil {
		return nil, err
	}
	r := &reader{zr: zr, wb: &model.Workbook{}}
	// Properties damaged do not keep the workbook from being read, as
	// office suites open it.
	if m, err := opc.ReadProperties(zr); err == nil {
		r.wb.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	var refs []sheetRef
	err = opc.ReadXML(zr, main, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case name("workbookPr"):
				r.wb.Date1904 = on(attr(se, "date1904"))
			case name("bookViews"):
				return x.Children(func(se xml.StartElement) error {
					if v, err := strconv.Atoi(attr(se, "activeTab")); err == nil && se.Name == name("workbookView") && v > 0 {
						r.wb.Active = v
					}
					return nil
				})
			case name("sheets"):
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name("sheet") {
						return nil
					}
					id, _ := xmlx.Attr(se, opc.NSRelationship, "id")
					state := attr(se, "state")
					refs = append(refs, sheetRef{name: attr(se, "name"), rel: strings.TrimSpace(id), hidden: state == "hidden" || state == "veryHidden"})
					return nil
				})
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	byID := map[string]string{}
	for _, rel := range rels {
		if rel.External {
			continue
		}
		target := opc.Resolve(main, rel.Target)
		switch rel.Type {
		case relWorksheet:
			byID[rel.ID] = target
		case relSharedStrings:
			if zr.File(target) != nil {
				if err := opc.ReadXML(zr, target, r.readSharedStrings); err != nil {
					return nil, err
				}
			}
		case relStyles:
			if zr.File(target) != nil {
				if err := opc.ReadXML(zr, target, r.readStyles); err != nil {
					return nil, err
				}
			}
		}
	}
	active := r.wb.Active
	r.wb.Active = 0
	for i, ref := range refs {
		target, ok := byID[ref.rel]
		if !ok || zr.File(target) == nil {
			continue // a chart sheet or a sheet missing, which kells does not read
		}
		sh := &model.Sheet{Name: ref.name, Hidden: ref.hidden}
		if err := r.readSheet(target, sh); err != nil {
			return nil, err
		}
		if i == active {
			r.wb.Active = len(r.wb.Sheets)
		}
		r.wb.Sheets = append(r.wb.Sheets, sh)
	}
	return r.wb, nil
}

// on reports whether the boolean attribute value v is true.
func on(v string) bool { return v == "1" || v == "true" || v == "on" }

// readSharedStrings reads sharedStrings.xml: the text of each item, that
// of its runs of rich text, their phonetic reading left out.
func (r *reader) readSharedStrings(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name("si") {
			return nil
		}
		text, err := readText(x)
		r.strings = append(r.strings, text)
		return err
	})
}

// readText reads the text of an si or an is: its t, or the t of its runs.
func readText(x *xmlx.Reader) (string, error) {
	var b strings.Builder
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("t"):
			t, err := x.Text()
			b.WriteString(t)
			return err
		case name("r"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name("t") {
					t, err := x.Text()
					b.WriteString(t)
					return err
				}
				return nil
			})
		}
		return nil
	})
	return b.String(), err
}

// readStyles reads styles.xml: the number format of each cell format,
// which tells dates from numbers.
func (r *reader) readStyles(x *xmlx.Reader) error {
	custom := map[int]string{}
	var ids []int
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("numFmts"):
			return x.Children(func(se xml.StartElement) error {
				if id, err := strconv.Atoi(attr(se, "numFmtId")); err == nil && se.Name == name("numFmt") {
					v, _ := xmlx.Attr(se, "", "formatCode")
					custom[id] = v
				}
				return nil
			})
		case name("cellXfs"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name("xf") {
					id, _ := strconv.Atoi(attr(se, "numFmtId"))
					ids = append(ids, id)
				}
				return nil
			})
		}
		return nil
	})
	r.numFmts = make([]string, len(ids))
	for i, id := range ids {
		if code, ok := custom[id]; ok {
			r.numFmts[i] = code
		} else {
			r.numFmts[i] = numfmt.Builtin(id)
		}
	}
	return err
}

// readSheet reads the worksheet part called name into sh: its cells, row
// by row, and their hyperlinks.
func (r *reader) readSheet(part string, sh *model.Sheet) error {
	rels, err := opc.ReadRels(r.zr, part)
	if err != nil {
		return err
	}
	links := map[string]string{}
	for _, rel := range rels {
		if rel.Type == relHyperlink {
			links[rel.ID] = rel.Target
		}
	}
	return opc.ReadXML(r.zr, part, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case name("sheetData"):
				return r.readRows(x, sh)
			case name("hyperlinks"):
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name("hyperlink") {
						return nil
					}
					row, col, ok := parseRef(attr(se, "ref"))
					if !ok {
						return nil
					}
					id, _ := xmlx.Attr(se, opc.NSRelationship, "id")
					target := links[strings.TrimSpace(id)]
					if target == "" {
						if loc := attr(se, "location"); loc != "" {
							target = "#" + loc
						}
					}
					if c := sh.Cell(row, col); c != nil && c.Type == model.TextCell && target != "" {
						c.Link = target
					}
					return nil
				})
			}
			return nil
		})
	})
}

// readRows reads sheetData: its rows and their cells, in order. A row or
// a cell without a reference follows the one before it.
func (r *reader) readRows(x *xmlx.Reader, sh *model.Sheet) error {
	row := -1
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name("row") {
			return nil
		}
		if v, err := strconv.Atoi(attr(se, "r")); err == nil && v > row+1 && v <= maxRows {
			row = v - 1
		} else {
			row++
		}
		if row >= maxRows {
			return nil
		}
		col := -1
		return x.Children(func(se xml.StartElement) error {
			if se.Name != name("c") {
				return nil
			}
			if _, c, ok := parseRef(attr(se, "r")); ok && c > col {
				col = c
			} else {
				col++
			}
			if col >= maxColumns {
				return nil
			}
			cell, err := r.readCell(x, se, col)
			if err == nil && cell.Type != model.NoValue {
				sh.SetCell(row, cell)
			}
			return err
		})
	})
}

// readCell reads c, se, the cell of column col: its value, of its type,
// or, for a formula, the value it had when saved.
func (r *reader) readCell(x *xmlx.Reader, se xml.StartElement, col int) (model.Cell, error) {
	c := model.Cell{Col: col}
	typ := attr(se, "t")
	style, _ := strconv.Atoi(attr(se, "s"))
	var value string
	hasValue := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("v"):
			v, err := x.Text()
			value, hasValue = v, true
			return err
		case name("is"):
			t, err := readText(x)
			value, hasValue = t, true
			return err
		}
		return nil
	})
	if err != nil || !hasValue {
		return c, err
	}
	switch typ {
	case "s":
		if i, ok := parseInt(value); ok && i >= 0 && i < len(r.strings) {
			c.Type, c.Text = model.TextCell, r.strings[i]
		}
	case "inlineStr", "str", "e":
		c.Type, c.Text = model.TextCell, value
	case "b":
		c.Type, c.Bool = model.BoolCell, strings.TrimSpace(value) == "1"
	case "d":
		if t, ok := parseDate(value); ok {
			c.Type, c.Time = model.DateCell, t
		}
	default:
		v, ok := parseFloat(value)
		if !ok {
			return c, nil // a value that is no number: no value
		}
		c.Type, c.Number = model.NumberCell, v
		if style >= 0 && style < len(r.numFmts) && numfmt.IsDate(r.numFmts[style]) {
			if t, ok := numfmt.Time(v, r.wb.Date1904); ok {
				c.Type, c.Number, c.Time = model.DateCell, 0, t
			}
		}
	}
	return c, nil
}

// parseInt returns the integer of v, and whether it is one.
func parseInt(v string) (int, bool) {
	i, err := strconv.Atoi(strings.TrimSpace(v))
	return i, err == nil
}

// parseFloat returns the number of v, and whether it is one.
func parseFloat(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f, err == nil
}

// parseDate returns the date of an ISO 8601 value, with or without a time.
func parseDate(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	for _, layout := range []string{"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC), true
		}
	}
	return time.Time{}, false
}

// parseRef returns the row and the column, from 0, of a reference such as
// B2, and whether it is one.
func parseRef(ref string) (row, col int, ok bool) {
	i := 0
	for i < len(ref) && i < 3 && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(ref) {
		return 0, 0, false
	}
	n, err := strconv.Atoi(ref[i:])
	if err != nil || n < 1 || n > maxRows || col > maxColumns {
		return 0, 0, false
	}
	return n - 1, col - 1, true
}
