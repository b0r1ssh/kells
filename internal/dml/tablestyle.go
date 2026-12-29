package dml

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// newTableStyle is the ID of the style PowerPoint gives new tables, Medium
// Style 2 - Accent 1.
const newTableStyle = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"

// The most definitions of table styles read, and the largest of them.
const (
	maxTableStyles    = 1000
	maxTableStyleSize = 64 << 10
)

// TableStyles are definitions of table styles, as the part
// ppt/tableStyles.xml of a presentation holds them.
type TableStyles struct {
	Styles []*TableStyle
	// New is the ID of the style of new tables, "" for that of PowerPoint.
	New string
	// namespaces are the declarations of the root of the part.
	namespaces string
	ids, names map[string]*TableStyle // by ID in upper case, by name in lower case
}

// TableStyle is the definition of a table style.
type TableStyle struct {
	ID   string // a GUID, by which tables name the style
	Name string // that of no other of its file
	// xml is its element, a:tblStyle, which uses the namespaces declared by
	// namespaces.
	xml, namespaces string
	indexes         map[*Theme]model.TableIndex
	first           *Theme // see First
}

// builtinData is a part ppt/tableStyles.xml, compressed, of the table styles
// PowerPoint has itself, which the tables of a file may take without a
// definition in it.
//
//go:embed tableStyles.xml.gz
var builtinData []byte

// builtinTableStyles returns the table styles of PowerPoint, which the
// package embeds and cannot do without: it panics on data the build broke.
var builtinTableStyles = sync.OnceValue(func() *TableStyles {
	zr, err := gzip.NewReader(bytes.NewReader(builtinData))
	if err != nil {
		panic("dml: " + err.Error())
	}
	x := xmlx.NewRawReader(zr)
	root, err := x.Root()
	if err != nil {
		panic("dml: " + err.Error())
	}
	ts, read, err := readTableStyles(x, root)
	if err != nil {
		panic("dml: " + err.Error())
	}
	for _, d := range read {
		ts.add(d)
	}
	return ts
})

// ReadTableStyles reads the a:tblStyleLst root, x being in it. x is of
// NewRawReader. The styles of PowerPoint get their English names, whatever
// the language of the one that wrote the file.
func ReadTableStyles(x *xmlx.Reader, root xml.StartElement) (*TableStyles, error) {
	ts, read, err := readTableStyles(x, root)
	for _, d := range read {
		if b := builtinTableStyles().ids[d.ID]; b != nil {
			d.Name = b.Name
			ts.add(d)
		}
	}
	for _, d := range read { // the others, under the names left
		ts.add(d)
	}
	return ts, err
}

// readTableStyles reads the definitions of root, their names as they are, for
// ts to add them.
func readTableStyles(x *xmlx.Reader, root xml.StartElement) (ts *TableStyles, read []*TableStyle, err error) {
	namespaces, ok := xmlx.Declarations(root, map[string]string{"a": opc.NSDrawing})
	if !ok {
		return &TableStyles{}, nil, nil
	}
	err = x.Children(func(se xml.StartElement) error {
		if se.Name != an("tblStyle") || len(read) == maxTableStyles {
			return nil
		}
		raw, ok, err := x.Raw()
		if ok && len(raw) <= maxTableStyleSize {
			read = append(read, &TableStyle{ID: strings.ToUpper(attr(se, "styleId")), Name: attr(se, "styleName"), xml: string(raw), namespaces: namespaces})
		}
		return err
	})
	return &TableStyles{New: attr(root, "def"), namespaces: namespaces}, read, err
}

// add adds d to ts, unless it has one of its ID, under a name none has.
func (ts *TableStyles) add(d *TableStyle) {
	if d.ID == "" || ts.ids[d.ID] != nil {
		return
	}
	if ts.ids == nil {
		ts.ids, ts.names = map[string]*TableStyle{}, map[string]*TableStyle{}
	}
	name := cmp.Or(d.Name, "Table Style")
	d.Name = name
	for n := 2; ts.Named(d.Name) != nil; n++ {
		d.Name = name + " (" + strconv.Itoa(n) + ")"
	}
	ts.ids[d.ID], ts.names[strings.ToLower(d.Name)] = d, d
	ts.Styles = append(ts.Styles, d)
}

// Named returns the definition of the style called name, whatever the case,
// nil for none.
func (ts *TableStyles) Named(name string) *TableStyle { return ts.names[strings.ToLower(name)] }

