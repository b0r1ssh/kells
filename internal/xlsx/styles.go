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
	// plain is what cells holds for the cells that show no date in the ISO
	// format, by their format, 0 until known.
	plain []int
	kept  map[string][]byte // the elements of styles.xml kept
	next  int               // the next id of a custom number format
	ids   []int             // those of numList
}

// cellKey is what the format a cell is shown with depends on.
type cellKey struct {
	format uint32
	iso    string
}

// newStyleTable returns the table of the formats of book, with the number
// formats of k, whose ids the parts kept refer to; k is nil for none.
func newStyleTable(book *model.Workbook, k *kept) *styleTable {
	t := &styleTable{
		book: book, cells: map[cellKey]int{}, next: 164, // the first id of custom formats
		numFmts: map[string]int{}, fonts: map[model.RunFormat]int{{}: 0},
		fontList: []model.RunFormat{{}}, fills: map[model.Color]int{}, borders: map[[4]model.Border]int{{}: 0},
		plain: make([]int, len(book.Formats)+1), borderList: [][4]model.Border{{}}, xfs: map[model.CellFormat]int{{}: 0}, xfList: []model.CellFormat{{}},
	}
	if k == nil {
		return t
	}
	t.kept = k.book
	for id := range k.numFmts {
		t.ids = append(t.ids, id)
	}
	slices.Sort(t.ids)
	for _, id := range t.ids {
		code := k.numFmts[id]
		t.numList = append(t.numList, code)
		if code = numfmt.Literal(code); t.numFmts[code] == 0 {
			t.numFmts[code] = id
		}
		t.next = max(t.next, id+1)
	}
	return t
}

// cell returns the index in cellXfs of the format c is shown with, looked
// up once for each format of the workbook and ISO code.
func (t *styleTable) cell(c *model.Cell) int {
	plain := c.Type != model.DateCell && int(c.Format) < len(t.plain)
	if plain && (c.Format == 0 || t.plain[c.Format] != 0) {
		return t.plain[c.Format]
	}
	k := cellKey{c.Format, c.ISOCode()}
	i, ok := t.cells[k]
	if !ok {
		i = t.index(t.book.Shown(c))
		t.cells[k] = i
	}
	if plain {
		t.plain[c.Format] = i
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

func argb(c model.Color) string { return "FF" + hex(c) }

func hex(c model.Color) string {
	const digits = "0123456789ABCDEF"
	var b [6]byte
	for i := 5; i >= 0; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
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
		x.RawAttrs(string(t.kept[stylesPrefix+namespacesKey]))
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
		writeFont(x, t.book.CellText(f))
	}
	x.End()
	x.Start("fills")
	x.AttrInt("count", int64(2+len(t.fillList)))
	x.Raw(`<fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>`)
	for _, c := range t.fillList {
		x.Raw(`<fill><patternFill patternType="solid"><fgColor rgb="` + argb(c) + `"/><bgColor indexed="64"/></patternFill></fill>`)
	}
	x.End()
	x.Start("borders")
	x.AttrInt("count", int64(len(t.borderList)))
	for _, b := range t.borderList {
		x.Start("border")
		for i, side := range []string{"left", "right", "top", "bottom"} {
			x.Start(side)
			if b[i].Style != model.NoBorder {
				x.Attr("style", borderStyles[b[i].Style])
				x.Start("color")
				x.Attr("rgb", argb(b[i].Color))
				x.End()
			}
			x.End()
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
	for _, n := range keptOfStyles {
		raw(n)
	}
	x.End()
}

// writeFont writes a font of the table, f, whole.
func writeFont(x *xmlx.Writer, f model.RunFormat) {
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
	x.Start("sz")
	x.Attr("val", strconv.FormatFloat(float64(f.Size.Value)/12700, 'f', -1, 64))
	x.End()
	if f.Color.Set {
		x.Start("color")
		x.Attr("rgb", argb(f.Color.Value))
		x.End()
	}
	x.Start("name")
	x.Attr("val", f.Font)
	x.End()
	x.Raw(`<family val="2"/>`)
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
