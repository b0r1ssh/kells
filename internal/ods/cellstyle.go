package ods

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// cellStyles names the automatic styles of the cells, ce1, ce2..., one
// per distinct format, and the data styles of their number formats.
type cellStyles struct {
	book  *model.Workbook
	ids   map[model.CellFormat]int // the place in order, from 1
	cells map[cellKey]int          // the same, by what cells hold
	order []model.CellFormat
	names []string
	types []string // the types of the numbers they show, see valueType
	data  *dataStyles
	fonts odf.Fonts
}

// cellKey is what the format a cell is shown with depends on.
type cellKey struct {
	format  uint32
	iso     string
	logical bool
}

func newCellStyles(book *model.Workbook) *cellStyles {
	return &cellStyles{book: book, ids: map[model.CellFormat]int{}, cells: map[cellKey]int{}, data: newDataStyles("N"), fonts: odf.Fonts{Theme: book.Theme}}
}

// add returns the place, from 1, of the style of the format c is shown
// with, naming it the first time; 0 for the default format. It looks the
// format up once for each format of the workbook, ISO code, and whether the
// cell shows TRUE or FALSE.
func (cs *cellStyles) add(c *model.Cell) int {
	k := cellKey{c.Format, c.ISOCode(), logical(c)}
	if k == (cellKey{}) {
		return 0
	}
	if i, ok := cs.cells[k]; ok {
		return i
	}
	i := cs.place(cs.shown(c))
	cs.cells[k] = i
	return i
}

// logical reports whether c shows the TRUE or FALSE a formula gives.
func logical(c *model.Cell) bool {
	return c.Result == model.BoolCell || c.Type == model.FormulaCell && formula.IsLogical(c.Text)
}

// shown returns the format c is shown with. LibreOffice shows TRUE as 1 in
// a cell whose format does not say that it holds a boolean.
func (cs *cellStyles) shown(c *model.Cell) model.CellFormat {
	f := cs.book.Shown(c)
	if isGeneral(f.NumFmt) && logical(c) {
		f.NumFmt = booleanCode
	}
	return f
}

// addMerged is add for c, the cell the merged range m of sh starts with.
// LibreOffice draws the borders of the range from that cell alone, Excel,
// as the model has them, from the cells at its edges: the style takes the
// right border of the last column and the bottom one of the last row.
func (cs *cellStyles) addMerged(sh *model.Sheet, m model.CellRange, c *model.Cell) int {
	f := cs.shown(c)
	edge := func(row, col int) model.CellFormat {
		if e := sh.Cell(row, col); e != nil {
			return cs.book.Format(e.Format)
		}
		return model.CellFormat{}
	}
	if m.Right > m.Left {
		f.Right = edge(m.Top, m.Right).Right
	}
	if m.Bottom > m.Top {
		f.Bottom = edge(m.Bottom, m.Left).Bottom
	}
	return cs.place(f)
}

// reset is the place of the style Default, which a cell of the default
// format states in a row or a column of another.
const reset = -1

// place returns the place, from 1, of the style of format f, naming it the
// first time; 0 for the default format.
func (cs *cellStyles) place(f model.CellFormat) int {
	i := cs.ids[f]
	if i == 0 && f != (model.CellFormat{}) {
		cs.order = append(cs.order, f)
		i = len(cs.order)
		cs.names = append(cs.names, "ce"+strconv.Itoa(i))
		cs.types = append(cs.types, valueType(f.NumFmt))
		cs.ids[f] = i
		cs.data.name(f.NumFmt)
		cs.fonts.Add(f.Run())
	}
	return i
}

var borderLines = [...]string{
	model.BorderThin: "0.74pt solid", model.BorderMedium: "1.75pt solid", model.BorderThick: "2.5pt solid",
	model.BorderDashed: "0.74pt dashed", model.BorderDotted: "0.74pt dotted", model.BorderDouble: "2.01pt double",
}

var textAligns = [...]string{model.AlignLeft: "start", model.AlignCenter: "center", model.AlignRight: "end", model.AlignJustify: "justify"}

var verticalAligns = [...]string{model.VAlignTop: "top", model.VAlignMiddle: "middle", model.VAlignBottom: "bottom"}

// write writes the data styles, then the cell styles.
func (cs *cellStyles) write(x *xmlx.Writer) {
	x.Raw(cs.data.b.String())
	for i, f := range cs.order {
		x.Start("style:style")
		x.Attr("style:name", cs.names[i])
		x.Attr("style:family", "table-cell")
		if data := cs.data.name(f.NumFmt); data != "" {
			x.Attr("style:data-style-name", data)
		}
		sides := []struct {
			b    model.Border
			side string
		}{{f.Top, "top"}, {f.Bottom, "bottom"}, {f.Left, "left"}, {f.Right, "right"}}
		hasBorder := f.Top.Style != model.NoBorder || f.Bottom.Style != model.NoBorder ||
			f.Left.Style != model.NoBorder || f.Right.Style != model.NoBorder
		if f.Fill.Set || hasBorder || f.Wrap.Set || f.VAlign.Set || f.Align.Set {
			x.Start("style:table-cell-properties")
			if f.Fill.Set {
				x.Attr("fo:background-color", odf.Color(f.Fill.Value))
			}
			for _, s := range sides {
				if s.b.Style == model.NoBorder {
					continue
				}
				x.Attr("fo:border-"+s.side, borderLines[s.b.Style]+" "+odf.Color(s.b.Color))
				if s.b.Style == model.BorderDouble {
					x.Attr("style:border-line-width-"+s.side, "0.03cm 0.03cm 0.03cm")
				}
			}
			if f.Wrap.Set {
				if f.Wrap.Value {
					x.Attr("fo:wrap-option", "wrap")
				} else {
					x.Attr("fo:wrap-option", "no-wrap")
				}
			}
			if f.VAlign.Set {
				x.Attr("style:vertical-align", verticalAligns[f.VAlign.Value])
			}
			if f.Align.Set {
				x.Attr("style:text-align-source", "fix")
			}
			odf.WriteCellLinks(x, f.Fill, [4]model.Border{f.Top, f.Left, f.Bottom, f.Right})
			x.End()
		}
		if f.Align.Set {
			x.Start("style:paragraph-properties")
			x.Attr("fo:text-align", textAligns[f.Align.Value])
			x.End()
		}
		if run := f.Run(); run != (model.RunFormat{}) {
			odf.WriteTextProperties(x, cs.book.Theme, run)
		}
		x.End()
	}
}
