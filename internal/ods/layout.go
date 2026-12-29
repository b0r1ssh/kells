package ods

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsTableOOo = "http://openoffice.org/2009/table" // the tab colors of LibreOffice
)

// layoutStyles names the automatic styles of the tables, columns and rows
// of a workbook: ta1, co1 and ro1..., one per distinct look, co0 that of the
// columns of no width of their own and ro0 that of the rows of no height of
// their own in a sheet of drawings.
type layoutStyles struct {
	tables  map[tableLook]string
	tableOf []tableLook
	columns map[int64]string // by width, 0 for none
	colOf   []int64
	rows    map[int64]string // by height, 0 for none
	rowOf   []int64
}

// tableLook is what the style of a table sets: whether it shows, and the
// color of its tab.
type tableLook struct {
	hidden bool
	tab    model.Opt[model.Color]
}

func newLayoutStyles(sheets []*model.Sheet) *layoutStyles {
	ls := &layoutStyles{tables: map[tableLook]string{}, columns: map[int64]string{0: "co0"}, colOf: []int64{0}, rows: map[int64]string{}}
	for _, sh := range sheets {
		if l := (tableLook{sh.Hidden, sh.TabColor}); l != (tableLook{}) && ls.tables[l] == "" {
			ls.tableOf = append(ls.tableOf, l)
			ls.tables[l] = "ta" + strconv.Itoa(len(ls.tableOf))
		}
		for _, c := range sh.Columns {
			if ls.columns[c.Width] == "" {
				ls.columns[c.Width] = "co" + strconv.Itoa(len(ls.colOf))
				ls.colOf = append(ls.colOf, c.Width)
			}
		}
		if len(sh.Drawings) > 0 && ls.rows[0] == "" {
			ls.rows[0] = "ro0"
		}
		for _, r := range sh.Rows {
			if r.Height > 0 && ls.rows[r.Height] == "" {
				ls.rowOf = append(ls.rowOf, r.Height)
				ls.rows[r.Height] = "ro" + strconv.Itoa(len(ls.rowOf))
			}
		}
	}
	return ls
}

// tabColors reports whether a table style sets the color of a tab.
func (ls *layoutStyles) tabColors() bool {
	for _, l := range ls.tableOf {
		if l.tab.Set {
			return true
		}
	}
	return false
}

func (ls *layoutStyles) write(x *xmlx.Writer) {
	for _, l := range ls.tableOf {
		x.Start("style:style")
		x.Attr("style:name", ls.tables[l])
		x.Attr("style:family", "table")
		x.Start("style:table-properties")
		x.Attr("table:display", strconv.FormatBool(!l.hidden))
		if l.tab.Set {
			x.Attr("tableooo:tab-color", odf.Color(l.tab.Value))
		}
		x.End()
		x.End()
	}
	for _, w := range ls.colOf {
		x.Start("style:style")
		x.Attr("style:name", ls.columns[w])
		x.Attr("style:family", "table-column")
		x.Start("style:table-column-properties")
		x.Attr("style:column-width", odf.Length(cmp.Or(w, model.ExcelColumnWidth)))
		x.End()
		x.End()
	}
	row := func(height, stated int64) {
		x.Start("style:style")
		x.Attr("style:name", ls.rows[height])
		x.Attr("style:family", "table-row")
		x.Start("style:table-row-properties")
		x.Attr("style:row-height", odf.Length(stated))
		x.Attr("style:use-optimal-row-height", strconv.FormatBool(height == 0))
		x.End()
		x.End()
	}
	if ls.rows[0] != "" {
		row(0, model.ExcelRowHeight)
	}
	for _, h := range ls.rowOf {
		row(h, h)
	}
}

