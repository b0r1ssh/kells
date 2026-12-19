package docx

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// textWidth is the width the columns of a table spread over the text share
// in its grid, in twips: that of a Letter page with margins of an inch.
// The table itself is as wide as the text, whatever the page.
const textWidth = 9360

// borderLines are the w:val and the w:sz, in eighths of a point, of the
// border styles, those Word gives them.
var borderLines = [...]struct {
	val string
	sz  int
}{
	model.BorderThin: {"single", 4}, model.BorderMedium: {"single", 12}, model.BorderThick: {"single", 18},
	model.BorderDashed: {"dashed", 4}, model.BorderDotted: {"dotted", 4}, model.BorderDouble: {"double", 4},
}

// writeTable writes t: its width, its grid, then its rows, a merged range
// as its first cell spanning the columns of the range, and continued in
// the rows under it. para writes a paragraph.
func writeTable(x *xmlx.Writer, t *model.Table, para func(p *model.Paragraph)) {
	cols := t.Columns()
	grid := make([]int64, cols) // in twips
	for i := range grid {
		if t.ColumnWidths != nil {
			grid[i] = (t.ColumnWidths[i] + model.Twip/2) / model.Twip
		} else {
			grid[i] = textWidth / int64(cols)
		}
	}
	x.Start("w:tbl")
	x.Start("w:tblPr")
	x.Start("w:tblW")
	if t.ColumnWidths != nil {
		var total int64
		for _, w := range grid {
			total += w
		}
		x.AttrInt("w:w", total)
		x.Attr("w:type", "dxa")
	} else {
		x.Attr("w:w", "5000") // fiftieths of a percent of the width of the text
		x.Attr("w:type", "pct")
	}
	x.End()
	if t.ColumnWidths != nil {
		x.Raw(`<w:tblLayout w:type="fixed"/>`)
	}
	// The margins of the cells, which Word takes from the table style
	// Normal Table, which the document lacks: 0.075 inch on either side.
	x.Raw(`<w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar>`)
	x.End()
	x.Start("w:tblGrid")
	for _, w := range grid {
		x.Start("w:gridCol")
		x.AttrInt("w:w", w)
		x.End()
	}
	x.End()
	for r := range t.Cells {
		x.Start("w:tr")
		for c := 0; c < cols; c++ {
			m, merged := t.Merge(r, c)
			if !merged {
				m = model.CellRange{Top: r, Left: c, Bottom: r, Right: c}
			}
			if c != m.Left {
				continue // spanned by the first cell of the range
			}
			var width int64
			for i := m.Left; i <= m.Right; i++ {
				width += grid[i]
			}
			first := &t.Cells[m.Top][m.Left]
			// The borders of the range in this row: those of its first cell,
			// the right one of its last, none between rows of the range.
			b := [4]model.Border{
				t.Cells[r][m.Left].Top, t.Cells[r][m.Left].Left,
				t.Cells[r][m.Left].Bottom, t.Cells[r][m.Right].Right,
			}
			if r > m.Top {
				b[0] = model.Border{}
			}
			if r < m.Bottom {
				b[2] = model.Border{}
			}
			x.Start("w:tc")
			x.Start("w:tcPr")
			x.Start("w:tcW")
			x.AttrInt("w:w", width)
			x.Attr("w:type", "dxa")
			x.End()
			if span := m.Right - m.Left + 1; span > 1 {
				val(x, "w:gridSpan", strconv.Itoa(span))
			}
			if m.Bottom > m.Top {
				if r == m.Top {
					val(x, "w:vMerge", "restart")
				} else {
					x.Raw(`<w:vMerge/>`)
				}
			}
			writeCellBorders(x, b)
			if first.Fill.Set {
				x.Start("w:shd")
				x.Attr("w:val", "clear")
				x.Attr("w:color", "auto")
				x.Attr("w:fill", first.Fill.Value.Hex())
				x.End()
			}
			x.End()
			if r == m.Top && len(first.Paragraphs) > 0 {
				for _, p := range first.Paragraphs {
					para(p)
				}
			} else {
				x.Raw(`<w:p/>`) // a cell holds a paragraph at least
			}
			x.End()
		}
		x.End()
	}
	x.End()
}

// writeCellBorders writes the borders of a cell, top, left, bottom and
// right, those it has.
func writeCellBorders(x *xmlx.Writer, b [4]model.Border) {
	if b == [4]model.Border{} {
		return
	}
	x.Start("w:tcBorders")
	for i, name := range []string{"w:top", "w:left", "w:bottom", "w:right"} {
		if b[i].Style == model.NoBorder {
			continue
		}
		line := borderLines[b[i].Style]
		x.Start(name)
		x.Attr("w:val", line.val)
		x.AttrInt("w:sz", int64(line.sz))
		x.Attr("w:space", "0")
		x.Attr("w:color", b[i].Color.Hex())
		x.End()
	}
	x.End()
}
