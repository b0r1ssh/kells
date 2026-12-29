package ods

import (
	"encoding/xml"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// maxFormula is the longest formula the reader translates, in bytes: one
// Excel can read takes less, even as OpenFormula writes it.
const maxFormula = 8 * formula.MaxLength

// looks are what the styles of tables, columns and rows set: the sheets
// hidden and the colors of their tabs, the widths, and the heights that
// do not follow the content.
type looks struct {
	hidden  map[string]bool
	tabs    map[string]model.Color
	widths  map[string]int64
	heights map[string]int64
}

func newLooks() looks {
	return looks{hidden: map[string]bool{}, tabs: map[string]model.Color{}, widths: map[string]int64{}, heights: map[string]int64{}}
}

// read reads the style called n of a table, a column or a row.
func (l *looks) read(x *xmlx.Reader, n string) error {
	size := func(v string, limit int64) int64 {
		s, ok := odf.ParseLength(v)
		if !ok || s <= 0 {
			return 0
		}
		return min(s, limit)
	}
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "table-properties"):
			if attr(se, odf.NSTable, "display") == "false" {
				l.hidden[n] = true
			}
			for _, ns := range []string{nsTableOOo, odf.NSTable} { // LibreOffice, then ODF 1.3
				if c, ok := odf.ParseColor(attr(se, ns, "tab-color")); ok {
					l.tabs[n] = c
					break
				}
			}
		case name(odf.NSStyle, "table-column-properties"):
			l.widths[n] = size(attr(se, odf.NSStyle, "column-width"), model.MaxColumnWidth)
		case name(odf.NSStyle, "table-row-properties"):
			if attr(se, odf.NSStyle, "use-optimal-row-height") == "false" {
				l.heights[n] = size(attr(se, odf.NSStyle, "row-height"), model.MaxRowHeight)
			}
		}
		return nil
	})
}

// hides reports whether se, a column or a row, is hidden: collapsed, or
// filtered out.
func hides(se xml.StartElement) bool {
	v := attr(se, odf.NSTable, "visibility")
	return v == "collapse" || v == "filter"
}

// libreOfficeWidth reports whether w is the width LibreOffice gives the
// columns no one changed, 1280 twips, 2.258 cm, as its versions round it.
func libreOfficeWidth(w int64) bool { return w >= 810000 && w <= 818000 }

// settle ends the reading of the table t, of rows rows: the ranges of sh in
// order, its columns, and the borders of its merged ranges. LibreOffice, as
// kells, gives a width to every column of a sheet, those no one changed being
// of the style of the columns up to its end: the width of Excel, which the
// model leaves out, or its own, which those that hold something take.
func (t *table) settle(r *reader, sh *model.Sheet, rows int) {
	sh.Settle()
	rest := span{start: -1}
	if n := len(t.columns); n > 0 && t.spans(t.columns[n-1].end) {
		rest = t.columns[n-1]
	}
	for _, s := range t.columns {
		c := model.Column{Width: s.width, Hidden: s.hidden, Format: r.styles.id(r.wb, s.style, &model.Cell{})}
		if s.look == rest.look && model.IsExcelWidth(rest.width) {
			c.Width = 0
		}
		if s.start == rest.start && c == (model.Column{Width: c.Width}) && libreOfficeWidth(c.Width) {
			t.width, c.Width = c.Width, 0
		}
		if c == (model.Column{}) {
			continue
		}
		for c.Index = s.start; c.Index < min(s.end, maxColumns) && *t.entries > 0; c.Index++ {
			*t.entries--
			sh.Columns = append(sh.Columns, c)
		}
	}
	if !sheetEnd(rows, 1<<16, maxRows) {
		t.endColumns(sh, rows, r.styles.id(r.wb, "Default", &model.Cell{}))
	}
	t.spreadBorders(r.wb, sh)
}

