package pptx

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// shapeParagraphs returns the paragraphs of sh: its own, and those of the
// cells of its table.
func shapeParagraphs(sh *model.Shape) []*model.Paragraph {
	if sh.Table == nil {
		return sh.Paragraphs
	}
	var ps []*model.Paragraph
	for _, row := range sh.Table.Cells {
		for _, c := range row {
			ps = append(ps, c.Paragraphs...)
		}
	}
	return ps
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

// writeTable writes the table sh, of shape ID id, in a graphic frame: its
// columns, alike across the frame or of their widths, and its rows, alike
// down the frame; a merged range as its first cell spanning its rows and
// columns, the others merged into it.
func writeTable(x *xmlx.Writer, sh *model.Shape, id int, sl *slideLinks) {
	t := sh.Table
	cols, rows := int64(t.Columns()), int64(len(t.Cells))
	x.Start("p:graphicFrame")
	x.Start("p:nvGraphicFramePr")
	writeNonVisual(x, id, "Table "+strconv.Itoa(id-1), sh, sl)
	x.Raw(`<p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/>`)
	x.End()
	x.Start("p:xfrm")
	x.Start("a:off")
	x.AttrInt("x", sh.Frame.X)
	x.AttrInt("y", sh.Frame.Y)
	x.End()
	x.Start("a:ext")
	x.AttrInt("cx", sh.Frame.Width)
	x.AttrInt("cy", sh.Frame.Height)
	x.End()
	x.End()
	x.Raw(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr/>`)
	x.Start("a:tblGrid")
	for i := range cols {
		x.Start("a:gridCol")
		if t.ColumnWidths != nil {
			x.AttrInt("w", t.ColumnWidths[i])
		} else {
			x.AttrInt("w", sh.Frame.Width/cols)
		}
		x.End()
	}
	x.End()
	for r := range t.Cells {
		x.Start("a:tr")
		x.AttrInt("h", sh.Frame.Height/rows)
		for c := range t.Cells[r] {
			cell := &t.Cells[r][c]
			x.Start("a:tc")
			if m, ok := t.Merge(r, c); ok {
				if r == m.Top && c == m.Left {
					if n := m.Bottom - m.Top + 1; n > 1 {
						x.AttrInt("rowSpan", int64(n))
					}
					if n := m.Right - m.Left + 1; n > 1 {
						x.AttrInt("gridSpan", int64(n))
					}
				}
				if c > m.Left {
					x.Attr("hMerge", "1")
				}
				if r > m.Top {
					x.Attr("vMerge", "1")
				}
			}
			x.Raw(`<a:txBody><a:bodyPr/><a:lstStyle/>`)
			for _, p := range cell.Paragraphs {
				dml.WriteParagraph(x, p, sl.text)
			}
			if len(cell.Paragraphs) == 0 {
				x.Raw(`<a:p/>`) // a text body holds a paragraph at least
			}
			x.Raw(`</a:txBody>`)
			x.Start("a:tcPr")
			for i, name := range []string{"a:lnL", "a:lnR", "a:lnT", "a:lnB"} {
				b := [4]model.Opt[model.Border]{cell.Left, cell.Right, cell.Top, cell.Bottom}[i].Value
				if b.Style == model.NoBorder {
					continue
				}
				line := borderLines[b.Style]
				x.Start(name)
				x.AttrInt("w", line.width)
				if b.Style == model.BorderDouble {
					x.Attr("cmpd", "dbl")
				}
				dml.SolidFill(x, "a:solidFill", b.Color)
				if line.dash != "" {
					x.Start("a:prstDash")
					x.Attr("val", line.dash)
					x.End()
				}
				x.End()
			}
			if cell.Fill.Set {
				dml.SolidFill(x, "a:solidFill", cell.Fill.Value)
			}
			x.End()
			x.End()
		}
		x.End()
	}
	x.Raw(`</a:tbl></a:graphicData></a:graphic>`)
	x.End()
}
