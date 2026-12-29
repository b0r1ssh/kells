package xlsx

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The keys of what a workbook keeps of the table styles of its styles.xml.
const (
	dxfsKey          = "dxfs"         // the formats they take by their place, as conditional formats do
	dxfCountKey      = "dxfs@"        // how many these are
	tableStylesAttrs = "tableStyles@" // the styles of new tables
	pivotStylesKey   = "pivotStyles"  // the definitions of those of pivot tables alone
	tableStyleKey    = "tableStyle/"  // before the name of another one, in lower case: its definition
)

// newTableStyles are the attributes of the tableStyles Excel writes.
const newTableStyles = ` defaultTableStyle="TableStyleMedium2" defaultPivotStyle="PivotStyleLight16"`

// styleElements are the types of the elements of a table style that format the
// parts of tables, in the order Excel writes them.
var styleElements = [...]struct {
	name string
	part model.TablePart
}{
	{"wholeTable", model.WholeTable}, {"headerRow", model.HeaderRow}, {"totalRow", model.TotalRow},
	{"firstColumn", model.FirstColumn}, {"lastColumn", model.LastColumn},
	{"firstRowStripe", model.OddRows}, {"secondRowStripe", model.EvenRows},
	{"firstColumnStripe", model.OddColumns}, {"secondColumnStripe", model.EvenColumns},
	{"firstHeaderCell", model.TopLeftCell}, {"lastHeaderCell", model.TopRightCell},
	{"firstTotalCell", model.BottomLeftCell}, {"lastTotalCell", model.BottomRightCell},
}

// dxfLines are the lines of a part of a table in the order of borderSides.
var dxfLines = [len(borderSides)]int{model.LeftLine, model.RightLine, model.TopLine, model.BottomLine, model.ColumnLine, model.RowLine}

// keepTableStyles keeps the tableStyles se, x being in it, and returns the
// names of the styles of tables it defines, the first of those alike.
func (r *reader) keepTableStyles(x *xmlx.Reader, se xml.StartElement) ([]string, error) {
	r.styles.Attrs(se, tableStylesAttrs, map[string]bool{"defaultTableStyle": true, "defaultPivotStyle": true})
	var names []string
	err := x.Children(func(se xml.StartElement) error {
		if se.Name != name("tableStyle") {
			return nil
		}
		n, _ := xmlx.Attr(se, "", "name")
		key := tableStyleKey + strings.ToLower(n)
		if v := attr(se, "table"); v != "" && !on(v) || len(names) == model.MaxSheetStyles {
			key = pivotStylesKey
		} else if n == "" || r.styles.M[key] != nil {
			return nil
		} else {
			names = append(names, n)
		}
		return r.styles.Raw(x, key)
	})
	return names, err
}

// tableStyles returns the table styles called names that a styles.xml, of
// which kept gives what it keeps, defines.
func (cs *colors) tableStyles(names []string, kept func(key string) []byte) model.TableStyles {
	if len(names) == 0 {
		return nil
	}
	var styles model.TableStyles
	formats := cs.dxfs(kept)
	for _, n := range names {
		if s := cs.tableStyle(n, kept, formats); s != nil {
			styles = append(styles, s)
		}
	}
	return styles
}

// tableStyle returns the table style called name that the same styles.xml, of
// the dxfs formats, defines, nil when it defines none.
func (cs *colors) tableStyle(n string, kept func(key string) []byte, formats []model.PartFormat) *model.TableStyle {
	definition := kept(tableStyleKey + strings.ToLower(n))
	if definition == nil {
		return nil
	}
	s := &model.TableStyle{Name: n}
	readKept(kept, definition, func(x *xmlx.Reader, _ xml.StartElement) error {
		return x.Children(func(se xml.StartElement) error {
			for _, e := range styleElements {
				if se.Name != name("tableStyleElement") || attr(se, "type") != e.name {
					continue
				}
				f := &s.Parts[e.part]
				if i, ok := parseInt(attr(se, "dxfId")); ok && i >= 0 && i < len(formats) {
					*f = formats[i]
				}
				if size, ok := parseInt(attr(se, "size")); ok && size > 1 {
					f.Band = min(size, model.MaxSheetBand)
				}
			}
			return nil
		})
	})
	return s
}

// dxfs returns the formats of the dxfs of a styles.xml, of which kept gives
// what it keeps: what they set that a table style may give the part of a table.
func (cs *colors) dxfs(kept func(key string) []byte) []model.PartFormat {
	var formats []model.PartFormat
	readKept(kept, kept(dxfsKey), func(x *xmlx.Reader, _ xml.StartElement) error {
		var f model.PartFormat
		err := x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case name("font"):
				run, err := cs.readFont(x)
				f.Run = run.Accent()
				return err
			case name("fill"):
				fill, err := cs.readFill(x, true)
				f.Fill = model.FillOf(fill)
				return err
			case name("border"):
				sides, err := cs.readBorders(x)
				for i, line := range dxfLines {
					f.Lines[line] = sides[i]
				}
				return err
			}
			return nil
		})
		formats = append(formats, f)
		return err
	})
	return formats
}

