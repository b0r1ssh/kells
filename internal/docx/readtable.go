package docx

import (
	"encoding/xml"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// borderKind returns the border style of a w:val and a w:sz, in eighths of
// a point, as the writer writes them: the nearest for the other lines.
func borderKind(val string, sz int64) model.BorderStyle {
	switch val {
	case "", "nil", "none":
		return model.NoBorder
	case "double", "triple", "thinThickSmallGap", "thickThinSmallGap", "thinThickMediumGap", "thickThinMediumGap",
		"thinThickLargeGap", "thickThinLargeGap", "thinThickThinSmallGap", "thinThickThinMediumGap", "thinThickThinLargeGap":
		return model.BorderDouble
	case "dashed", "dashSmallGap", "dotDash", "dotDotDash", "dashDotStroked":
		return model.BorderDashed
	case "dotted":
		return model.BorderDotted
	}
	return model.LineStyle(sz * model.Point / 8)
}

// readBorder reads a border of a cell or a table: none for an automatic
// color but black.
func (r *reader) readBorder(se xml.StartElement) model.Border {
	sz, _ := number(se, "sz")
	b := model.Border{Style: borderKind(attr(se, "val"), sz)}
	b.Color, _ = r.color(se, "color", linkOfColor)
	return b
}

// tableRow is a w:tr read: its cells, and whether it repeats at the top of
// each page its table goes on to.
type tableRow struct {
	cells  []tableCell
	header bool
}

// tableCell is a w:tc read: where it starts, how many columns it spans, its
// width, how it merges with the cells above, the borders and the fill it sets,
// and its paragraphs.
type tableCell struct {
	col, span  int
	width      tableWidth
	vMerge     string // "restart", "continue" or "" for none
	lines      [model.PartLines]model.Opt[model.Border]
	fill       model.Opt[model.CellFill]
	paragraphs []*model.Paragraph
}

// tableWidth is the width of a table, of a column or of a cell: a length, in
// EMU, or a share, of the text or of the table; zero when Word finds it.
type tableWidth struct{ length, share float64 }

// readWidth reads a w:tblW, a w:gridCol or a w:tcW.
func readWidth(se xml.StartElement) tableWidth {
	v, percent := strings.CutSuffix(strings.TrimSpace(attr(se, "w")), "%")
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || !(n > 0 && n < 1e6) {
		return tableWidth{}
	}
	switch kind := attr(se, "type"); {
	case percent:
		return tableWidth{share: n / 100}
	case kind == "pct":
		return tableWidth{share: n / 5000} // fiftieths of a percent
	case kind == "dxa" || kind == "":
		return tableWidth{length: n * model.Twip}
	}
	return tableWidth{}
}

// setWidths gives the columns of t, of rows, the widths of their cells, which
// Word takes before those of the grid, or those of the grid. The table is as
// wide as size says; as its columns when they are fixed, or when size says
// nothing, but no wider than the text then. The width of the text is known once
// the document is read.
func (r *reader) setWidths(t *model.Table, rows []tableRow, grid []float64, size tableWidth, fixed bool) {
	columns, shares := make([]float64, t.Columns()), make([]float64, t.Columns())
	for _, row := range rows {
		for _, tc := range row.cells {
			if tc.span == 1 && tc.col < len(columns) {
				columns[tc.col] = max(columns[tc.col], tc.width.length)
				shares[tc.col] = max(shares[tc.col], tc.width.share)
			}
		}
	}
	switch {
	case slices.Min(columns) > 0: // the cells state lengths
	case slices.Min(shares) > 0: // the cells state shares
		columns, fixed = shares, false
		if size == (tableWidth{}) {
			size.share = min(model.Sum(shares), 1)
		}
	case len(grid) != len(columns) || slices.Min(grid) <= 0:
		return
	case size == (tableWidth{}) && !fixed && model.Alike(grid):
		return // many programs write any grid, which Word does not follow
	default:
		columns = grid
	}
	total := int64(model.Sum(columns))
	switch {
	case size.share > 0:
		r.spread = append(r.spread, func(text int64) { t.Spread(columns, int64(size.share*float64(text)), text) })
	case fixed:
		t.SetWidths(columns, total)
	case size.length > 0:
		t.SetWidths(columns, int64(size.length))
	default:
		r.spread = append(r.spread, func(text int64) { t.Spread(columns, min(total, text), text) })
	}
}

// readTable reads a w:tbl: its grid, its rows and their cells, a cell
// spanning columns or continuing the cell above as a merged range. A table in
// a cell gives its paragraphs to the cell.
func (r *reader) readTable(x *xmlx.Reader) (*model.Table, error) {
	var grid []float64
	var size tableWidth
	fixed := false // its columns keep their widths, whatever they hold
	style, look := "", model.TableLookOf(defaultLook)
	var own model.PartFormat // the borders and the fill the table sets for all its cells
	var rows []tableRow
	// readRows reads a w:tr, or the rows of a content control or custom
	// XML around rows.
	var readRows func(se xml.StartElement) error
	readRows = func(se xml.StartElement) error {
		if se.Name == w("tr") {
			row, err := r.readRow(x)
			rows = append(rows, row)
			return err
		}
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case w("tr"), w("sdt"), w("sdtContent"), w("customXml"):
				return readRows(se)
			}
			return nil
		})
	}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("tblPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case w("tblLayout"):
					fixed = attr(se, "type") == "fixed"
				case w("tblW"):
					size = readWidth(se)
				case w("tblStyle"):
					style = r.tableNames[attr(se, "val")]
				case w("tblLook"):
					look = readLook(se)
				case w("tblBorders"):
					return r.readLines(x, &own.Lines)
				case w("shd"):
					own.Fill = r.readShade(se)
				}
				return nil
			})
		case w("tblGrid"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == w("gridCol") {
					grid = append(grid, readWidth(se).length)
				}
				return nil
			})
		case w("tr"), w("sdt"), w("customXml"):
			return readRows(se)
		}
		return nil
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	cols := len(grid)
	for _, row := range rows {
		if n := len(row.cells); n > 0 {
			cols = max(cols, row.cells[n-1].col+row.cells[n-1].span)
		}
	}
	if cols == 0 {
		return nil, nil
	}
	cols = min(cols, maxColumns)
	t := &model.Table{Cells: make([][]model.TableCell, len(rows)), Style: style, Look: look}
	for i, row := range rows {
		t.Cells[i] = make([]model.TableCell, cols)
		if row.header && t.HeaderRows == i {
			t.HeaderRows++
		}
	}
	r.setWidths(t, rows, grid, size, fixed)
	open := map[int]int{} // the merged range open in each column: its index in t.Merges
	for ri, row := range rows {
		for _, tc := range row.cells {
			if tc.col >= cols {
				continue
			}
			right := min(tc.col+tc.span, cols) - 1
			if tc.vMerge == "continue" {
				if mi, ok := open[tc.col]; ok {
					m := &t.Merges[mi]
					m.Bottom = ri
					t.SetSides(ri, tc.col, right, [4]model.Opt[model.Border](tc.lines[:4]), false)
					continue
				}
			}
			delete(open, tc.col)
			cell := &t.Cells[ri][tc.col]
			cell.Paragraphs, cell.Fill = tc.paragraphs, tc.fill
			t.SetSides(ri, tc.col, right, [4]model.Opt[model.Border](tc.lines[:4]), true)
			if right > tc.col || tc.vMerge == "restart" {
				t.Merges = append(t.Merges, model.CellRange{Top: ri, Left: tc.col, Bottom: ri, Right: right})
				if tc.vMerge == "restart" {
					open[tc.col] = len(t.Merges) - 1
				}
			}
		}
	}
	// A range that merges one cell is none.
	merges := t.Merges[:0]
	for _, m := range t.Merges {
		if m.Bottom > m.Top || m.Right > m.Left {
			merges = append(merges, m)
		}
	}
	t.Merges = merges
	if len(t.Merges) == 0 {
		t.Merges = nil
	}
	r.tableStyles.Settle(t, own)
	return t, nil
}

