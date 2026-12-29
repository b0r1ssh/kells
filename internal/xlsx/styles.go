package xlsx

import (
	"slices"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// styleTable gathers the formats of the cells as styles.xml lists them:
// each number format, font, fill, border and cell format once, the first
// of each list the default one.
type styleTable struct {
	numFmts    map[string]int
	numList    []string
	fonts      map[model.RunFormat]int
	fontList   []model.RunFormat
	fills      map[model.Color]int
	fillList   []model.Color
	borders    map[[4]model.Border]int
	borderList [][4]model.Border
	xfs        map[model.CellFormat]int
	xfList     []model.CellFormat

	book  *model.Workbook
	cells map[cellKey]int
	kept  map[string][]byte // the elements of styles.xml kept
	names map[string]string // see nameStyles
	next  int               // the next id of a custom number format
	ids   []int             // those of numList
}

// cellKey is what the format a cell is shown with depends on.
type cellKey struct {
	format uint32
	iso    string
	lines  bool // it holds a text of several lines
}

// newStyleTable returns the table of the formats of book, with the number
// formats of k, whose ids the parts kept refer to; k is nil for none.
func newStyleTable(book *model.Workbook, k *kept) *styleTable {
	t := &styleTable{
		book: book, cells: map[cellKey]int{}, next: 164, // the first id of custom formats
		numFmts: map[string]int{}, fonts: map[model.RunFormat]int{{}: 0},
		fontList: []model.RunFormat{{}}, fills: map[model.Color]int{}, borders: map[[4]model.Border]int{{}: 0},
		borderList: [][4]model.Border{{}}, xfs: map[model.CellFormat]int{{}: 0}, xfList: []model.CellFormat{{}},
	}
	if k != nil {
		t.kept = k.book
		for id := range k.numFmts {
			t.ids = append(t.ids, id)
		}
		slices.Sort(t.ids)
	}
	for _, id := range t.ids {
		code := k.numFmts[id]
		t.numList = append(t.numList, code)
		if code = numfmt.Literal(code); t.numFmts[code] == 0 {
			t.numFmts[code] = id
		}
		t.next = max(t.next, id+1)
	}
	t.nameStyles()
	return t
}

// cell returns the index in cellXfs of the format c is shown with, looked
// up once for each format of the workbook and ISO code. A text of several
// lines wraps, for Excel to show them, unless its format says otherwise.
func (t *styleTable) cell(c *model.Cell) int {
	lines := c.HasLines()
	if c.Format == 0 && c.Type != model.DateCell && !lines {
		return 0
	}
	k := cellKey{c.Format, c.ISOCode(), lines}
	i, ok := t.cells[k]
	if !ok {
		f := t.book.Shown(c)
		if lines && !f.Wrap.Set {
			f.Wrap = model.Some(true)
		}
		i = t.index(f)
		t.cells[k] = i
	}
	return i
}

// index returns the index of the cell format f in cellXfs, adding it and
// what it uses when new.
func (t *styleTable) index(f model.CellFormat) int {
	if i, ok := t.xfs[f]; ok {
		return i
	}
	if f.NumFmt != "" {
		if _, ok := t.numFmts[f.NumFmt]; !ok {
			if id, ok := numfmt.ID(f.NumFmt); ok {
				t.numFmts[f.NumFmt] = id
			} else {
				t.numFmts[f.NumFmt] = t.next
				t.ids, t.numList = append(t.ids, t.next), append(t.numList, f.NumFmt)
				t.next++
			}
		}
	}
	if run := f.Run(); run != (model.RunFormat{}) {
		if _, ok := t.fonts[run]; !ok {
			t.fonts[run] = len(t.fontList)
			t.fontList = append(t.fontList, run)
		}
	}
	if f.Fill.Set {
		if _, ok := t.fills[f.Fill.Value]; !ok {
			t.fills[f.Fill.Value] = 2 + len(t.fillList) // after none and gray125
			t.fillList = append(t.fillList, f.Fill.Value)
		}
	}
	if b := borders(f); b != ([4]model.Border{}) {
		if _, ok := t.borders[b]; !ok {
			t.borders[b] = len(t.borderList)
			t.borderList = append(t.borderList, b)
		}
	}
	i := len(t.xfList)
	t.xfs[f] = i
	t.xfList = append(t.xfList, f)
	return i
}

// borders returns the sides of f in the order of a border of styles.xml:
// left, right, top, bottom.
func borders(f model.CellFormat) [4]model.Border {
	return [4]model.Border{f.Left, f.Right, f.Top, f.Bottom}
}

// writeColor writes the element name of the color c: that of the theme it is
// linked to, with its tint, or the one it shows.
func writeColor(x *xmlx.Writer, name string, c model.Color) {
	x.Start(name)
	l, linked := c.Link()
	if tint, ok := l.Tint(); !linked || !ok {
		x.Attr("rgb", "FF"+c.Hex())
	} else if x.AttrInt("theme", int64(l.To)); tint != 0 {
		x.Attr("tint", strconv.FormatFloat(tint, 'g', -1, 64))
	}
	x.End()
}

var borderStyles = [...]string{
	model.NoBorder: "", model.BorderThin: "thin", model.BorderMedium: "medium", model.BorderThick: "thick",
	model.BorderDashed: "dashed", model.BorderDotted: "dotted", model.BorderDouble: "double",
}

var horizontal = [...]string{model.AlignLeft: "left", model.AlignCenter: "center", model.AlignRight: "right", model.AlignJustify: "justify"}

var vertical = [...]string{model.VAlignTop: "top", model.VAlignMiddle: "center", model.VAlignBottom: "bottom"}

// write writes styles.xml: the tables, then the Normal cell style.
func (t *styleTable) write(x *xmlx.Writer) {
	raw := func(name string) { x.Raw(string(t.kept[stylesPrefix+name])) }
	x.Start("styleSheet")
	x.Attr("xmlns", nsMain)
	if t.kept != nil {
		x.Attr("xmlns:r", opc.NSRelationship)
		x.RawAttrs(string(t.kept[stylesPrefix+opc.NamespacesKey]))
	}
	if len(t.numList) > 0 {
		x.Start("numFmts")
		x.AttrInt("count", int64(len(t.numList)))
		for i, code := range t.numList {
			x.Start("numFmt")
			x.AttrInt("numFmtId", int64(t.ids[i]))
			x.Attr("formatCode", code)
			x.End()
		}
		x.End()
	}
	x.Start("fonts")
	x.AttrInt("count", int64(len(t.fontList)))
	for _, f := range t.fontList {
		if f = t.book.CellText(f); !f.Color.Set {
			f.Color = model.Some(t.book.Theme.At(model.Text1))
		}
		t.writeFont(x, f)
	}
	x.End()
	x.Start("fills")
	x.AttrInt("count", int64(2+len(t.fillList)))
	x.Raw(`<fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>`)
	for _, c := range t.fillList {
		x.Raw(`<fill><patternFill patternType="solid">`)
		writeColor(x, "fgColor", c)
		x.Raw(`<bgColor indexed="64"/></patternFill></fill>`)
	}
	x.End()
	x.Start("borders")
	x.AttrInt("count", int64(len(t.borderList)))
	for _, b := range t.borderList {
		x.Start("border")
		for i, line := range b {
			writeSide(x, borderSides[i], line)
		}
		x.Raw(`<diagonal/>`)
		x.End()
	}
	x.End()
	x.Raw(`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>`)
	x.Start("cellXfs")
	x.AttrInt("count", int64(len(t.xfList)))
	for _, f := range t.xfList {
		t.writeXf(x, f)
	}
	x.End()
	x.Raw(`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>`)
	t.writeTableStyles(x)
	raw("colors")
	raw("extLst")
	x.End()
}

// writeSide writes the line b as side, one of borderSides.
func writeSide(x *xmlx.Writer, side string, b model.Border) {
	x.Start(side)
	if b.Style != model.NoBorder {
		x.Attr("style", borderStyles[b.Style])
		writeColor(x, "color", b.Color)
	}
	x.End()
}

// writeFont writes a font of the table, or that of a dxf: what f sets.
func (t *styleTable) writeFont(x *xmlx.Writer, f model.RunFormat) {
	x.Start("font")
	for _, o := range []struct {
		o    model.Opt[bool]
		name string
	}{{f.Bold, "b"}, {f.Italic, "i"}, {f.Strike, "strike"}} {
		if o.o.Set {
			x.Start(o.name)
			if !o.o.Value {
				x.Attr("val", "0")
			}
			x.End()
		}
	}
	if f.Underline.Set {
		x.Start("u")
		switch f.Underline.Value {
		case model.UnderlineNone:
			x.Attr("val", "none")
		case model.UnderlineDouble:
			x.Attr("val", "double")
		}
		x.End()
	}
	if f.Size.Set {
		x.Start("sz")
		x.Attr("val", strconv.FormatFloat(float64(f.Size.Value)/model.Point, 'f', -1, 64))
		x.End()
	}
	if f.Color.Set {
		writeColor(x, "color", f.Color.Value)
	}
	if name := t.book.Theme.Font(f.Font); name != "" {
		x.Start("name")
		x.Attr("val", name)
		x.End()
		x.Raw(`<family val="2"/>`)
		switch f.Font {
		case model.HeadingFont.Name():
			x.Raw(`<scheme val="major"/>`)
		case model.BodyFont.Name():
			x.Raw(`<scheme val="minor"/>`)
		}
	}
	x.End()
}

func (t *styleTable) writeXf(x *xmlx.Writer, f model.CellFormat) {
	x.Start("xf")
	numFmt := t.numFmts[f.NumFmt]
	x.AttrInt("numFmtId", int64(numFmt))
	x.AttrInt("fontId", int64(t.fonts[f.Run()]))
	fill := 0
	if f.Fill.Set {
		fill = t.fills[f.Fill.Value]
	}
	x.AttrInt("fillId", int64(fill))
	x.AttrInt("borderId", int64(t.borders[borders(f)]))
	x.Attr("xfId", "0")
	for _, a := range []struct {
		name string
		on   bool
	}{
		{"applyNumberFormat", numFmt != 0}, {"applyFont", f.Run() != (model.RunFormat{})},
		{"applyFill", fill != 0}, {"applyBorder", borders(f) != ([4]model.Border{})},
		{"applyAlignment", f.Align.Set || f.VAlign.Set || f.Wrap.Set},
	} {
		if a.on {
			x.Attr(a.name, "1")
		}
	}
	if f.Align.Set || f.VAlign.Set || f.Wrap.Set {
		x.Start("alignment")
		if f.Align.Set {
			x.Attr("horizontal", horizontal[f.Align.Value])
		}
		if f.VAlign.Set {
			x.Attr("vertical", vertical[f.VAlign.Value])
		}
		if f.Wrap.Set {
			wrap := "0"
			if f.Wrap.Value {
				wrap = "1"
			}
			x.Attr("wrapText", wrap)
		}
		x.End()
	}
	x.End()
}
