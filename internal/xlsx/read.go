package xlsx

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// The most rows and columns a sheet holds, those of Excel.
const (
	maxRows    = model.MaxRows
	maxColumns = model.MaxColumns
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
	// drawingRels are the relationships of the drawing read, by ID, and
	// conns joins its connectors to their shapes.
	drawingRels map[string]opc.Rel
	conns       dml.Connections
	// strings are the shared strings; xfs the cell formats of styles.xml,
	// by their index, with the colors they use.
	strings []string
	xfs     []xfInfo
	colors  colors
	theme   *dml.Theme // the colors and fonts shapes take
	// keeper gathers the parts the workbook keeps, nil for none; pivots is
	// set when it keeps the caches of pivot tables, and styles gathers the
	// elements of styles.xml kept.
	keeper  *opc.Keeper
	pivots  bool
	styles  *opc.Fragments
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

// Read reads the workbook of the package of src, an xlsx file: its
// properties, its date system, its sheets in order with their cells, and
// the sheet shown first.
func (Codec) Read(src *codec.Source) (*model.Workbook, error) {
	zr := src.Zip
	main, _, err := opc.MainPart(zr)
	if err != nil {
		return nil, err
	}
	rels, err := opc.ReadRels(zr, main)
	if err != nil {
		return nil, err
	}
	r := &reader{zr: zr, wb: &model.Workbook{Calculated: true}, shared: maxShared, columns: maxColumnsOfBook}
	// Properties damaged do not keep the workbook from being read, as
	// office suites open it.
	if m, err := opc.ReadProperties(zr); err == nil {
		r.wb.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	var refs []sheetRef
	var book *opc.Fragments
	err = opc.ReadRaw(zr, main, func(x *xmlx.Reader, root xml.StartElement) error {
		if err := xmlx.CheckRoot(root, name("workbook")); err != nil {
			return err
		}
		book = opc.NewFragments(root, ownNamespaces)
		return x.Children(func(se xml.StartElement) error {
			if se.Name.Space == nsMain && keptOfBook[se.Name.Local] {
				if h := fileSharingHash(se); h != nil && se.Name.Local == "fileSharing" {
					r.wb.ModifyPassword = []model.PasswordHash{*h}
				}
				return book.Raw(x, se.Name.Local)
			}
			switch se.Name {
			case name("definedNames"):
				return r.readNames(x)
			case name("calcPr"):
				book.Attrs(se, calcPrKey, calcAttrs)
				r.wb.Calculation = readCalculation(se)
				// Programs that do not compute formulas ask Excel to, and may
				// state 0 for each.
				r.wb.Calculated = !on(attr(se, "fullCalcOnLoad")) && attr(se, "calcCompleted") != "0"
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
	if book.OK {
		if r.keeper = opc.NewKeeper(zr, formatName, main, rewrittenType); r.keeper != nil {
			book.Settle(r.keeper.Add(main, rels, func(t string) bool { return !rewrittenRel(t) }), printerSetup)
			r.pivots = book.M["pivotCaches"] != nil
		}
	}
	byID := map[string]opc.Rel{}
	parts := map[string]string{} // the target of each kind of part, the first
	for _, rel := range rels {
		byID[rel.ID] = rel
		target := opc.Resolve(main, rel.Target)
		if _, ok := parts[rel.Type]; !ok && !rel.External && zr.File(target) != nil {
			parts[rel.Type] = target
		}
	}
	r.readTheme(parts[opc.RelTheme]) // the styles name its colors
	r.readPalette(parts[opc.RelStyles])
	for _, p := range []struct {
		rel  string
		read func(x *xmlx.Reader, root xml.StartElement) error
	}{
		{opc.RelStyles, r.readStyles}, {relSharedStrings, r.readSharedStrings},
	} {
		if target, ok := parts[p.rel]; ok {
			if err := opc.ReadRaw(zr, target, p.read); err != nil {
				return nil, err
			}
		}
	}
	active := r.wb.Active
	r.wb.Active = 0
	sheets := make([]*model.Sheet, len(refs)) // nil for one not read
	for i, ref := range refs {
		rel, ok := byID[ref.rel]
		if ref.rel == "" || ok && rel.Type != relWorksheet {
			// A sheet of a chart, a dialog, macros or, of no relationship,
			// Visual Basic, which kells does not read.
			continue
		}
		target := opc.Resolve(main, rel.Target)
		if !ok || rel.External || zr.File(target) == nil {
			return nil, fmt.Errorf("%w: the sheet %q is missing", errs.ErrCorrupt, ref.name)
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
	formula.SettleTables(r.wb)
	if r.keeper != nil {
		r.wb.Original = r.keeper.Original()
		r.wb.Original.Fragments = book.M
		if len(r.numFmts) > 0 {
			book.M[numFmtsKey] = numFmtsFragment(r.numFmts)
		}
		if r.styles != nil {
			for key, data := range r.styles.M {
				book.M[stylesPrefix+key] = data
			}
		}
	}
	return r.wb, nil
}

// on reports whether the boolean attribute value v is true.
func on(v string) bool { return v == "1" || v == "true" || v == "on" }

// readCalculation returns how calcPr, se, says that formulas are computed.
func readCalculation(se xml.StartElement) model.Calculation {
	c := model.Calculation{Iterate: on(attr(se, "iterate"))}
	if n, err := strconv.Atoi(attr(se, "iterateCount")); err == nil && n > 0 {
		c.MaxIterations = model.Some(n)
	}
	if v, err := strconv.ParseFloat(attr(se, "iterateDelta"), 64); err == nil && v >= 0 && !math.IsInf(v, 1) {
		c.MaxChange = model.Some(v)
	}
	full, ok := xmlx.Attr(se, "", "fullPrecision")
	c.AsDisplayed = ok && !on(full)
	return c
}

// readSharedStrings reads sharedStrings.xml: the text of each item, that
// of its runs of rich text, their phonetic reading left out.
func (r *reader) readSharedStrings(x *xmlx.Reader, root xml.StartElement) error {
	if err := xmlx.CheckRoot(root, name("sst")); err != nil {
		return err
	}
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
			b.WriteString(unescape(t))
			return err
		case name("r"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name("t") {
					t, err := x.Text()
					b.WriteString(unescape(t))
					return err
				}
				return nil
			})
		}
		return nil
	})
	return b.String(), err
}

// readSheet reads the worksheet part called part into sh: the color of its
// tab, its panes, its columns, its merged cells, its cells, row by row, their
// hyperlinks, and its tables.
func (r *reader) readSheet(part string, sh *model.Sheet) error {
	rels, err := opc.ReadRels(r.zr, part)
	if err != nil {
		return err
	}
	links := map[string]string{}
	for _, rel := range rels {
		if rel.Type == opc.RelHyperlink {
			links[rel.ID] = rel.Target
		}
	}
	sr := &sheetReader{reader: r, sh: sh}
	var tables []string // the IDs of their relationships
	err = opc.ReadRaw(r.zr, part, func(x *xmlx.Reader, root xml.StartElement) error {
		if err := xmlx.CheckRoot(root, name("worksheet")); err != nil {
			return err
		}
		sr.kept = opc.NewFragments(root, ownNamespaces)
		return x.Children(func(se xml.StartElement) error {
			if se.Name == name("sheetFormatPr") {
				sr.readDefaults(se)
			}
			if se.Name.Space == nsMain && keptOfSheet[se.Name.Local] {
				return sr.kept.Raw(x, se.Name.Local)
			}
			switch se.Name {
			case xml.Name{Space: xmlx.NSCompatibility, Local: "AlternateContent"}:
				return keepAlternate(sr.kept, x)
			case name("sheetPr"):
				sr.kept.Attrs(se, sheetPrAttrs, nil)
				return sr.readProperties(x)
			case name("sheetViews"):
				return sr.readView(x)
			case name("cols"):
				return sr.readColumns(x)
			case name("mergeCells"):
				return sr.readMerges(x)
			case name("sheetData"):
				return sr.readRows(x)
			case name("tableParts"):
				return x.Children(func(se xml.StartElement) error {
					id, _ := xmlx.Attr(se, opc.NSRelationship, "id")
					tables = append(tables, id)
					return nil
				})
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
	if err != nil {
		return err
	}
	sh.Settle()
	for _, rel := range rels {
		if rel.Type != relDrawing || rel.External {
			continue
		}
		if p := opc.Resolve(part, rel.Target); r.zr.File(p) != nil {
			modeled, err := sr.readDrawing(p)
			if err != nil {
				return err
			}
			if len(modeled) > 0 && sr.kept.OK {
				sr.kept.M[modeledKey] = []byte(strings.Trim(fmt.Sprint(modeled), "[]"))
			}
		}
		break
	}
	sh.SettleSizes(sr.width, &r.columns)
	r.keepSheet(sh, part, rels, sr.kept)
	return r.readTables(sh, part, rels, tables)
}

// readRows reads sheetData: its rows and their cells, in order. A row or
// a cell without a reference follows the one before it.
func (r *sheetReader) readRows(x *xmlx.Reader) error {
	row := -1
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name("row") {
			return nil
		}
		if v, ok := parseInt(attr(se, "r")); ok && v > row+1 && v <= maxRows {
			row = v - 1
		} else {
			row++
		}
		if row >= maxRows {
			return nil
		}
		r.readRowLayout(se, row)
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
			cell, err := r.readCell(x, se, row, col)
			if err == nil && (cell.Type != model.NoValue || cell.Format != r.sh.FormatAt(row, col)) {
				r.sh.SetCell(row, cell)
			}
			return err
		})
	})
}

// readCell reads c, se, the cell at row and col: its value, of its type,
// or its formula with the value it had when saved, and its format.
func (r *sheetReader) readCell(x *xmlx.Reader, se xml.StartElement, row, col int) (model.Cell, error) {
	style, _ := parseInt(attr(se, "s"))
	c, f, err := r.readValue(x, se, col, style)
	if f != nil {
		r.setFormula(&c, *f, row)
	}
	c.Format = r.format(style, &c)
	return c, err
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

// readValue reads the value of c, se, the cell of column col of the XF
// style, and its formula, nil for none.
func (r *reader) readValue(x *xmlx.Reader, se xml.StartElement, col, style int) (model.Cell, *cellFormula, error) {
	c := model.Cell{Col: col}
	var f *cellFormula
	typ := attr(se, "t")
	var value string
	hasValue := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("f"):
			t, err := x.Text()
			f = &cellFormula{text: t, typ: attr(se, "t"), index: attr(se, "si"), ref: attr(se, "ref")}
			return err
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
		return c, f, err
	}
	switch typ {
	case "s":
		if len(r.strings) == 0 {
			return c, f, fmt.Errorf("%w: the shared strings are missing", errs.ErrCorrupt)
		}
		if i, ok := parseInt(value); ok && i >= 0 && i < len(r.strings) {
			c.Type, c.Text = model.TextCell, r.strings[i]
		}
	case "inlineStr", "e":
		c.Type, c.Text = model.TextCell, value
	case "str":
		c.Type, c.Text = model.TextCell, unescape(value)
	case "b":
		c.Type, c.Bool = model.BoolCell, strings.TrimSpace(value) == "1"
	case "d":
		if t, ok := xmlx.ParseDate(strings.TrimSpace(value)); ok {
			c.Type, c.Time = model.DateCell, t
		}
	default:
		v, ok := parseFloat(value)
		if !ok {
			return c, f, nil // a value that is no number: no value
		}
		c.Type, c.Number = model.NumberCell, v
		if style >= 0 && style < len(r.xfs) && numfmt.IsDate(r.xfs[style].format.NumFmt) {
			if t, ok := numfmt.Time(v, r.wb.Date1904); ok {
				c.Type, c.Number, c.Time = model.DateCell, 0, t
			}
		}
	}
	return c, f, nil
}

// parseInt returns the integer of v, and whether it is one: none for an
// empty v, an attribute the element leaves out, which strconv would make
// an error of.
func parseInt(v string) (int, bool) {
	if v == "" {
		return 0, false
	}
	i, err := strconv.Atoi(strings.TrimSpace(v))
	return i, err == nil
}

// parseFloat returns the number of v, and whether it is one, NaN and the
// infinite ones, which no cell holds, being none.
func parseFloat(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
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

// fileSharingHash returns the hash of the password asked before the
// workbook is changed that the fileSharing element se gives, nil for none.
func fileSharingHash(se xml.StartElement) *model.PasswordHash {
	return opc.PasswordHash(attr(se, "algorithmName"), attr(se, "hashValue"), attr(se, "saltValue"), attr(se, "spinCount"))
}