// endColumns gives the formats of the columns of sh to the cells of its rows
// rows, for a file that has no more: the style of a column is that of the
// cells the file has, which LibreOffice chooses for most of them to need none
// of their own, and those below are of the format def, that of Default. The
// columns keep the formats that more cells would take than sh may hold yet.
func (t *table) endColumns(sh *model.Sheet, rows int, def uint32) {
	if len(sh.Columns) == 0 {
		return
	}
	var styled []model.CellRange // the runs of columns of a format of their own
	formatted := make([]bool, sh.Columns[len(sh.Columns)-1].Index+1)
	count := 0
	for _, c := range sh.Columns {
		if c.Format == def {
			continue
		}
		if n := len(styled); n > 0 && styled[n-1].Right == c.Index-1 {
			styled[n-1].Right++
		} else {
			styled = append(styled, model.CellRange{Left: c.Index, Right: c.Index})
		}
		formatted[c.Index] = true
		count++
	}
	if count == 0 {
		return
	}
	var bare []model.CellRange // where sh lacks cells
	missing, next := 0, 0
	lack := func(top, bottom, n int) { // n cells of each row
		if n == 0 || top > bottom || missing > t.budget {
			return
		}
		missing += (bottom - top + 1) * n
		for _, r := range styled {
			bare = append(bare, model.CellRange{Top: top, Left: r.Left, Bottom: bottom, Right: r.Right})
		}
	}
	for _, r := range sh.Rows {
		lack(next, r.Index-1, count)
		next = r.Index + 1
		if r.Format != 0 {
			continue // it holds its cells of another format than its own
		}
		n := count
		for _, c := range r.Cells {
			if c.Col < len(formatted) && formatted[c.Col] {
				n--
			}
		}
		lack(r.Index, r.Index, n)
	}
	lack(next, rows-1, count)
	if missing > t.budget {
		return
	}
	t.budget -= missing
	sh.TouchCells(bare)
	for i := range sh.Columns {
		sh.Columns[i].Format = def
	}
	sh.Columns = slices.DeleteFunc(sh.Columns, func(c model.Column) bool { return c == model.Column{Index: c.Index} })
}

// spreadBorders gives the borders of the merged ranges of sh to the cells
// at their edges, where the model has them, as Excel does: ods files state
// them all on the first cell of the range, the only one LibreOffice draws.
func (t *table) spreadBorders(wb *model.Workbook, sh *model.Sheet) {
	type edge struct {
		at     model.CellRange // the cells of the edge
		side   int             // in the order of sides
		border model.Border
	}
	var edges []edge
	var cells []model.CellRange
	for _, m := range sh.Merges {
		first := sh.Cell(m.Top, m.Left)
		if first == nil || first.Format == 0 {
			continue
		}
		f := wb.Format(first.Format)
		bounds := [4]model.CellRange{
			{Top: m.Top, Left: m.Left, Bottom: m.Top, Right: m.Right}, {Top: m.Bottom, Left: m.Left, Bottom: m.Bottom, Right: m.Right},
			{Top: m.Top, Left: m.Left, Bottom: m.Bottom, Right: m.Left}, {Top: m.Top, Left: m.Right, Bottom: m.Bottom, Right: m.Right},
		}
		for side, b := range sides(&f) {
			at := bounds[side]
			n := (at.Bottom - at.Top + 1) * (at.Right - at.Left + 1)
			if b.Style == model.NoBorder || n > t.budget {
				continue
			}
			t.budget -= n
			edges = append(edges, edge{at, side, *b})
			cells = append(cells, at)
			if at.Top > m.Top || at.Left > m.Left {
				*b = model.Border{} // not a border of the first cell itself
			}
		}
		first.Format = wb.FormatID(f)
	}
	sh.TouchCells(cells)
	for _, e := range edges {
		sh.EachCell(e.at, func(_ int, c *model.Cell) {
			f := wb.Format(c.Format)
			*sides(&f)[e.side] = e.border
			c.Format = wb.FormatID(f)
		})
	}
}

// spanned returns the merged range the cell se starts at column col of
// the row it is in, its top 0, and whether it starts one.
func spanned(se xml.StartElement, col int) (model.CellRange, bool) {
	m := model.CellRange{Left: col,
		Bottom: repeated(se, "number-rows-spanned") - 1, Right: min(col+repeated(se, "number-columns-spanned"), maxColumns) - 1}
	return m, m.Bottom > 0 || m.Right > col
}