// maxColumns is the most columns a table read keeps, as Word allows.
const maxColumns = 63

// readRow reads a w:tr: its cells, in the columns of the grid they start
// at, after those the row skips, and whether it repeats.
func (r *reader) readRow(x *xmlx.Reader) (tableRow, error) {
	var row tableRow
	col := 0
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("trPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case w("gridBefore"):
					if v, ok := number(se, "val"); ok && v > 0 && v < maxColumns {
						col += int(v)
					}
				case w("tblHeader"):
					row.header = on(se)
				}
				return nil
			})
		case w("tc"):
			tc, err := r.readCell(x)
			if tc.span < 1 {
				tc.span = 1
			}
			tc.col, tc.span = col, min(tc.span, maxColumns)
			col += tc.span
			row.cells = append(row.cells, tc)
			return err
		case w("sdt"), w("sdtContent"), w("customXml"):
			held, err := r.readRow(x)
			for _, c := range held.cells {
				c.col = col
				col += c.span
				row.cells = append(row.cells, c)
			}
			return err
		}
		return nil
	})
	return row, err
}

// readCell reads a w:tc: its span, width, merge, borders and fill, and its
// paragraphs, those of the tables it holds included.
func (r *reader) readCell(x *xmlx.Reader) (tableCell, error) {
	tc := tableCell{span: 1}
	var blocks []model.Block
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("tcPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case w("gridSpan"):
					if v, ok := number(se, "val"); ok && v > 1 {
						tc.span = int(min(v, maxColumns))
					}
				case w("tcW"):
					tc.width = readWidth(se)
				case w("vMerge"):
					tc.vMerge = "continue"
					if attr(se, "val") == "restart" {
						tc.vMerge = "restart"
					}
				case w("tcBorders"):
					return r.readLines(x, &tc.lines)
				case w("shd"):
					tc.fill = r.readShade(se)
				}
				return nil
			})
		case w("p"), w("tbl"), w("sdt"), w("customXml"):
			return r.readBlock(x, se, &blocks)
		}
		return nil
	})
	r.breaker.End(&blocks)
	tc.paragraphs = model.FlatParagraphs(blocks)
	// A cell holds a paragraph at least: an empty one alone is none.
	if len(tc.paragraphs) == 1 && isEmpty(tc.paragraphs[0]) {
		tc.paragraphs = nil
	}
	return tc, err
}