// Find returns the definition of ID id, that of PowerPoint, which it adds to
// ts, when ts has none, and nil when neither has one.
func (ts *TableStyles) Find(id string) *TableStyle {
	id = strings.ToUpper(id)
	if d := ts.ids[id]; d != nil {
		return d
	}
	b := builtinTableStyles().ids[id]
	if b == nil {
		return nil
	}
	d := b.copy()
	ts.add(d)
	return d
}

// copy returns d, of PowerPoint, for a file.
func (d *TableStyle) copy() *TableStyle {
	return &TableStyle{ID: d.ID, Name: d.Name, xml: d.xml, namespaces: d.namespaces}
}

// Define returns the definitions of styles, the table styles of a
// presentation of theme file, for the part its writer writes in place of that
// of ts. A style keeps its definition of ts, or takes that of PowerPoint of its
// name, as long as it shows as styles has it with one of the themes of the
// slides that use it, which themes gives by its name; the others get one of
// their own, whose colors are linked to the theme when it is right for all
// these slides. New tables take the style of PowerPoint when styles has theirs
// no more.
func (ts *TableStyles) Define(styles model.TableStyles, file *model.Theme, themes func(name string) []*Theme) *TableStyles {
	out := &TableStyles{New: cmp.Or(ts.New, newTableStyle), namespaces: ts.namespaces}
	index := styles.Index()
	for _, s := range styles {
		id := tableStyleID(s.Name)
		d := ts.Named(s.Name)
		if b := builtinTableStyles().Named(s.Name); d == nil && b != nil {
			d = b.copy()
		} else if d != nil && builtinTableStyles().ids[d.ID] == nil {
			id = d.ID
		}
		if using := themes(s.Name); d == nil || !d.shows(s, file, using) {
			d = defineTableStyle(id, s, index, file, using)
		}
		out.add(d)
	}
	if id := strings.ToUpper(out.New); id != newTableStyle && out.ids[id] == nil && builtinTableStyles().ids[id] == nil {
		out.New = newTableStyle
	}
	return out
}

// shows reports whether d shows as s, a style of a file of theme file, with one
// of themes.
func (d *TableStyle) shows(s *model.TableStyle, file *model.Theme, themes []*Theme) bool {
	for _, t := range themes {
		if *file.OwnStyle(d.Style(t), &t.own) == *s {
			return true
		}
	}
	return false
}