// writeSheet writes the table of sh: its columns, then its rows, the empty
// ones and the empty cells between those with values each written once
// with the number of times they repeat, merged cells spanning the others,
// which ODF then covers. ODF requires a column and a row in every table,
// even an empty one. names writes the names of the sheet, at its end.
func writeSheet(x *xmlx.Writer, sh *model.Sheet, styles *cellStyles, layout *layoutStyles, date1904 bool, d *drawings, names func()) {
	x.Start("table:table")
	x.Attr("table:name", sh.Name)
	if name := layout.tables[tableLook{sh.Hidden, sh.TabColor}]; name != "" {
		x.Attr("table:style-name", name)
	}
	inCells, fixed := d.anchorsOf(sh)
	if len(fixed) > 0 {
		x.Start("table:shapes")
		for _, s := range fixed {
			d.write(x, sh, s)
		}
		x.End()
	}
	anchorRows := slices.Sorted(maps.Keys(inCells))
	draw := func(s *model.Shape) { d.write(x, sh, s) }
	writeColumns(x, sh.Columns, styles, layout)
	rows, merges := sh.Rows, sh.Merges // those left to write
	var across []model.CellRange       // the merged ranges that cross the next row, by column
	next := 0                          // the next row to write
	// LibreOffice gives the format of a column to the cells the file lists:
	// rows then go up to the last column of a format, and to the last row.
	columns := 0
	for _, c := range sh.Columns {
		if c.Format != 0 {
			columns = c.Index + 1
		}
	}
	for len(rows) > 0 || len(merges) > 0 || len(across) > 0 || len(anchorRows) > 0 {
		// The next row that holds something, a drawing among them, or where
		// a merged range starts.
		at := math.MaxInt
		if len(rows) > 0 {
			at = rows[0].Index
		}
		if len(merges) > 0 {
			at = min(at, merges[0].Top)
		}
		if len(anchorRows) > 0 {
			at = min(at, anchorRows[0])
		}
		if at > next {
			// The rows between, alike: empty, or covered by ranges up to the
			// end of the first.
			end := at
			for _, m := range across {
				end = min(end, m.Bottom+1)
			}
			writeRow(x, next, end-next, columns, sh, nil, across, styles, layout, date1904, nil, nil)
			next = end
		} else {
			for len(merges) > 0 && merges[0].Top <= next {
				i := sort.Search(len(across), func(i int) bool { return across[i].Left > merges[0].Left })
				across = slices.Insert(across, i, merges[0])
				merges = merges[1:]
			}
			var row *model.Row
			if len(rows) > 0 && rows[0].Index <= next {
				row, rows = &rows[0], rows[1:]
			}
			var anchors map[int][]*model.Shape
			if len(anchorRows) > 0 && anchorRows[0] <= next {
				anchors, anchorRows = inCells[anchorRows[0]], anchorRows[1:]
			}
			writeRow(x, next, 1, columns, sh, row, across, styles, layout, date1904, anchors, draw)
			next++
		}
		across = slices.DeleteFunc(across, func(m model.CellRange) bool { return m.Bottom < next })
	}
	switch {
	case (columns > 0 || len(sh.Drawings) > 0) && next < maxRows:
		writeRow(x, next, maxRows-next, columns, sh, nil, nil, styles, layout, date1904, nil, nil)
	case next == 0:
		writeRow(x, 0, 1, 0, sh, nil, nil, styles, layout, date1904, nil, nil)
	}
	names()
	x.End()
}

// writeColumns writes the columns of a sheet, stated those of a width or a
// format of their own, or hidden: all those of the grid, as LibreOffice
// does, which would give those a file says no width of 2.258 cm, not the 64
// pixels of Excel. Those that follow each other alike are in one element.
func writeColumns(x *xmlx.Writer, stated []model.Column, styles *cellStyles, layout *layoutStyles) {
	var run model.Column // the look of those to write, from the column next
	n, next := 0, 0
	flush := func() {
		if n == 0 {
			return
		}
		x.Start("table:table-column")
		x.Attr("table:style-name", layout.columns[run.Width])
		if run.Hidden {
			x.Attr("table:visibility", "collapse")
		}
		if i := styles.add(&model.Cell{Format: run.Format}); i > 0 {
			x.Attr("table:default-cell-style-name", styles.names[i-1])
		}
		repeat(x, "table:number-columns-repeated", n)
		x.End()
	}
	add := func(look model.Column, count int) {
		if count == 0 {
			return
		}
		if look != run {
			flush()
			run, n = look, 0
		}
		n += count
		next += count
	}
	for _, c := range stated {
		add(model.Column{}, c.Index-next)
		c.Index = 0
		add(c, 1)
	}
	add(model.Column{}, maxColumns-next)
	flush()
}

