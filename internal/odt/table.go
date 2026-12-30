package odt

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// tableStyles names the automatic styles of the tables of a document:
// Table1, its columns Table1.A or Table1.C1..., and the looks of their
// cells, Cell1..., each once.
type tableStyles struct {
	tables []*model.Table
	names  map[*model.Table]string
	cells  map[cellLook]string
	order  []cellLook
}

// cellLook is what the style of a cell sets: its fill and its borders, top,
// left, bottom and right.
type cellLook struct {
	fill    model.CellFill
	borders [4]model.Border
}

// tableStylesOf names the tables of blocks, with prefix before their
// names and those of their styles.
func tableStylesOf(blocks []model.Block, prefix string) *tableStyles {
	ts := &tableStyles{names: map[*model.Table]string{}, cells: map[cellLook]string{}}
	for _, b := range blocks {
		t, ok := b.(*model.Table)
		if !ok {
			continue
		}
		ts.tables = append(ts.tables, t)
		ts.names[t] = prefix + "Table" + strconv.Itoa(len(ts.tables))
		for r := range t.Cells {
			for c := range t.Cells[r] {
				if l, ok := lookOf(t, r, c); ok && ts.cells[l] == "" {
					ts.order = append(ts.order, l)
					ts.cells[l] = prefix + "Cell" + strconv.Itoa(len(ts.order))
				}
			}
		}
	}
	return ts
}

// lookOf returns the look of the cell at r and c of t, and false for a
// cell another covers. A merged range takes the fill of its first cell,
// and its borders from its cells on each side.
func lookOf(t *model.Table, r, c int) (cellLook, bool) {
	m, ok := t.Merge(r, c)
	if !ok {
		m = model.CellRange{Top: r, Left: c, Bottom: r, Right: c}
	}
	if r != m.Top || c != m.Left {
		return cellLook{}, false
	}
	l := cellLook{fill: t.Cells[r][c].Fill.Value}
	for i := range l.borders {
		b, _ := t.Side(m, i)
		l.borders[i] = b.Value
	}
	return l, true
}

// borderLines are the widths and the lines of the border styles, those of
// Word: a thin border of half a point.
var borderLines = [...]string{
	model.BorderThin: "0.5pt solid", model.BorderMedium: "1.5pt solid", model.BorderThick: "2.25pt solid",
	model.BorderDashed: "0.5pt dashed", model.BorderDotted: "0.5pt dotted", model.BorderDouble: "1.5pt double",
}

// columnName returns the name of the style of column i of the table
// called table: Table1.C1, Table1.C2...
func columnName(table string, i int) string { return table + ".C" + strconv.Itoa(i+1) }

// write writes the styles of the tables, of their columns, then of their
// cells, with the margins Word gives cells. A table spread over the width
// of the text aligns on the margins, its columns alike.
func (ts *tableStyles) write(x *xmlx.Writer) {
	for _, t := range ts.tables {
		name := ts.names[t]
		x.Start("style:style")
		x.Attr("style:name", name)
		x.Attr("style:family", "table")
		x.Start("style:table-properties")
		if t.ColumnWidths != nil {
			var total int64
			for _, w := range t.ColumnWidths {
				total += w
			}
			x.Attr("style:width", odf.Length(total))
			x.Attr("table:align", "left")
		} else {
			x.Attr("table:align", "margins")
		}
		x.Attr("table:border-model", "collapsing")
		if t.StartsPage() {
			x.Attr("fo:break-before", "page") // that of its cell alone does nothing
		}
		x.End()
		x.End()
		if t.ColumnWidths == nil {
			x.Start("style:style")
			x.Attr("style:name", name+".A")
			x.Attr("style:family", "table-column")
			x.Raw(`<style:table-column-properties style:rel-column-width="1*"/>`)
			x.End()
			continue
		}
		for i, w := range t.ColumnWidths {
			x.Start("style:style")
			x.Attr("style:name", columnName(name, i))
			x.Attr("style:family", "table-column")
			x.Start("style:table-column-properties")
			x.Attr("style:column-width", odf.Length(w))
			x.End()
			x.End()
		}
	}
	for _, l := range ts.order {
		x.Start("style:style")
		x.Attr("style:name", ts.cells[l])
		x.Attr("style:family", "table-cell")
		x.Start("style:table-cell-properties")
		// The margins Word gives cells: 0.075 inch on either side.
		x.Attr("fo:padding-top", "0cm")
		x.Attr("fo:padding-bottom", "0cm")
		x.Attr("fo:padding-left", "0.1905cm")
		x.Attr("fo:padding-right", "0.1905cm")
		if l.fill.Filled {
			x.Attr("fo:background-color", odf.Color(l.fill.Color))
		}
		for i, side := range []string{"top", "left", "bottom", "right"} {
			b := l.borders[i]
			if b.Style == model.NoBorder {
				x.Attr("fo:border-"+side, "none")
				continue
			}
			x.Attr("fo:border-"+side, borderLines[b.Style]+" "+odf.Color(b.Color))
			if b.Style == model.BorderDouble {
				x.Attr("style:border-line-width-"+side, "0.5pt 0.5pt 0.5pt")
			}
		}
		odf.WriteCellLinks(x, model.Opt[model.Color]{Value: l.fill.Color, Set: l.fill.Filled}, l.borders)
		x.End()
		x.End()
	}
}

// writeTable writes t: its columns, then its rows, those that repeat on each
// page first, a merged range as its first cell spanning the others, which
// ODF then covers. cell writes the paragraphs of a cell.
func (ts *tableStyles) writeTable(x *xmlx.Writer, t *model.Table, cell func(ps []*model.Paragraph)) {
	name := ts.names[t]
	x.Start("table:table")
	x.Attr("table:name", name)
	x.Attr("table:style-name", name)
	if t.ColumnWidths == nil {
		x.Start("table:table-column")
		x.Attr("table:style-name", name+".A")
		if n := t.Columns(); n > 1 {
			x.AttrInt("table:number-columns-repeated", int64(n))
		}
		x.End()
	} else {
		for i := range t.ColumnWidths {
			x.Start("table:table-column")
			x.Attr("table:style-name", columnName(name, i))
			x.End()
		}
	}
	if t.HeaderRows > 0 {
		x.Start("table:table-header-rows")
	}
	for r := range t.Cells {
		x.Start("table:table-row")
		for c := range t.Cells[r] {
			l, first := lookOf(t, r, c)
			if !first {
				x.Raw(`<table:covered-table-cell/>`)
				continue
			}
			x.Start("table:table-cell")
			x.Attr("table:style-name", ts.cells[l])
			if m, ok := t.Merge(r, c); ok {
				x.AttrInt("table:number-columns-spanned", int64(m.Right-m.Left+1))
				x.AttrInt("table:number-rows-spanned", int64(m.Bottom-m.Top+1))
			}
			x.Attr("office:value-type", "string")
			if ps := t.Cells[r][c].Paragraphs; len(ps) > 0 {
				cell(ps)
			} else {
				x.Raw(`<text:p/>`) // a cell holds a paragraph at least
			}
			x.End()
		}
		x.End()
		if r+1 == t.HeaderRows {
			x.End()
		}
	}
	x.End()
}