// tableStyleID returns an ID for the definition of the style called name.
func tableStyleID(name string) string {
	b := sha256.Sum256([]byte("kells table style " + strings.ToLower(name)))
	b[6], b[8] = b[6]&0x0F|0x80, b[8]&0x3F|0x80 // a UUID of version 8, made as one likes
	return fmt.Sprintf("{%X-%X-%X-%X-%X}", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Write writes the part ppt/tableStyles.xml of ts.
func (ts *TableStyles) Write(x *xmlx.Writer) {
	x.Start("a:tblStyleLst")
	x.Attr("xmlns:a", opc.NSDrawing)
	x.RawAttrs(ts.namespaces)
	x.Attr("def", ts.New)
	for _, d := range ts.Styles {
		x.Raw(d.xml)
	}
	x.End()
}

// tableParts are the elements of the parts of a table style, in the order of
// the schema.
var tableParts = [...]struct {
	name string
	part model.TablePart
}{
	{"wholeTbl", model.WholeTable},
	{"band1H", model.OddRows}, {"band2H", model.EvenRows}, {"band1V", model.OddColumns}, {"band2V", model.EvenColumns},
	{"lastCol", model.LastColumn}, {"firstCol", model.FirstColumn}, {"lastRow", model.TotalRow},
	{"seCell", model.BottomRightCell}, {"swCell", model.BottomLeftCell},
	{"firstRow", model.HeaderRow}, {"neCell", model.TopRightCell}, {"nwCell", model.TopLeftCell},
}

// tableLines are the elements of the lines of a part, in the same order.
var tableLines = [...]struct {
	name string
	line int
}{
	{"left", model.LeftLine}, {"right", model.RightLine}, {"top", model.TopLine}, {"bottom", model.BottomLine},
	{"insideH", model.RowLine}, {"insideV", model.ColumnLine},
}

// Style returns the style d defines, as the theme t shows it.
func (d *TableStyle) Style(t *Theme) *model.TableStyle { return d.Index(t).Style(d.Name) }

// Index returns the index of the style of d alone, as the theme t shows it.
func (d *TableStyle) Index(t *Theme) model.TableIndex {
	index, ok := d.indexes[t]
	if !ok {
		if d.indexes == nil {
			d.indexes = map[*Theme]model.TableIndex{}
		}
		index = model.TableStyles{t.tableStyle(d)}.SlideIndex()
		d.indexes[t] = index
	}
	return index
}

// First returns the theme of the first slide that uses d, that of the one
// asked for, t, when none did before. A presentation has the style as that
// theme shows it.
func (d *TableStyle) First(t *Theme) *Theme {
	if d.first == nil {
		d.first = t
	}
	return d.first
}

// Shown returns the styles of ts as the presentation, of theme t, has them:
// those no slide uses as t shows them.
func (ts *TableStyles) Shown(t *Theme) model.TableStyles {
	if len(ts.Styles) == 0 {
		return nil
	}
	styles := make(model.TableStyles, len(ts.Styles))
	for i, d := range ts.Styles {
		first := d.First(t)
		styles[i] = t.own.OwnStyle(d.Style(first), &first.own)
	}
	return styles
}

// UnsetLine is the line PowerPoint draws at the sides of cells that neither
// they nor the whole table of their style set.
var UnsetLine = model.Border{Style: model.BorderThin}

// tableStyle reads the definition d. The background of the table shows where
// its cells have no fill, and through those of some transparency.
func (t *Theme) tableStyle(d *TableStyle) *model.TableStyle {
	s := &model.TableStyle{Name: d.Name}
	for part := model.FirstColumn; part <= model.TotalRow; part++ {
		s.Undefined[part] = true
	}
	whole := &s.Parts[model.WholeTable]
	for i := range whole.Lines {
		whole.Lines[i] = model.Some(UnsetLine)
	}
	var background model.CellFill
	x := xmlx.NewReader(strings.NewReader(`<a:tblStyleLst xmlns:a="` + opc.NSDrawing + `"` + d.namespaces + `>` + d.xml + `</a:tblStyleLst>`))
	if _, err := x.Root(); err != nil {
		return s
	}
	// The definition was read once already, without an error.
	_ = x.Children(func(xml.StartElement) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name == an("tblBg") {
				return x.Children(func(se xml.StartElement) error {
					if f := t.readTableFill(x, se); f.Set {
						background = f.Value
					}
					return nil
				})
			}
			for _, p := range tableParts {
				if se.Name == an(p.name) {
					s.Undefined[p.part] = false
					return t.readTablePart(x, &s.Parts[p.part])
				}
			}
			return nil
		})
	})
	for i, l := range whole.Lines {
		whole.Lines[i] = l.Value.Opt() // under the other parts, no line is as none set
	}
	if background.Filled {
		for i := range s.Parts {
			if f := &s.Parts[i].Fill; f.Set || model.TablePart(i) == model.WholeTable {
				*f = model.Some(f.Value.Over(background))
			}
		}
	}
	return s
}

// readTablePart reads the part of a table style x is in into f: the format
// of its text, its lines and its fill.
func (t *Theme) readTablePart(x *xmlx.Reader, f *model.PartFormat) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("tcTxStyle"):
			return t.readTableText(x, se, &f.Run)
		case an("tcStyle"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("tcBdr") {
					if fill := t.readTableFill(x, se); fill.Set {
						f.Fill = fill
					}
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					for _, l := range tableLines {
						if se.Name == an(l.name) {
							return t.readTableLine(x, &f.Lines[l.line])
						}
					}
					return nil
				})
			})
		}
		return nil
	})
}

// readTableText reads the a:tcTxStyle se into f. The body font of the theme,
// which text has without it, is none.
func (t *Theme) readTableText(x *xmlx.Reader, se xml.StartElement, f *model.RunFormat) error {
	for _, a := range []struct {
		name string
		on   *model.Opt[bool]
	}{{"b", &f.Bold}, {"i", &f.Italic}} {
		if v := attr(se, a.name); v == "on" || v == "off" {
			*a.on = model.Some(v == "on")
		}
	}
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("fontRef"):
			if attr(se, "idx") == "major" {
				f.Font, f.EastAsianFont, f.ComplexFont = model.HeadingFont.Name(), model.HeadingEastAsianFont.Name(), model.HeadingComplexFont.Name()
			}
			if c, ok := t.readSolid(x); ok {
				f.Color = model.Some(c.resolve(0))
			}
		case an("font"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case an("latin"):
					f.Font = attr(se, "typeface")
				case an("ea"):
					f.EastAsianFont = attr(se, "typeface")
				case an("cs"):
					f.ComplexFont = attr(se, "typeface")
				}
				return nil
			})
		default:
			if c, ok := t.Color(x, se); ok {
				f.Color = model.Some(c)
			}
		}
		return nil
	})
}

