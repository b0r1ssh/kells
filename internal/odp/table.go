package odp

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// tableStyles names the automatic styles of the tables of a presentation,
// as Impress writes them: those of their columns, co1..., and rows, ro1...,
// by size, and the looks of their cells, ce1..., each once.
type tableStyles struct {
	templates []*template // of the table styles
	tables    map[*model.Table]*writtenTable
	columns   map[int64]string
	colOf     []int64
	rows      map[int64]string
	rowOf     []int64
	cells     map[cellLook]string
	cellOf    []cellLook
}

// writtenTable is a table as it is written: its cells set what the template
// it names, "" for none, does not give them.
type writtenTable struct {
	*model.Table
	template *template // without a name for none
	looks    *model.TableLooks
	cells    [][]string // the names of the styles of the cells, "" for none
}

// cellLook is what the style of a cell sets: its fill and, when it is lined,
// its sides, top, left, bottom and right. Impress gives none to those a lined
// style does not name.
type cellLook struct {
	over  bool // over the style of a part of a template
	fill  model.Opt[model.CellFill]
	lined bool
	sides [4]model.Border
}

func tableStylesOf(p *model.Presentation) *tableStyles {
	ts := &tableStyles{tables: map[*model.Table]*writtenTable{},
		columns: map[int64]string{}, rows: map[int64]string{}, cells: map[cellLook]string{}}
	index := p.TableStyles.SlideIndex()
	templates := map[*model.TableStyle]*template{}
	for _, s := range p.TableStyles {
		if index.Style(s.Name) == s {
			templates[s] = templateOf(s, index)
			ts.templates = append(ts.templates, templates[s])
		}
	}
	for _, s := range p.Slides {
		for sh := range model.AllShapes(s.Shapes) {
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
			looks, tt := index.Looks(t), &template{}
			if style := index.Style(t.Style); style != nil {
				tt = templates[style]
			}
			w := &writtenTable{template: tt, looks: looks, cells: make([][]string, len(t.Cells))}
			ts.tables[t] = w
			w.Table = model.FitSlideTable(t, p.Theme, looks.Cell, func(row, col int) model.CellLook {
				m := looks.Span(row, col)
				return tt.looks[partOf(t, m.Top, m.Left, &tt.has)].In(m, row, col)
			})
			for r := range t.Cells {
				w.cells[r] = make([]string, len(t.Cells[r]))
				for c := range t.Cells[r] {
					m := looks.Span(r, c)
					if r != m.Top || c != m.Left {
						continue // covered by another
					}
					if l := w.lookOf(m); l != (cellLook{over: true}) {
						if ts.cells[l] == "" {
							ts.cellOf = append(ts.cellOf, l)
							ts.cells[l] = "ce" + strconv.Itoa(len(ts.cellOf))
						}
						w.cells[r][c] = ts.cells[l]
					}
				}
			}
		}
	}
	return ts
}

func (ts *tableStyles) empty() bool { return len(ts.tables) == 0 }

// lookOf returns what the style of the cells m, one alone or a merged range,
// sets: all of their look, or over the template what this one does not give
// them, with its lines on the other sides of those that set one. A merged
// range whose lines differ along a side has none there, for those of the
// cells across to show, which all set theirs.
func (w *writtenTable) lookOf(m model.CellRange) cellLook {
	l := cellLook{over: w.template.name != "", fill: w.Cells[m.Top][m.Left].Fill}
	if !l.over {
		l.fill.Set, l.lined = true, true
	}
	sides := w.template.looks[partOf(w.Table, m.Top, m.Left, &w.template.has)].Sides
	for i := range sides {
		if side, alike := w.Side(m, i); side.Set || !alike {
			sides[i], l.lined = side.Value, true
		}
	}
	if l.lined {
		l.sides = sides
	}
	return l
}

// flagNames are the attributes of a table that show the parts of its template,
// and lookFlags what the look of a table has for each.
var flagNames = [...]string{"use-first-row-styles", "use-last-row-styles", "use-first-column-styles",
	"use-last-column-styles", "use-banding-rows-styles", "use-banding-columns-styles"}

