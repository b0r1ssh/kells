package odp

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const nsLoext = "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"

// tableStyles names the automatic styles of the tables of a presentation,
// as Impress writes them: those of their columns, co1..., and rows, ro1...,
// by size, and the looks of their cells, ce1..., each once.
type tableStyles struct {
	columns map[int64]string
	colOf   []int64
	rows    map[int64]string
	rowOf   []int64
	cells   map[cellLook]string
	cellOf  []cellLook
}

// cellLook is what the style of a cell sets: its fill and its borders, top,
// left, bottom and right.
type cellLook struct {
	fill    model.Opt[model.Color]
	borders [4]model.Border
}

func tableStylesOf(p *model.Presentation) *tableStyles {
	ts := &tableStyles{columns: map[int64]string{}, rows: map[int64]string{}, cells: map[cellLook]string{}}
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			t := sh.Table
			if t == nil {
				continue
			}
			for _, w := range columnWidths(sh) {
				if ts.columns[w] == "" {
					ts.colOf = append(ts.colOf, w)
					ts.columns[w] = "co" + strconv.Itoa(len(ts.colOf))
				}
			}
			if h := rowHeight(sh); ts.rows[h] == "" {
				ts.rowOf = append(ts.rowOf, h)
				ts.rows[h] = "ro" + strconv.Itoa(len(ts.rowOf))
			}
			for r := range t.Cells {
				for c := range t.Cells[r] {
					if l := lookOfCell(&t.Cells[r][c]); ts.cells[l] == "" {
						ts.cellOf = append(ts.cellOf, l)
						ts.cells[l] = "ce" + strconv.Itoa(len(ts.cellOf))
					}
				}
			}
		}
	}
	return ts
}

func (ts *tableStyles) empty() bool { return len(ts.cellOf) == 0 }

func lookOfCell(c *model.TableCell) cellLook {
	return cellLook{fill: c.Fill, borders: [4]model.Border{c.Top, c.Left, c.Bottom, c.Right}}
}

// columnWidths returns the widths of the columns of the table sh: their
// own, or alike across its frame.
func columnWidths(sh *model.Shape) []int64 {
	t := sh.Table
	if t.ColumnWidths != nil {
		return t.ColumnWidths
	}
	n := t.Columns()
	widths := make([]int64, n)
	for i := range widths {
		widths[i] = sh.Frame.Width / int64(n)
	}
	return widths
}

// rowHeight returns the height of the rows of the table sh, alike down its
// frame.
func rowHeight(sh *model.Shape) int64 { return sh.Frame.Height / int64(len(sh.Table.Cells)) }

// borderLines are the widths and the lines of the border styles. Impress
// keeps in each cell half of the line it shares with the next one: half
// the widths of documents.
var borderLines = [...]string{
	model.BorderThin: "0.25pt solid", model.BorderMedium: "0.75pt solid", model.BorderThick: "1.125pt solid",
	model.BorderDashed: "0.25pt dashed", model.BorderDotted: "0.25pt dotted", model.BorderDouble: "0.75pt double",
}

// write writes the styles of the columns, the rows and the cells; those of
// cells with the margins of PowerPoint, 0.1 inch on either side and 0.05
// inch above and below, and their text from the top.
func (ts *tableStyles) write(x *xmlx.Writer) {
	for _, w := range ts.colOf {
		x.Start("style:style")
		x.Attr("style:name", ts.columns[w])
		x.Attr("style:family", "table-column")
		x.Start("style:table-column-properties")
		x.Attr("style:column-width", odf.Length(w))
		x.Attr("style:use-optimal-column-width", "false")
		x.End()
		x.End()
	}
	for _, h := range ts.rowOf {
		x.Start("style:style")
		x.Attr("style:name", ts.rows[h])
		x.Attr("style:family", "table-row")
		x.Start("style:table-row-properties")
		x.Attr("style:row-height", odf.Length(h))
		x.Attr("style:use-optimal-row-height", "false")
		x.End()
		x.End()
	}
	for _, l := range ts.cellOf {
		x.Start("style:style")
		x.Attr("style:name", ts.cells[l])
		x.Attr("style:family", "table-cell")
		x.Start("loext:graphic-properties")
		if l.fill.Set {
			x.Attr("draw:fill", "solid")
			x.Attr("draw:fill-color", odf.Color(l.fill.Value))
		} else {
			x.Attr("draw:fill", "none")
		}
		x.Attr("draw:textarea-vertical-align", "top")
		x.Attr("fo:padding-top", "0.127cm")
		x.Attr("fo:padding-bottom", "0.127cm")
		x.Attr("fo:padding-left", "0.254cm")
		x.Attr("fo:padding-right", "0.254cm")
		x.End()
		x.Start("style:paragraph-properties")
		for i, side := range []string{"top", "left", "bottom", "right"} {
			b := l.borders[i]
			if b.Style == model.NoBorder {
				x.Attr("fo:border-"+side, "none")
			} else {
				x.Attr("fo:border-"+side, borderLines[b.Style]+" "+odf.Color(b.Color))
			}
		}
		x.End()
		x.End()
	}
}

// writeTable writes the table sh in a frame: its columns and rows, a
// merged range as its first cell spanning the cells ODF then covers.
func (ts *tableStyles) writeTable(x *xmlx.Writer, sh *model.Shape, styles *odf.Styles, graphics *graphicStyles) {
	t := sh.Table
	f := sh.Frame
	x.Start("draw:frame")
	x.Attr("draw:style-name", graphics.name(sh))
	x.Attr("svg:x", odf.Length(f.X))
	x.Attr("svg:y", odf.Length(f.Y))
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Start("table:table")
	for _, w := range columnWidths(sh) {
		x.Start("table:table-column")
		x.Attr("table:style-name", ts.columns[w])
		x.End()
	}
	row := ts.rows[rowHeight(sh)]
	for r := range t.Cells {
		x.Start("table:table-row")
		x.Attr("table:style-name", row)
		for c := range t.Cells[r] {
			cell := &t.Cells[r][c]
			m, merged := t.Merge(r, c)
			if merged && (r != m.Top || c != m.Left) {
				x.Raw(`<table:covered-table-cell/>`)
				continue
			}
			x.Start("table:table-cell")
			x.Attr("table:style-name", ts.cells[lookOfCell(cell)])
			if merged {
				if n := m.Right - m.Left + 1; n > 1 {
					x.AttrInt("table:number-columns-spanned", int64(n))
				}
				if n := m.Bottom - m.Top + 1; n > 1 {
					x.AttrInt("table:number-rows-spanned", int64(n))
				}
			}
			for _, p := range cell.Paragraphs {
				x.Start("text:p")
				if name := styles.Paragraph(p); name != "" {
					x.Attr("text:style-name", name)
				}
				styles.WriteRuns(x, p.Runs)
				x.End()
			}
			x.End()
		}
		x.End()
	}
	x.End()
	writeDesc(x, sh)
	x.End()
}