// readTableLine reads the a:ln, or the a:lnRef to a line of the theme, x is
// in, into b.
func (t *Theme) readTableLine(x *xmlx.Reader, b *model.Opt[model.Border]) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("ln"):
			*b = t.ReadBorder(x, se)
		case an("lnRef"):
			i := number(se, "idx")
			c, ok := t.readSolid(x)
			if i <= 0 || !ok {
				*b = model.Some(model.Border{})
				return nil
			}
			var width int64
			if i <= int64(len(t.lineWidths)) {
				width = t.lineWidths[i-1]
			}
			*b = model.Some(model.Border{Style: lineStyle(width), Color: c.resolve(0)})
		}
		return nil
	})
}

// readTableFill reads se, the a:fill of a table style or its a:fillRef to a
// fill of the theme; not set for another element.
func (t *Theme) readTableFill(x *xmlx.Reader, se xml.StartElement) (f model.Opt[model.CellFill]) {
	switch se.Name {
	case an("fill"):
		_ = x.Children(func(se xml.StartElement) error {
			if fill := t.ReadCellFill(x, se); fill.Set {
				f = fill
			}
			return nil
		})
	case an("fillRef"):
		i := number(se, "idx")
		c, _ := t.readSolid(x)
		f.Set = true
		if i != 0 && i != 1000 { // which are no fills
			f.Value = t.StyleFill(i, c.resolve(0)).OfCell()
		}
	}
	return f
}

// TableProperties are what a table has beside its columns and rows: the ID of
// its style, the parts of it the table shows, and the fill behind its cells.
type TableProperties struct {
	Style      string
	Look       model.TableLook
	Background model.CellFill
}

// ReadTableProperties reads the a:tblPr se, x being in it.
func (t *Theme) ReadTableProperties(x *xmlx.Reader, se xml.StartElement) (TableProperties, error) {
	shows := func(part string) bool { return on(attr(se, part)) }
	props := TableProperties{Look: model.TableLook{
		HeaderRow: shows("firstRow"), TotalRow: shows("lastRow"), FirstColumn: shows("firstCol"), LastColumn: shows("lastCol"),
		BandedRows: shows("bandRow"), BandedColumns: shows("bandCol"),
	}}
	err := x.Children(func(se xml.StartElement) error {
		if se.Name == an("tableStyleId") {
			id, err := x.Text()
			props.Style = strings.TrimSpace(id)
			return err
		}
		if f := t.ReadCellFill(x, se); f.Set {
			props.Background = f.Value
		}
		return nil
	})
	return props, err
}

// ReadCellFill reads se, the fill of a cell, none for a picture; not set for
// an element that is no fill.
func (t *Theme) ReadCellFill(x *xmlx.Reader, se xml.StartElement) model.Opt[model.CellFill] {
	var f model.Filling
	if known, _ := t.ReadFilling(x, se, &f, Pictures{}); !known {
		return model.Opt[model.CellFill]{}
	}
	return model.Some(f.OfCell())
}

// WriteCellFill writes the fill f of a cell.
func WriteCellFill(x *xmlx.Writer, f model.CellFill) {
	WriteFill(x, &model.Filling{HasFill: f.Filled, Fill: f.Color, FillTransparency: f.Transparency}, "")
}

// borderLines are the widths and the dashes of the border styles, those of
// Word for documents: a thin border of half a point.
var borderLines = [...]struct {
	width int64
	dash  string
}{
	model.BorderThin: {model.Point / 2, ""}, model.BorderMedium: {3 * model.Point / 2, ""}, model.BorderThick: {9 * model.Point / 4, ""},
	model.BorderDashed: {model.Point / 2, "dash"}, model.BorderDotted: {model.Point / 2, "sysDot"}, model.BorderDouble: {3 * model.Point / 2, ""},
}

// lineStyle returns the style of a border of a single line of width.
func lineStyle(width int64) model.BorderStyle {
	switch {
	case width <= model.Point:
		return model.BorderThin
	case width <= 2*model.Point:
		return model.BorderMedium
	}
	return model.BorderThick
}

