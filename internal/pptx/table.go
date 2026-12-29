package pptx

import (
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// shapeParagraphs returns the paragraphs of sh: its own, and those of the
// cells of its table that show.
func shapeParagraphs(sh *model.Shape) []*model.Paragraph {
	if sh.Table == nil {
		return sh.Paragraphs
	}
	var ps []*model.Paragraph
	for r, row := range sh.Table.Cells {
		for c := range row {
			if m := sh.Table.Span(r, c); r == m.Top && c == m.Left {
				ps = append(ps, row[c].Paragraphs...)
			}
		}
	}
	return ps
}

// tableStyles gives the tables of the slides of a theme their styles.
type tableStyles struct {
	file  *dml.TableStyles // the definitions of the styles of the presentation
	theme *dml.Theme
	own   model.Theme
	index model.TableIndex // of those styles, in the colors of the theme
}

// tableStylesOf returns the table styles of p, whose definitions are file, for
// its slides of theme t.
func tableStylesOf(p *model.Presentation, file *dml.TableStyles, t *dml.Theme) tableStyles {
	own, styles := t.Model(), slices.Clone(p.TableStyles)
	for i, s := range styles {
		styles[i] = own.OwnStyle(s, p.Theme)
		if d := file.Named(s.Name); d != nil && *p.Theme.OwnStyle(d.Style(t), &own) == *s {
			styles[i] = d.Style(t) // linked to this theme, not to that of p
		}
	}
	return tableStyles{file: file, theme: t, own: own, index: styles.SlideIndex()}
}

// defineTables returns the definitions of the table styles of p for a file
// whose part of them held old. themeOf gives the themes of its pages: that of
// its first master is the one of the styles no table has.
func defineTables(p *model.Presentation, old *dml.TableStyles, themeOf func(page model.Page) *dml.Theme) *dml.TableStyles {
	used := map[string][]*dml.Theme{}
	for _, page := range p.Pages() {
		shapes, _ := page.Drawn()
		for sh := range model.AllShapes(*shapes) {
			if sh.Table == nil || sh.Table.Style == "" {
				continue
			}
			name := strings.ToLower(sh.Table.Style)
			if t := themeOf(page); !slices.Contains(used[name], t) {
				used[name] = append(used[name], t)
			}
		}
	}
	return old.Define(p.TableStyles, p.Theme, func(name string) []*dml.Theme {
		if ts := used[strings.ToLower(name)]; ts != nil {
			return ts
		}
		return []*dml.Theme{themeOf(p.Masters[0])}
	})
}

// fit returns t with the ID of its style, "" for none. The cells returned set
// what the definition of the style does not give them with the theme of the
// slide.
func (ts tableStyles) fit(t *model.Table) (*model.Table, string) {
	var defined model.TableIndex
	id := ""
	if d := ts.file.Named(t.Style); d != nil {
		defined, id = d.Index(ts.theme), d.ID
	}
	return model.FitSlideTable(t, &ts.own, ts.index.Looks(t).Cell, defined.Looks(t).Cell), id
}

// writeTable writes the table sh, of shape ID id, in a graphic frame: its
// style, its columns, alike across the frame or of their widths, and its
// rows, alike down the frame; a merged range as its first cell spanning its
// rows and columns, the others merged into it. Those of its first row and of
// its first column say what they span too, as PowerPoint wants them to.
func writeTable(x *xmlx.Writer, sh *model.Shape, id int, pl *pageLinks) {
	t, style := pl.tables.fit(sh.Table)
	cols, rows := int64(t.Columns()), int64(len(t.Cells))
	x.Start("p:graphicFrame")
	x.Start("p:nvGraphicFramePr")
	writeNonVisual(x, id, "Table "+strconv.Itoa(id-1), sh, pl)
	x.Raw(`<p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr>`)
	writeRole(x, sh, pl)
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
	x.Raw(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl>`)
	x.Start("a:tblPr")
	if style != "" {
		for _, part := range []struct {
			name string
			on   bool
		}{{"firstRow", t.Look.HeaderRow}, {"firstCol", t.Look.FirstColumn}, {"lastRow", t.Look.TotalRow}, {"lastCol", t.Look.LastColumn},
			{"bandRow", t.Look.BandedRows}, {"bandCol", t.Look.BandedColumns}} {
			if part.on {
				x.Attr(part.name, "1")
			}
		}
		x.Leaf("a:tableStyleId", style)
	}
	x.End()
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
			cell, m := &t.Cells[r][c], t.Span(r, c)
			x.Start("a:tc")
			if n := m.Bottom - m.Top + 1; n > 1 && r == m.Top {
				x.AttrInt("rowSpan", int64(n))
			}
			if n := m.Right - m.Left + 1; n > 1 && c == m.Left {
				x.AttrInt("gridSpan", int64(n))
			}
			if c > m.Left {
				x.Attr("hMerge", "1")
			}
			if r > m.Top {
				x.Attr("vMerge", "1")
			}
			if r > m.Top || c > m.Left {
				x.Raw(`<a:txBody><a:bodyPr/><a:lstStyle/><a:p/></a:txBody><a:tcPr/>`)
				x.End()
				continue
			}
			x.Raw(`<a:txBody><a:bodyPr/><a:lstStyle/>`)
			for _, p := range cell.Paragraphs {
				dml.WriteParagraph(x, p, pl.text)
			}
			if len(cell.Paragraphs) == 0 {
				x.Raw(`<a:p/>`) // a text body holds a paragraph at least
			}
			x.Raw(`</a:txBody>`)
			x.Start("a:tcPr")
			// The lines of a merged range are those of its first column, and of
			// its first row: the cells across give the others.
			for _, line := range [...]struct {
				name   string
				border model.Opt[model.Border]
			}{{"a:lnL", cell.Left}, {"a:lnR", t.Cells[r][m.Right].Right}, {"a:lnT", cell.Top}, {"a:lnB", t.Cells[m.Bottom][c].Bottom}} {
				if line.border.Set || style == "" { // PowerPoint draws the lines nothing sets
					dml.WriteBorder(x, line.name, line.border.Value)
				}
			}
			if cell.Fill.Set {
				dml.WriteCellFill(x, cell.Fill.Value)
			}
			x.End()
			x.End()
		}
		x.End()
	}
	x.Raw(`</a:tbl></a:graphicData></a:graphic>`)
	x.End()
}