// writeRow writes row i of sh, r, nil when it holds nothing, as n rows
// alike of columns cells at least: its cells, those of the merged ranges
// across it, by column, spanning or covered. All the rows of a sheet of
// drawings state a height, that of Excel for those of none, as LibreOffice
// would size the drawings with rows of 0.452 cm, not of 15 points.
func writeRow(x *xmlx.Writer, i, n, columns int, sh *model.Sheet, r *model.Row, across []model.CellRange, styles *cellStyles, layout *layoutStyles, date1904 bool,
	anchors map[int][]*model.Shape, draw func(s *model.Shape)) {
	x.Start("table:table-row")
	var cells []model.Cell
	height, hidden := int64(0), false
	if r != nil {
		cells, height, hidden = r.Cells, r.Height, r.Hidden
	}
	if height > 0 || len(sh.Drawings) > 0 {
		x.Attr("table:style-name", layout.rows[height])
	}
	if hidden {
		x.Attr("table:visibility", "collapse")
	}
	repeat(x, "table:number-rows-repeated", n)
	rowStyle := 0 // that of the cells the row does not hold, when it has one
	if r != nil {
		rowStyle = styles.add(&model.Cell{Format: r.Format})
	}
	next, k := 0, 0 // the next column to write, and the next cell
	anchorCols := slices.Sorted(maps.Keys(anchors))
	empty := func(element string, to int) {
		if to > next {
			x.Start(element)
			if rowStyle > 0 {
				x.Attr("table:style-name", styles.names[rowStyle-1])
			}
			repeat(x, "table:number-columns-repeated", to-next)
			x.End()
			next = to
		}
	}
	// gap writes the empty cells before column to, each that holds
	// drawings on its own.
	gap := func(element string, to int) {
		for _, a := range anchorCols {
			if a < next || a >= to {
				continue
			}
			empty(element, a)
			x.Start(element)
			if rowStyle > 0 {
				x.Attr("table:style-name", styles.names[rowStyle-1])
			}
			for _, s := range anchors[a] {
				draw(s)
			}
			x.End()
			next = a + 1
		}
		empty(element, to)
	}
	// write writes c, of the style of place style, spanning m when it starts
	// a merged range.
	write := func(element string, c *model.Cell, style int, m *model.CellRange) {
		if style == 0 && sh.Inherited(r, c.Col) != 0 {
			style = reset
		}
		var inside func()
		if shapes := anchors[c.Col]; len(shapes) > 0 {
			inside = func() {
				for _, s := range shapes {
					draw(s)
				}
			}
		}
		writeCell(x, element, c, style, styles, date1904, m, arrayAt(sh, i, c), inside)
		next = c.Col + 1
	}
	// cellsUpTo writes the cells before column to, covered or not.
	cellsUpTo := func(to int, element string) {
		for k < len(cells) && cells[k].Col < to {
			gap(element, cells[k].Col)
			write(element, &cells[k], styles.add(&cells[k]), nil)
			k++
		}
		gap(element, to)
	}
	for _, m := range across {
		cellsUpTo(m.Left, "table:table-cell")
		if i == m.Top {
			if k < len(cells) && cells[k].Col == m.Left {
				k++
			}
			c := mergedCell(sh, m)
			write("table:table-cell", c, styles.addMerged(sh, m, c), &m)
		}
		cellsUpTo(m.Right+1, "table:covered-table-cell")
	}
	for ; k < len(cells); k++ {
		gap("table:table-cell", cells[k].Col)
		write("table:table-cell", &cells[k], styles.add(&cells[k]), nil)
	}
	if rowStyle > 0 {
		columns = maxColumns // LibreOffice formats rows so
	}
	if n := len(anchorCols); n > 0 {
		columns = max(columns, anchorCols[n-1]+1)
	}
	gap("table:table-cell", columns)
	if next == 0 {
		x.Start("table:table-cell")
		x.End()
	}
	x.End()
}

// writeSettings writes settings.xml: the active sheet, and the frozen
// panes of the sheets, where LibreOffice keeps them. LibreOffice reads the
// prefix of the name of the set of view settings, ooo:view-settings, as a
// namespace, and skips the set when it is not declared.
func writeSettings(x *xmlx.Writer, sheets []*model.Sheet, active int) {
	item := func(name, typ, value string) {
		x.Start("config:config-item")
		x.Attr("config:name", name)
		x.Attr("config:type", typ)
		x.Text(value)
		x.End()
	}
	x.Start("office:document-settings")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:config", odf.NSConfig)
	x.Attr("xmlns:ooo", odf.NSOOo)
	x.Attr("office:version", odf.Version)
	x.Start("office:settings")
	x.Start("config:config-item-set")
	x.Attr("config:name", "ooo:view-settings")
	x.Start("config:config-item-map-indexed")
	x.Attr("config:name", "Views")
	x.Start("config:config-item-map-entry")
	item("ViewId", "string", "view1")
	x.Start("config:config-item-map-named")
	x.Attr("config:name", "Tables")
	for _, sh := range sheets {
		rows, cols := sh.FrozenRows, sh.FrozenCols
		if rows == 0 && cols == 0 && view(sh) == "" {
			continue
		}
		x.Start("config:config-item-map-entry")
		x.Attr("config:name", sh.Name)
		// Split mode 2 freezes; the split positions count columns and
		// rows; the active part is the one below and right of them.
		pane := "3"
		switch {
		case cols == 0:
			pane = "2"
		case rows == 0:
			pane = "1"
		}
		if cols > 0 {
			item("HorizontalSplitMode", "short", "2")
			item("HorizontalSplitPosition", "int", strconv.Itoa(cols))
			item("PositionRight", "int", strconv.Itoa(cols))
		}
		if rows > 0 {
			item("VerticalSplitMode", "short", "2")
			item("VerticalSplitPosition", "int", strconv.Itoa(rows))
			item("PositionBottom", "int", strconv.Itoa(rows))
		}
		if rows > 0 || cols > 0 {
			item("ActiveSplitRange", "short", pane)
		}
		x.Raw(view(sh))
		x.End()
	}
	x.End()
	item("ActiveTable", "string", sheets[active].Name)
	x.End()
	x.End()
	x.End()
	x.End()
	x.End()
}

// needsSettings reports whether a sheet other than the first is active, or
// a sheet has frozen panes, or a view kept.
func needsSettings(sheets []*model.Sheet, active int) bool {
	if active > 0 {
		return true
	}
	for _, sh := range sheets {
		if sh.FrozenRows > 0 || sh.FrozenCols > 0 || view(sh) != "" {
			return true
		}
	}
	return false
}

// arrayAt returns the range of the array formula c starts, in row i of
// sh, nil when it starts none.
func arrayAt(sh *model.Sheet, i int, c *model.Cell) *model.CellRange {
	if c.Type != model.FormulaCell {
		return nil
	}
	if a, ok := sh.ArrayAt(i, c.Col); ok {
		return &a
	}
	return nil
}
