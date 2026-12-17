package ods

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// cellStyles names the automatic styles of the cells, ce1, ce2..., one
// per distinct format, and the data styles of their number formats.
type cellStyles struct {
	names map[model.CellFormat]string
	order []model.CellFormat
	data  *dataStyles
	fonts odf.Fonts
}

func newCellStyles() *cellStyles {
	return &cellStyles{names: map[model.CellFormat]string{}, data: newDataStyles("N")}
}

// add names the style of format f, the default one aside.
func (cs *cellStyles) add(f model.CellFormat) {
	if f == (model.CellFormat{}) || cs.names[f] != "" {
		return
	}
	cs.names[f] = "ce" + strconv.Itoa(len(cs.order)+1)
	cs.order = append(cs.order, f)
	cs.data.name(f.NumFmt)
	cs.fonts.Add(f.Run())
}

var borderLines = [...]string{
	model.BorderThin: "0.74pt solid", model.BorderMedium: "1.75pt solid", model.BorderThick: "2.5pt solid",
	model.BorderDashed: "0.74pt dashed", model.BorderDotted: "0.74pt dotted", model.BorderDouble: "2.01pt double",
}

var textAligns = [...]string{model.AlignLeft: "start", model.AlignCenter: "center", model.AlignRight: "end", model.AlignJustify: "justify"}

var verticalAligns = [...]string{model.VAlignTop: "top", model.VAlignMiddle: "middle", model.VAlignBottom: "bottom"}

func color(c model.Color) string {
	const digits = "0123456789ABCDEF"
	b := [7]byte{'#'}
	for i := 6; i >= 1; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

// write writes the data styles, then the cell styles.
func (cs *cellStyles) write(x *xmlx.Writer) {
	x.Raw(cs.data.b.String())
	for _, f := range cs.order {
		x.Start("style:style")
		x.Attr("style:name", cs.names[f])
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
				x.Attr("fo:background-color", color(f.Fill.Value))
			}
			for _, s := range sides {
				if s.b.Style == model.NoBorder {
					continue
				}
				x.Attr("fo:border-"+s.side, borderLines[s.b.Style]+" "+color(s.b.Color))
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
			x.End()
		}
		if f.Align.Set {
			x.Start("style:paragraph-properties")
			x.Attr("fo:text-align", textAligns[f.Align.Value])
			x.End()
		}
		if run := f.Run(); run != (model.RunFormat{}) {
			odf.WriteTextProperties(x, run)
		}
		x.End()
	}
}
