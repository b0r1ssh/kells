package ods

import (
	"cmp"
	"encoding/xml"
	"slices"
	"sort"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// props is the formatting a style of cells sets: each property of f with
// whether the style sets it.
type props struct {
	f     model.CellFormat // its number format aside
	sides [4]bool          // the borders it sets: top, bottom, left, right
	data  string           // its data style

	// The fill and the alignments of its parent that the style takes away.
	noFill, noAlign, noVAlign bool
}

// sides returns the borders of f in the order of props.sides.
func sides(f *model.CellFormat) [4]*model.Border {
	return [4]*model.Border{&f.Top, &f.Bottom, &f.Left, &f.Right}
}

func over[T comparable](dst *model.Opt[T], src model.Opt[T]) {
	if src.Set {
		*dst = src
	}
}

// over returns the formatting of p over that of its parent.
func (p *props) over(parent props) props {
	out := parent
	f, o := &p.f, &out.f
	if f.Font != "" {
		o.Font = f.Font
	}
	over(&o.Size, f.Size)
	over(&o.Bold, f.Bold)
	over(&o.Italic, f.Italic)
	over(&o.Strike, f.Strike)
	over(&o.Underline, f.Underline)
	over(&o.Color, f.Color)
	if p.noFill {
		o.Fill = model.Opt[model.Color]{}
	}
	if p.noAlign {
		o.Align = model.Opt[model.Align]{}
	}
	if p.noVAlign {
		o.VAlign = model.Opt[model.VAlign]{}
	}
	over(&o.Fill, f.Fill)
	from, to := sides(f), sides(o)
	for i, set := range p.sides {
		if set {
			*to[i], out.sides[i] = *from[i], true
		}
	}
	over(&o.Align, f.Align)
	over(&o.VAlign, f.VAlign)
	over(&o.Wrap, f.Wrap)
	if p.data != "" {
		out.data = p.data
	}
	return out
}

// cellStyle is a style of the family table-cell: its parent and what it
// sets.
type cellStyle struct {
	parent string
	props  props
}

// styles are the styles of the cells of a file, automatic and common, and
// their data styles, which turn into the formats of the workbook.
type styles struct {
	fonts map[string]string // the family of each font face
	cells map[string]*cellStyle
	data  map[string]*node
	def   props // the default style of cells

	full    map[string]*props           // each style with what it inherits
	formats map[string]model.CellFormat // each style as a format
	ids     map[string]uint32           // the id of each in the workbook
}

// libreOffice is the font LibreOffice gives cells when a file states none,
// or no size.
var libreOffice = props{f: model.CellFormat{Font: "Liberation Sans", Size: model.Some[int64](10 * model.Point)}}

func newStyles() *styles {
	return &styles{
		def:   libreOffice,
		fonts: map[string]string{}, cells: map[string]*cellStyle{}, data: map[string]*node{},
		full: map[string]*props{}, formats: map[string]model.CellFormat{}, ids: map[string]uint32{},
	}
}

// readStyles reads styles.xml: its font faces, and its common styles, of
// cells and data.
func (r *reader) readStyles(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.styles.fonts)
		case name(odf.NSOffice, "styles"):
			return r.readStyleList(x)
		case name(odf.NSOffice, "automatic-styles"):
			// The styles of the headers, but for those of data, which
			// LibreOffice does not repeat in content.xml.
			return x.Children(func(se xml.StartElement) error {
				if isDataStyle(se) {
					return r.readDataStyle(x, se)
				}
				return nil
			})
		}
		return nil
	})
}

// isDataStyle reports whether se is a data style: the number format of
// cells.
func isDataStyle(se xml.StartElement) bool {
	return se.Name.Space == nsNumber && strings.HasSuffix(se.Name.Local, "-style")
}

func (r *reader) readDataStyle(x *xmlx.Reader, se xml.StartElement) error {
	n, err := readNode(x, se, 1)
	if err == nil {
		r.styles.data[attr(se, odf.NSStyle, "name")] = n
	}
	return err
}

