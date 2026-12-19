package xlsx

import (
	"bytes"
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

// maxShared is the most bytes of formulas the reader writes out for cells
// that share one: a small file may share a long formula among a million of
// them.
const maxShared = 1 << 28

// maxColumnsOfBook is the most columns the reader writes out, over the
// sheets of a workbook: one element may stand for all those of a sheet.
const maxColumnsOfBook = 1 << 22

// reader reads the parts of an xlsx file into a workbook.
type reader struct {
	zr *zipx.Reader
	wb *model.Workbook
	// strings are the shared strings; xfs the cell formats of styles.xml,
	// by their index, with the colors they use.
	strings []string
	xfs     []xfInfo
	text    []byte // what readText makes
	colors  colors
	// keeper gathers the parts the workbook keeps, nil for none; pivots is
	// set when it keeps the caches of pivot tables, and styles gathers the
	// elements of styles.xml kept.
	keeper  *opc.Keeper
	pivots  bool
	styles  *fragments
	names   []bookName
	numFmts map[int]string // the custom number formats, by id
	// shared is how many more bytes of formulas the cells that share one
	// may take, over the workbook.
	shared int
	// columns is how many more columns the sheets may hold, over the
	// workbook.
	columns int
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
	r := &reader{zr: zr, wb: &model.Workbook{}, colors: colors{theme: officeTheme}, shared: maxShared, columns: maxColumnsOfBook}
	// Properties damaged do not keep the workbook from being read, as
	// office suites open it.
	if m, err := opc.ReadProperties(zr); err == nil {
		r.wb.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	var refs []sheetRef
	var book *fragments
	err = opc.ReadRaw(zr, main, func(x *xmlx.Reader, root xml.StartElement) error {
		book = newFragments(root)
		return x.Children(func(se xml.StartElement) error {
			if se.Name.Space == nsMain && keptOfBook[se.Name.Local] {
				return book.raw(x, se.Name.Local)
			}
			switch se.Name {
			case name("definedNames"):
				return r.readNames(x)
			case name("calcPr"):
				book.attrs(se, calcPrKey, calcAttrs)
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
	if book.ok {
		if r.keeper = opc.NewKeeper(zr, formatName, main, rewrittenType); r.keeper != nil {
			book.settle(r.keeper.Add(main, rels, func(t string) bool { return !rewrittenRel(t) }))
			r.pivots = book.m["pivotCaches"] != nil
		}
	}
	byID := map[string]string{}
	parts := map[string]string{} // the target of each kind of part, the first
	for _, rel := range rels {
		target := opc.Resolve(main, rel.Target)
		if rel.External || zr.File(target) == nil {
			continue
		}
		if rel.Type == relWorksheet {
			byID[rel.ID] = target
		} else if _, ok := parts[rel.Type]; !ok {
			parts[rel.Type] = target
		}
	}
	// The theme first, whose colors the styles take.
	for _, p := range []struct {
		rel  string
		read func(x *xmlx.Reader, root xml.StartElement) error
	}{
		{relTheme, nil}, {relStyles, r.readStyles}, {relSharedStrings, r.readSharedStrings},
	} {
		target, ok := parts[p.rel]
		switch {
		case !ok:
		case p.read == nil:
			// A theme damaged leaves the colors of Office, as Excel does.
			_ = r.colors.readTheme(r, target)
		default:
			if err := opc.ReadRaw(zr, target, p.read); err != nil {
				return nil, err
			}
		}
	}
	active := r.wb.Active
	r.wb.Active = 0
	sheets := make([]*model.Sheet, len(refs)) // nil for one not read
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
		sheets[i] = sh
	}
	for _, n := range r.names {
		if n.local {
			if n.sheet < 0 || n.sheet >= len(sheets) || sheets[n.sheet] == nil {
				continue
			}
			n.Sheet = sheets[n.sheet]
		}
		r.wb.Names = append(r.wb.Names, n.Name)
	}
	if r.keeper != nil {
		r.wb.Original = r.keeper.Original()
		r.wb.Original.Fragments, r.wb.Original.NumFmts = book.m, r.numFmts
		if r.styles != nil {
			for key, data := range r.styles.m {
				book.m[stylesPrefix+key] = data
			}
		}
	}
	return r.wb, nil
}

// on reports whether the boolean attribute value v is true.
func on(v string) bool { return v == "1" || v == "true" || v == "on" }

// readSharedStrings reads sharedStrings.xml: the text of each item, that
// of its runs of rich text, their phonetic reading left out.
func (r *reader) readSharedStrings(x *xmlx.Reader, _ xml.StartElement) error {
	return x.Elements(func(e *xmlx.Element) error {
		if e.Name != name("si") {
			return nil
		}
		text, err := r.readText(x)
		r.strings = append(r.strings, string(text))
		return err
	})
}

// readText reads the text of an si or an is: its t, or the t of its runs.
// It is valid until the next one.
func (r *reader) readText(x *xmlx.Reader) ([]byte, error) {
	r.text = r.text[:0]
	text := func() error {
		t, err := x.TextBytes()
		r.text = append(r.text, t...)
		return err
	}
	err := x.Elements(func(e *xmlx.Element) error {
		switch e.Name {
		case name("t"):
			return text()
		case name("r"):
			return x.Elements(func(e *xmlx.Element) error {
				if e.Name == name("t") {
					return text()
				}
				return nil
			})
		}
		return nil
	})
	return r.text, err
}

// readSheet reads the worksheet part called name into sh: the color of its
// tab, its panes, its columns, its merged cells, and its cells, row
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
	sr := &sheetReader{reader: r, sh: sh}
	err = opc.ReadRaw(r.zr, part, func(x *xmlx.Reader, root xml.StartElement) error {
		sr.kept = newFragments(root)
		return x.Children(func(se xml.StartElement) error {
			if se.Name == name("sheetFormatPr") {
				sr.readDefaults(se)
			}
			if se.Name.Space == nsMain && keptOfSheet[se.Name.Local] {
				return sr.kept.raw(x, se.Name.Local)
			}
			switch se.Name {
			case xml.Name{Space: xmlx.NSCompatibility, Local: "AlternateContent"}:
				return sr.kept.alternate(x)
			case name("sheetPr"):
				sr.kept.attrs(se, sheetPrAttrs, nil)
				return sr.readProperties(x)
			case name("sheetViews"):
				return sr.readView(x)
			case name("cols"):
				return sr.readColumns(x)
			case name("mergeCells"):
				return sr.readMerges(x)
			case name("sheetData"):
				return sr.readRows(x)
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
	sr.settle()
	if err == nil {
		r.keepSheet(sh, part, rels, sr.kept)
	}
	return err
}

// readRows reads sheetData: its rows and their cells, in order. A row or
// a cell without a reference follows the one before it.
func (r *sheetReader) readRows(x *xmlx.Reader) error {
	row := -1
	return x.Elements(func(e *xmlx.Element) error {
		if e.Name != name("row") {
			return nil
		}
		if v, ok := parseInt(e.Attr("r")); ok && v > row+1 && v <= maxRows {
			row = v - 1
		} else {
			row++
		}
		if row >= maxRows {
			return nil
		}
		r.readRowLayout(e, row)
		// The cells are in order: they go to the row at once, in the room
		// they need.
		r.cells = r.cells[:0]
		col := -1
		err := x.Elements(func(e *xmlx.Element) error {
			if e.Name != name("c") {
				return nil
			}
			if _, c, ok := parseRef(e.Attr("r")); ok && c > col {
				col = c
			} else {
				col++
			}
			if col >= maxColumns {
				return nil
			}
			cell, err := r.readCell(x, e, row, col)
			if err == nil && (cell.Type != model.NoValue || cell.Format != r.sh.FormatAt(row, col)) {
				r.cells = append(r.cells, cell)
			}
			return err
		})
		if len(r.cells) > 0 {
			r.sh.TouchRow(row).Cells = append(make([]model.Cell, 0, len(r.cells)), r.cells...)
		}
		return err
	})
}

// readCell reads c, e, the cell at row and col: its value, of its type, or
// its formula with the value it had when saved, and its format.
func (r *sheetReader) readCell(x *xmlx.Reader, e *xmlx.Element, row, col int) (model.Cell, error) {
	c := model.Cell{Col: col}
	style, _ := parseInt(e.Attr("s"))
	typ := typeOf(e.Attr("t"))
	var f *cellFormula
	err := x.Elements(func(e *xmlx.Element) error {
		switch e.Name {
		case name("f"):
			f = &cellFormula{typ: string(e.Attr("t")), index: string(e.Attr("si")), ref: string(e.Attr("ref"))}
			t, err := x.Text()
			f.text = t
			return err
		case name("v"):
			v, err := x.TextBytes()
			r.setValue(&c, typ, v, style)
			return err
		case name("is"):
			v, err := r.readText(x)
			r.setValue(&c, typ, v, style)
			return err
		}
		return nil
	})
	if f != nil {
		r.setFormula(&c, *f, row)
	}
	c.Format = r.format(style, &c)
	return c, err
}

// valueType is the type of the value of a cell, its attribute t.
type valueType uint8

const (
	numberValue valueType = iota
	sharedValue
	textValue // inline, of a formula, or of an error
	boolValue
	dateValue
)

func typeOf(t []byte) valueType {
	switch string(t) {
	case "s":
		return sharedValue
	case "inlineStr", "str", "e":
		return textValue
	case "b":
		return boolValue
	case "d":
		return dateValue
	}
	return numberValue
}

// setValue gives c, a cell of format style in cellXfs, the value v of type
// typ, none when it is not of that type.
func (r *reader) setValue(c *model.Cell, typ valueType, v []byte, style int) {
	*c = model.Cell{Col: c.Col}
	switch typ {
	case sharedValue:
		if i, ok := parseInt(v); ok && i >= 0 && i < len(r.strings) {
			c.Type, c.Text = model.TextCell, r.strings[i]
		}
	case textValue:
		c.Type, c.Text = model.TextCell, string(v)
	case boolValue:
		c.Type, c.Bool = model.BoolCell, string(bytes.TrimSpace(v)) == "1"
	case dateValue:
		if t, ok := parseDate(string(v)); ok {
			c.Type, c.Time = model.DateCell, t
		}
	case numberValue:
		n, ok := parseFloat(v)
		if !ok {
			return
		}
		c.Type, c.Number = model.NumberCell, n
		if style >= 0 && style < len(r.xfs) && r.xfs[style].date {
			if t, ok := numfmt.Time(n, r.wb.Date1904); ok {
				c.Type, c.Number, c.Time = model.DateCell, 0, t
			}
		}
	}
}

// setFormula makes c, a cell of row that holds the value of the formula f,
// hold f, with the value as its result.
func (r *sheetReader) setFormula(c *model.Cell, f cellFormula, row int) {
	text := r.formula(f, row, c.Col)
	if text == "" {
		return
	}
	if f.typ == "array" {
		a, ok := parseRange(f.ref)
		if !ok || a.Top != row || a.Left != c.Col {
			a = model.CellRange{Top: row, Left: c.Col, Bottom: row, Right: c.Col}
		}
		r.sh.Arrays = append(r.sh.Arrays, a)
	}
	v := *c
	*c = model.Cell{Col: c.Col, Type: model.FormulaCell, Text: text}
	c.SetResult(v)
}

// parseInt returns the integer of v, and whether it is one.
func parseInt[T string | []byte](v T) (int, bool) {
	if n, ok := digits(v); ok {
		return int(n), true
	}
	if len(v) == 0 {
		return 0, false
	}
	i, err := strconv.Atoi(strings.TrimSpace(string(v)))
	return i, err == nil
}

// parseFloat returns the number of v, and whether it is one.
func parseFloat[T string | []byte](v T) (float64, bool) {
	if n, ok := digits(v); ok {
		return float64(n), true
	}
	if len(v) == 0 {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
	return f, err == nil
}

// digits returns the number v writes with digits alone, as most are: 15 at
// most, which a float64 and an int of 64 bits hold exactly, 9 for an int of
// 32.
func digits[T string | []byte](v T) (int64, bool) {
	if len(v) == 0 || len(v) > 15 || strconv.IntSize == 32 && len(v) > 9 {
		return 0, false
	}
	var n int64
	for i := range len(v) {
		c := v[i] - '0'
		if c > 9 {
			return 0, false
		}
		n = n*10 + int64(c)
	}
	return n, true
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
func parseRef[T string | []byte](ref T) (row, col int, ok bool) {
	i := 0
	for i < len(ref) && i < 3 && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(ref) {
		return 0, 0, false
	}
	n, ok := digits(ref[i:])
	if !ok || n < 1 || n > maxRows || col > maxColumns {
		return 0, 0, false
	}
	return int(n) - 1, col - 1, true
}