// setFormula makes c, a cell that holds the value of the formula of se,
// hold the formula, in the syntax of Excel, with the value as its result,
// and returns the range of the results of an array formula, its top 0. It
// leaves the value of a formula Excel cannot read.
func setFormula(c *model.Cell, se xml.StartElement, col int) (array model.CellRange, isArray bool) {
	f := attr(se, odf.NSTable, "formula")
	if f == "" || len(f) > maxFormula {
		return array, false
	}
	text, err := formula.Check(formula.FromODF(f))
	if err != nil {
		return array, false
	}
	_, across := xmlx.Attr(se, odf.NSTable, "number-matrix-columns-spanned")
	_, down := xmlx.Attr(se, odf.NSTable, "number-matrix-rows-spanned")
	isArray = across || down
	v := *c
	*c = model.Cell{Type: model.FormulaCell, Text: text}
	c.SetResult(v)
	return model.CellRange{
		Left: col, Right: min(col+repeated(se, "number-matrix-columns-spanned"), maxColumns) - 1,
		Bottom: repeated(se, "number-matrix-rows-spanned") - 1,
	}, isArray
}

// place returns r, read in a row of top 0, at row, within the sheet.
func place(r model.CellRange, row int) model.CellRange {
	r.Top, r.Bottom = row, min(row+r.Bottom, maxRows-1)
	return r
}

// readSettings reads settings.xml: the sheet active, by its name, and the
// frozen panes of each sheet.
func (r *reader) readSettings(x *xmlx.Reader) error {
	sheets := map[string]int{}
	for i, sh := range r.wb.Sheets {
		if _, ok := sheets[sh.Name]; !ok {
			sheets[sh.Name] = i
		}
	}
	var walk func() error
	walk = func() error {
		return x.Children(func(se xml.StartElement) error {
			switch n := attr(se, odf.NSConfig, "name"); {
			case se.Name == name(odf.NSConfig, "config-item") && n == "ActiveTable":
				v, err := x.Text()
				if i, ok := sheets[v]; ok {
					r.wb.Active = i
				} else if i, ok := sheets[strings.TrimSpace(v)]; ok {
					r.wb.Active = i
				}
				return err
			case se.Name == name(odf.NSConfig, "config-item-map-named") && n == "Tables":
				return x.Children(func(se xml.StartElement) error {
					v, _ := xmlx.Attr(se, odf.NSConfig, "name")
					if i, ok := sheets[v]; ok && se.Name == name(odf.NSConfig, "config-item-map-entry") {
						return readPanes(x, r.wb.Sheets[i])
					}
					return nil
				})
			}
			return walk()
		})
	}
	return walk()
}

// readPanes reads the settings of the view of sh: its frozen panes, of
// split mode 2, whose positions count columns and rows, and its zoom and
// grid, kept when they are not the usual ones.
func readPanes(x *xmlx.Reader, sh *model.Sheet) error {
	items := map[string]int{}
	var view strings.Builder
	usual := true
	err := x.Children(func(se xml.StartElement) error {
		switch n := attr(se, odf.NSConfig, "name"); n {
		case "ZoomType", "ZoomValue", "PageViewZoomValue", "ShowGrid":
			v, err := x.Text()
			v = strings.TrimSpace(v)
			usual = usual && (n != "ZoomValue" || v == "100") && (n != "ShowGrid" || v == "true")
			view.WriteString(`<config:config-item config:name="` + n + `" config:type="` + xmlx.Escape(attr(se, odf.NSConfig, "type")) + `">` + xmlx.Escape(v) + `</config:config-item>`)
			return err
		case "HorizontalSplitMode", "HorizontalSplitPosition", "VerticalSplitMode", "VerticalSplitPosition":
			v, err := x.Text()
			items[n], _ = strconv.Atoi(strings.TrimSpace(v)) // 0 for none
			return err
		}
		return nil
	})
	frozen := func(side string, limit int) int {
		if n := items[side+"SplitPosition"]; items[side+"SplitMode"] == 2 && n > 0 && n < limit {
			return n
		}
		return 0
	}
	sh.FrozenCols, sh.FrozenRows = frozen("Horizontal", maxColumns), frozen("Vertical", maxRows)
	if !usual {
		sh.Original = &model.Original{Format: formatName, Fragments: map[string][]byte{viewKey: []byte(view.String())}}
	}
	return err
}