func lookFlags(l *model.TableLook) [len(flagNames)]*bool {
	return [...]*bool{&l.HeaderRow, &l.TotalRow, &l.FirstColumn, &l.LastColumn, &l.BandedRows, &l.BandedColumns}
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

// write writes the styles of the columns, the rows and the cells, of a
// presentation of theme t.
func (ts *tableStyles) write(x *xmlx.Writer, t *model.Theme) {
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
		writeCellStyle(x, t, ts.cells[l], l, model.ParagraphFormat{}, model.RunFormat{})
	}
}

// writeCellStyle writes the style of table cells called name, of a presentation
// of theme t: their look l, and the formats of their text. But over that of a
// template, it has the margins of PowerPoint, 0.1 inch on either side and 0.05
// inch above and below, and the text from the top.
func writeCellStyle(x *xmlx.Writer, t *model.Theme, name string, l cellLook, para model.ParagraphFormat, run model.RunFormat) {
	x.Start("style:style")
	x.Attr("style:name", name)
	x.Attr("style:family", "table-cell")
	if l.fill.Set || !l.over {
		x.Start("loext:graphic-properties")
		if f := l.fill.Value; f.Filled {
			x.Attr("draw:fill", "solid")
			x.Attr("draw:fill-color", odf.Color(f.Color))
			if f.Transparency > 0 || l.over { // that of the template goes on otherwise
				x.Attr("draw:opacity", odf.Opacity(f.Transparency))
			}
		} else {
			x.Attr("draw:fill", "none")
		}
		if !l.over {
			x.Attr("draw:textarea-vertical-align", "top")
			x.Attr("fo:padding-top", "0.127cm")
			x.Attr("fo:padding-bottom", "0.127cm")
			x.Attr("fo:padding-left", "0.254cm")
			x.Attr("fo:padding-right", "0.254cm")
		}
		if f := l.fill.Value; f.Filled {
			odf.WriteLink(x, "fill", f.Color)
		}
		x.End()
	}
	var borders []string
	if l.lined {
		for i, side := range []string{"top", "left", "bottom", "right"} {
			line := "none"
			if b := l.sides[i]; b.Style != model.NoBorder {
				line = borderLines[b.Style] + " " + odf.Color(b.Color)
			}
			borders = append(borders, "fo:border-"+side, line)
		}
	}
	if borders != nil || para != (model.ParagraphFormat{}) {
		odf.StartParagraphProperties(x, para, borders...)
		odf.WriteBorderLinks(x, l.sides)
		x.End()
	}
	if run != (model.RunFormat{}) {
		odf.WriteTextProperties(x, t, run)
	}
	x.End()
}

// writeTable writes the table sh in a frame: the template it names and the
// parts of it that show, its columns and rows, a merged range as its first
// cell spanning the cells ODF then covers; events writes its event
// listeners. A hidden one is in a group, which LibreOffice hides, not tables.
func (ts *tableStyles) writeTable(x *xmlx.Writer, sh *model.Shape, styles *odf.Styles, graphics *odf.Graphics, events func()) {
	t := ts.tables[sh.Table]
	f := sh.Frame
	if sh.Hidden {
		x.Start("draw:g")
		odf.WriteHidden(x, sh)
		defer x.End()
	}
	x.Start("draw:frame")
	x.Attr("draw:style-name", graphics.Name(sh))
	odf.WriteHidden(x, sh)
	x.Attr("svg:x", odf.Length(f.X))
	x.Attr("svg:y", odf.Length(f.Y))
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Start("table:table")
	if t.template.name != "" {
		x.Attr("table:template-name", t.template.name)
		for i, on := range lookFlags(&t.Look) {
			if *on {
				x.Attr("table:"+flagNames[i], "true")
			}
		}
	}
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
			m := t.looks.Span(r, c)
			if r != m.Top || c != m.Left {
				x.Raw(`<table:covered-table-cell/>`)
				continue
			}
			x.Start("table:table-cell")
			if name := t.cells[r][c]; name != "" {
				x.Attr("table:style-name", name)
			}
			if n := m.Right - m.Left + 1; n > 1 {
				x.AttrInt("table:number-columns-spanned", int64(n))
			}
			if n := m.Bottom - m.Top + 1; n > 1 {
				x.AttrInt("table:number-rows-spanned", int64(n))
			}
			for _, p := range t.Cells[r][c].Paragraphs {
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
	events()
	odf.WriteDesc(x, sh)
	x.End()
}