// readKept calls fn in each of elements, which a styles.xml keeps, one after
// the other: kept gives what it keeps by key. They were read once already,
// without an error.
func readKept(kept func(key string) []byte, elements []byte, fn func(x *xmlx.Reader, se xml.StartElement) error) {
	if len(elements) == 0 {
		return
	}
	root := `<styleSheet xmlns="` + nsMain + `" xmlns:r="` + opc.NSRelationship + `"` + string(kept(opc.NamespacesKey)) + `>`
	x := xmlx.NewReader(io.MultiReader(strings.NewReader(root), bytes.NewReader(elements), strings.NewReader(`</styleSheet>`)))
	if _, err := x.Root(); err == nil {
		_ = x.Children(func(se xml.StartElement) error { return fn(x, se) })
	}
}

// tableDefinition is the definition of a table style: the parts of tables it
// formats.
type tableDefinition struct {
	name  string
	parts []partDefinition
}

// partDefinition is what a definition says of a part: its type, the rows or the
// columns of its bands, and the place of its format among the dxfs, -1 for none.
type partDefinition struct {
	name      string
	band, dxf int
}

func (d *tableDefinition) write(x *xmlx.Writer) {
	x.Start("tableStyle")
	x.Attr("name", escape(d.name, true))
	x.Attr("pivot", "0")
	x.AttrInt("count", int64(len(d.parts)))
	for _, p := range d.parts {
		x.Start("tableStyleElement")
		x.Attr("type", p.name)
		if p.band > 1 {
			x.AttrInt("size", int64(p.band))
		}
		if p.dxf >= 0 {
			x.AttrInt("dxfId", int64(p.dxf))
		}
		x.End()
	}
	x.End()
}

// writeTableStyles writes the dxfs and the tableStyles of the workbook: those
// its file keeps, but the definitions of the table styles that changed since.
// These, as those added, take dxfs of their own, after the others. The styles of
// Excel need no definition.
func (t *styleTable) writeTableStyles(x *xmlx.Writer) {
	kept := func(key string) []byte { return t.kept[stylesPrefix+key] }
	cs := colors{theme: t.theme}
	cs.readPalette(kept("colors"))
	var names []string // of those the file defines
	for _, s := range t.book.TableStyles {
		if kept(tableStyleKey+strings.ToLower(s.Name)) != nil {
			names = append(names, s.Name)
		}
	}
	olds, index := cs.tableStyles(names, kept).Index(), t.book.TableStyles.Index()
	first, _ := parseInt(string(kept(dxfCountKey)))
	var formats []model.PartFormat // the dxfs from the first one after those kept
	var definitions []tableDefinition
	var raw []byte // the definitions kept
	count := 0
	for _, s := range t.book.TableStyles {
		old, ready := olds.Style(s.Name), model.ExcelTableStyle(s.Name, &t.theme)
		if old == nil && ready != nil && *ready == *s {
			continue
		}
		count++
		if old != nil && *old == *s {
			raw = append(raw, kept(tableStyleKey+strings.ToLower(s.Name))...)
			continue
		}
		d := tableDefinition{name: s.Name}
		for _, e := range styleElements {
			f := index.Parts(s)[e.part]
			p := partDefinition{e.name, f.Band, -1}
			f.Band, f.Paragraph, f.Run = 0, model.ParagraphFormat{}, f.Run.Accent()
			if f != (model.PartFormat{}) {
				p.dxf, formats = first+len(formats), append(formats, f)
			}
			if p.band > 1 || p.dxf >= 0 {
				d.parts = append(d.parts, p)
			}
		}
		definitions = append(definitions, d)
	}
	pivots := kept(pivotStylesKey)
	readKept(kept, pivots, func(*xmlx.Reader, xml.StartElement) error {
		count++
		return nil
	})

	if n := first + len(formats); n > 0 {
		x.Start("dxfs")
		x.AttrInt("count", int64(n))
		x.Raw(string(kept(dxfsKey)))
		for i := range formats {
			writeDxf(x, &formats[i])
		}
		x.End()
	}
	attrs := string(kept(tableStylesAttrs))
	if attrs == "" && count > 0 {
		attrs = newTableStyles
	}
	if attrs != "" {
		x.Start("tableStyles")
		x.AttrInt("count", int64(count))
		x.RawAttrs(attrs)
		x.Raw(string(raw))
		for i := range definitions {
			definitions[i].write(x)
		}
		x.Raw(string(pivots))
		x.End()
	}
}

// writeDxf writes f, the format of a part of a table.
func writeDxf(x *xmlx.Writer, f *model.PartFormat) {
	x.Start("dxf")
	if f.Run != (model.RunFormat{}) {
		writeFont(x, f.Run)
	}
	if f.Fill.Set {
		x.Start("fill")
		x.Start("patternFill")
		if f.Fill.Value.Filled {
			x.Attr("patternType", "solid")
			c := argb(f.Fill.Value.Color)
			x.Raw(`<fgColor rgb="` + c + `"/><bgColor rgb="` + c + `"/>`)
		} else {
			x.Attr("patternType", "none")
		}
		x.End()
		x.End()
	}
	if f.Lines != ([model.PartLines]model.Opt[model.Border]{}) {
		x.Start("border")
		for i, side := range borderSides {
			if line := f.Lines[dxfLines[i]]; line.Set {
				writeSide(x, side, line.Value)
			}
		}
		x.End()
	}
	x.End()
}