// readStyleList reads the styles of an office:styles or an
// office:automatic-styles: those of cells, the default one included, of
// data, of tables, columns and rows, and of the drawings and their text.
func (r *reader) readStyleList(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch {
		case se.Name == name(odf.NSLoext, "theme"):
			return odf.ReadTheme(x, &r.theme)
		case isDataStyle(se):
			return r.readDataStyle(x, se)
		case se.Name == name(odf.NSStyle, "default-style") && attr(se, odf.NSStyle, "family") == "table-cell":
			p, err := r.readCellProps(x)
			// LibreOffice states there a wrapping that none of its cells has.
			p.f.Wrap = model.Opt[bool]{}
			r.styles.def = p.over(libreOffice)
			return err
		case se.Name == name(odf.NSStyle, "default-style") && attr(se, odf.NSStyle, "family") == "graphic":
			r.graphics.Default = &odf.GraphicStyle{}
			return odf.ReadGraphicStyle(x, r.styles.fonts, r.graphics.Default)
		case se.Name == name(odf.NSDraw, "stroke-dash"):
			r.graphics.AddDash(se)
			return nil
		case se.Name == name(odf.NSDraw, "gradient"):
			r.graphics.AddGradient(x, se)
			return nil
		case se.Name == name(odf.NSDraw, "opacity"):
			r.graphics.AddOpacity(x, se)
			return nil
		case se.Name == name(odf.NSDraw, "fill-image"):
			r.graphics.AddFillImage(se)
			return nil
		case se.Name != name(odf.NSStyle, "style"):
			return nil
		}
		n := attr(se, odf.NSStyle, "name")
		switch attr(se, odf.NSStyle, "family") {
		case "table", "table-column", "table-row":
			return r.looks.read(x, n)
		case "graphic":
			g := &odf.GraphicStyle{Parent: attr(se, odf.NSStyle, "parent-style-name")}
			r.graphics.Add(n, g)
			return odf.ReadGraphicStyle(x, r.styles.fonts, g)
		case "paragraph", "text":
			return r.text.Read(x, se, r.styles.fonts)
		case "table-cell":
			p, err := r.readCellProps(x)
			p.data = attr(se, odf.NSStyle, "data-style-name")
			r.styles.cells[n] = &cellStyle{parent: attr(se, odf.NSStyle, "parent-style-name"), props: p}
			return err
		}
		return nil
	})
}

var cellAligns = map[string]model.Align{
	"start": model.AlignLeft, "left": model.AlignLeft, "center": model.AlignCenter,
	"end": model.AlignRight, "right": model.AlignRight, "justify": model.AlignJustify,
}

var cellVAligns = map[string]model.VAlign{"top": model.VAlignTop, "middle": model.VAlignMiddle, "bottom": model.VAlignBottom}

// readCellProps reads the properties of a style of cells: those of the
// cells, of their paragraphs and of their text.
func (r *reader) readCellProps(x *xmlx.Reader) (props, error) {
	var p props
	byType := false // the alignment follows the type of the value
	var align model.Opt[model.Align]
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "table-cell-properties"):
			switch v := attr(se, odf.NSFO, "background-color"); v {
			case "":
			case "transparent":
				p.noFill = true
			default:
				if c, ok := odf.ParseColor(v); ok {
					p.f.Fill = model.Some(c)
				}
			}
			to := sides(&p.f)
			if b, ok := odf.ParseBorder(attr(se, odf.NSFO, "border")); ok {
				for i := range to {
					*to[i], p.sides[i] = b, true
				}
			}
			for i, side := range [...]string{"top", "bottom", "left", "right"} {
				if b, ok := odf.ParseBorder(attr(se, odf.NSFO, "border-"+side)); ok {
					*to[i], p.sides[i] = b, true
				}
			}
			switch attr(se, odf.NSFO, "wrap-option") {
			case "wrap":
				p.f.Wrap = model.Some(true)
			case "no-wrap":
				p.f.Wrap = model.Some(false)
			}
			switch v := attr(se, odf.NSStyle, "vertical-align"); v {
			case "automatic":
				p.noVAlign = true
			default:
				if v, ok := cellVAligns[v]; ok {
					p.f.VAlign = model.Some(v)
				}
			}
			byType = attr(se, odf.NSStyle, "text-align-source") == "value-type"
			return odf.ReadCellLinks(x, &p.f.Fill, [4]*model.Border{&p.f.Top, &p.f.Left, &p.f.Bottom, &p.f.Right})
		case name(odf.NSStyle, "paragraph-properties"):
			if a, ok := cellAligns[attr(se, odf.NSFO, "text-align")]; ok {
				align = model.Some(a)
			}
		case name(odf.NSStyle, "text-properties"):
			var run model.RunFormat
			err := odf.ReadTextProperties(x, se, r.styles.fonts, &run)
			p.f.SetRun(run)
			return err
		}
		return nil
	})
	if byType {
		p.noAlign = true
	} else {
		p.f.Align = align
	}
	return p, err
}

// maxInherited is the most styles a style inherits from in a row: more
// stand for a loop.
const maxInherited = 16