// ReadBorder reads the line se of a table, a:lnL, a:ln or another: its style,
// from its width, compound and dashes, as WriteBorder writes them, and its
// color; none for a line of no fill. It is not set when se says nothing of
// its fill.
func (t *Theme) ReadBorder(x *xmlx.Reader, se xml.StartElement) model.Opt[model.Border] {
	style := lineStyle(number(se, "w"))
	if attr(se, "cmpd") == "dbl" {
		style = model.BorderDouble
	}
	var fill model.Opt[model.CellFill]
	_ = x.Children(func(se xml.StartElement) error {
		if f := t.ReadCellFill(x, se); f.Set {
			fill = f
			return nil
		}
		if se.Name == an("prstDash") && style != model.BorderDouble {
			switch attr(se, "val") {
			case "dot", "sysDot":
				style = model.BorderDotted
			case "solid":
			default:
				style = model.BorderDashed
			}
		}
		return nil
	})
	if !fill.Value.Filled {
		return model.Opt[model.Border]{Set: fill.Set}
	}
	return model.Some(model.Border{Style: style, Color: fill.Value.Color})
}

// WriteBorder writes the border b of a table as the element name.
func WriteBorder(x *xmlx.Writer, name string, b model.Border) {
	x.Start(name)
	if b.Style == model.NoBorder {
		x.Raw(`<a:noFill/>`)
		x.End()
		return
	}
	line := borderLines[b.Style]
	x.AttrInt("w", line.width)
	if b.Style == model.BorderDouble {
		x.Attr("cmpd", "dbl")
	}
	SolidFill(x, "a:solidFill", b.Color)
	if line.dash != "" {
		x.Start("a:prstDash")
		x.Attr("val", line.dash)
		x.End()
	}
	x.End()
}

// defineTableStyle returns a definition, of ID id, of s, a style of index, of a
// file of theme file, for slides of themes: of its text, the emphasis, the
// fonts and the color, all that definitions hold. The whole table says which
// lines it has not, for PowerPoint not to draw them, and the rows and the
// columns at the ends of the table are there, for it to tell them from the
// others, but those s lacks.
func defineTableStyle(id string, s *model.TableStyle, index model.TableIndex, file *model.Theme, themes []*Theme) *TableStyle {
	var b strings.Builder
	x := xmlx.NewWriter(&b)
	x.Start("a:tblStyle")
	x.Attr("styleId", id)
	x.Attr("styleName", s.Name)
	shown := &model.TableStyle{Parts: *index.Parts(s)}
	for _, t := range themes {
		shown = t.own.OwnStyle(shown, file)
	}
	for _, p := range tableParts {
		f := &shown.Parts[p.part]
		text := model.RunFormat{Bold: f.Run.Bold, Italic: f.Run.Italic, Color: f.Run.Color,
			Font: f.Run.Font, EastAsianFont: f.Run.EastAsianFont, ComplexFont: f.Run.ComplexFont}
		whole, end := p.part == model.WholeTable, p.part >= model.FirstColumn && p.part <= model.TotalRow && !index.Lacks(s, p.part)
		if !whole && !end && text == (model.RunFormat{}) && !f.Fill.Set && f.Lines == ([model.PartLines]model.Opt[model.Border]{}) {
			continue
		}
		x.Start("a:" + p.name)
		if text != (model.RunFormat{}) {
			writeTableText(x, text)
		}
		x.Start("a:tcStyle")
		x.Start("a:tcBdr")
		for _, l := range tableLines {
			if line := f.Lines[l.line]; line.Set || whole {
				x.Start("a:" + l.name)
				WriteBorder(x, "a:ln", line.Value)
				x.End()
			}
		}
		x.End()
		if f.Fill.Set {
			x.Start("a:fill")
			WriteCellFill(x, f.Fill.Value)
			x.End()
		}
		x.End()
		x.End()
	}
	x.End()
	_ = x.Flush() // a strings.Builder fails no write
	return &TableStyle{ID: id, Name: s.Name, xml: b.String()}
}

// writeTableText writes the a:tcTxStyle of f, in the body font of the theme
// unless it sets one.
func writeTableText(x *xmlx.Writer, f model.RunFormat) {
	x.Start("a:tcTxStyle")
	for _, a := range []struct {
		name string
		on   model.Opt[bool]
	}{{"b", f.Bold}, {"i", f.Italic}} {
		if a.on.Set {
			v := "off"
			if a.on.Value {
				v = "on"
			}
			x.Attr(a.name, v)
		}
	}
	if f.Font == "" && f.EastAsianFont == "" && f.ComplexFont == "" {
		x.Raw(`<a:fontRef idx="minor"/>`)
	} else {
		x.Start("a:font")
		for _, font := range [][2]string{{"a:latin", f.Font}, {"a:ea", f.EastAsianFont}, {"a:cs", f.ComplexFont}} {
			x.Start(font[0])
			x.Attr("typeface", font[1])
			x.End()
		}
		x.End()
	}
	if f.Color.Set {
		writeColor(x, f.Color.Value, 0)
	}
	x.End()
}