// resolve returns the formatting of the style called name with what it
// inherits, its parents' and the default one.
func (s *styles) resolve(name string, depth int) props {
	if p, ok := s.full[name]; ok {
		return *p
	}
	st := s.cells[name]
	if st == nil || depth > maxInherited {
		return s.def
	}
	parent := s.def
	if st.parent != "" {
		parent = s.resolve(st.parent, depth+1)
	}
	p := st.props.over(parent)
	if depth == 0 {
		s.full[name] = &p
	}
	return p
}

// format returns the style called name as a format of cells: its text as
// far as it differs from that of the default style of the file, Default,
// its fill, borders, alignment and number format.
func (s *styles) format(name string) model.CellFormat {
	if f, ok := s.formats[name]; ok {
		return f
	}
	p, base := s.resolve(name, 0), s.resolve("Default", 0)
	f, b := p.f, base.f
	if f.Font == b.Font {
		f.Font = ""
	}
	if f.Size == b.Size {
		f.Size = model.Opt[int64]{}
	}
	if f.Bold == b.Bold {
		f.Bold = model.Opt[bool]{}
	}
	if f.Italic == b.Italic {
		f.Italic = model.Opt[bool]{}
	}
	if f.Strike == b.Strike {
		f.Strike = model.Opt[bool]{}
	}
	if f.Underline == b.Underline {
		f.Underline = model.Opt[model.Underline]{}
	}
	if f.Color == b.Color {
		f.Color = model.Opt[model.Color]{}
	}
	if name == "Default" && f.VAlign.Value == model.VAlignBottom {
		f.VAlign = model.Opt[model.VAlign]{} // where the text of cells goes
	}
	f.NumFmt = numberCode(s.data, p.data)
	s.formats[name] = f
	return f
}

// id returns the id in wb of the format of the cell c of style name, or of
// Default for none, an empty cell of no style looking as its row or its
// column. A date the style shows in the ISO format kells shows the dates of
// no format with takes none, as kells writes it, and a text shows its
// lines, which a style without wrapping only keeps from wrapping further.
func (s *styles) id(wb *model.Workbook, name string, c *model.Cell) uint32 {
	empty := c.Type == model.NoValue
	if name == "" && empty {
		return 0
	}
	name = cmp.Or(name, "Default")
	if iso := c.ISOCode(); iso != "" {
		f := s.format(name)
		if f.NumFmt == iso {
			f.NumFmt = ""
		}
		return wb.FormatID(f)
	}
	if c.HasLines() {
		f := s.format(name)
		if !f.Wrap.Value {
			f.Wrap = model.Opt[bool]{}
		}
		return wb.FormatID(f)
	}
	id, ok := s.ids[name]
	if !ok {
		id = wb.FormatID(s.format(name))
		s.ids[name] = id
	}
	if empty && name == "Default" && !paints(wb.Format(id)) {
		return 0 // most sheets are full of these cells, of a format none shows
	}
	return id
}

// paints returns whether f shows on an empty cell: by a fill or a border.
func paints(f model.CellFormat) bool {
	borders := sides(&f)
	return f.Fill.Set || slices.ContainsFunc(borders[:], func(b *model.Border) bool { return b.Style != model.NoBorder })
}

// span is a run of columns of a table: their style, the default style of
// their cells, their width, 0 for the default one, and whether they are
// hidden.
type span struct {
	start, end int
	look       string
	style      string
	width      int64
	hidden     bool
}

// columnStyle returns the default style of the cells of column col among
// spans, in order.
func columnStyle(spans []span, col int) string {
	i := sort.Search(len(spans), func(i int) bool { return spans[i].end > col })
	if i < len(spans) && spans[i].start <= col {
		return spans[i].style
	}
	return ""
}

// readColumns reads the columns of a group of columns into t, from column
// col on.
func (r *reader) readColumns(x *xmlx.Reader, t *table, col *int) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSTable, "table-column-group"), name(odf.NSTable, "table-columns"), name(odf.NSTable, "table-header-columns"):
			return r.readColumns(x, t, col)
		case name(odf.NSTable, "table-column"):
			r.readColumn(se, t, col)
		}
		return nil
	})
}

// readColumn reads a table-column, se, into t at column col.
func (r *reader) readColumn(se xml.StartElement, t *table, col *int) {
	n := repeated(se, "number-columns-repeated")
	if *col < maxColumns {
		look := attr(se, odf.NSTable, "style-name")
		t.columns = append(t.columns, span{
			start: *col, end: *col + n, look: look, style: cmp.Or(attr(se, odf.NSTable, "default-cell-style-name"), "Default"),
			width: r.looks.widths[look], hidden: hides(se),
		})
	}
	*col = min(*col+n, maxColumns)
}
