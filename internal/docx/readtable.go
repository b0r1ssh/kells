package docx

import (
	"encoding/xml"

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
	switch {
	case sz <= 8:
		return model.BorderThin
	case sz <= 14:
		return model.BorderMedium
	}
	return model.BorderThick
}

// readBorder reads a border of a cell or a table: none for an automatic
// color but black.
func readBorder(se xml.StartElement) model.Border {
	sz, _ := number(se, "sz")
	b := model.Border{Style: borderKind(attr(se, "val"), sz)}
	if c, ok := model.ParseHex(attr(se, "color")); ok {
		b.Color = c
	}
	return b
}

// readBorders reads the borders of a w:tcBorders or a w:tblBorders: top,
// left, bottom, right, and those inside, between rows and columns.
func readBorders(x *xmlx.Reader) (sides [4]model.Border, inside [2]model.Border, set [6]bool, err error) {
	err = x.Children(func(se xml.StartElement) error {
		i := map[string]int{"top": 0, "left": 1, "start": 1, "bottom": 2, "right": 3, "end": 3, "insideH": 4, "insideV": 5}
		n, ok := i[se.Name.Local]
		if !ok || se.Name.Space != nsW {
			return nil
		}
		set[n] = true
		if n < 4 {
			sides[n] = readBorder(se)
		} else {
			inside[n-4] = readBorder(se)
		}
		return nil
	})
	return sides, inside, set, err
}

// tableCell is a w:tc read: where it starts, how many columns it spans,
// how it merges with the cells above, its borders, fill and paragraphs.
type tableCell struct {
	col, span  int
	vMerge     string // "restart", "continue" or "" for none
	borders    [4]model.Border
	set        [4]bool
	fill       model.Opt[model.Color]
	paragraphs []*model.Paragraph
}

// readTable reads a w:tbl: its grid, its rows and their cells, a cell
// spanning columns or continuing the cell above as a merged range. A table
// of fixed widths keeps them; one spread over the text, none. A table in a
// cell gives its paragraphs to the cell.
func (r *reader) readTable(x *xmlx.Reader) (*model.Table, error) {
	var grid []int64
	fixed := false
	var tblSides [4]model.Border
	var tblInside [2]model.Border
	var tblSet [6]bool
	var rows [][]tableCell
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
					fixed = fixed || attr(se, "type") == "fixed"
				case w("tblW"):
					fixed = fixed || attr(se, "type") == "dxa"
				case w("tblBorders"):
					var err error
					tblSides, tblInside, tblSet, err = readBorders(x)
					return err
				}
				return nil
			})
		case w("tblGrid"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == w("gridCol") {
					v, _ := number(se, "w")
					grid = append(grid, max(v, 0))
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
		if n := len(row); n > 0 {
			cols = max(cols, row[n-1].col+row[n-1].span)
		}
	}
	if cols == 0 {
		return nil, nil
	}
	cols = min(cols, maxColumns)
	t := &model.Table{Cells: make([][]model.TableCell, len(rows))}
	for i := range t.Cells {
		t.Cells[i] = make([]model.TableCell, cols)
	}
	if fixed && len(grid) == cols {
		t.ColumnWidths = make([]int64, cols)
		for i, g := range grid {
			t.ColumnWidths[i] = g * model.Twip
		}
	}
	// The borders of the table, for the cells that set none.
	edge := func(r, c, side int) model.Border {
		switch {
		case side == 0 && r == 0, side == 2 && r == len(rows)-1, side == 1 && c == 0, side == 3 && c == cols-1:
			if tblSet[side] {
				return tblSides[side]
			}
		case side == 0 || side == 2:
			if tblSet[4] {
				return tblInside[0]
			}
		default:
			if tblSet[5] {
				return tblInside[1]
			}
		}
		return model.Border{}
	}
	open := map[int]int{} // the merged range open in each column: its index in t.Merges
	for ri, row := range rows {
		for _, tc := range row {
			if tc.col >= cols {
				continue
			}
			right := min(tc.col+tc.span, cols) - 1
			if tc.vMerge == "continue" {
				if mi, ok := open[tc.col]; ok {
					m := &t.Merges[mi]
					m.Bottom = ri
					r.cellBorders(t, ri, tc, right, edge, false)
					continue
				}
			}
			delete(open, tc.col)
			cell := &t.Cells[ri][tc.col]
			cell.Paragraphs, cell.Fill = tc.paragraphs, tc.fill
			r.cellBorders(t, ri, tc, right, edge, true)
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
	return t, nil
}

// maxColumns is the most columns a table read keeps, as Word allows.
const maxColumns = 63

// cellBorders gives the cells of row ri that tc covers its borders: the
// left of its first column, the right of its last, and the top and bottom
// of its row in each; a cell that sets none of a side takes that of the
// table. top tells the first row of a merged range, which has a top.
func (r *reader) cellBorders(t *model.Table, ri int, tc tableCell, right int, edge func(r, c, side int) model.Border, top bool) {
	side := func(i, c int) model.Border {
		if tc.set[i] {
			return tc.borders[i]
		}
		return edge(ri, c, i)
	}
	first, last := &t.Cells[ri][tc.col], &t.Cells[ri][right]
	first.Left, last.Right = side(1, tc.col), side(3, right)
	for c := tc.col; c <= right; c++ {
		if top {
			t.Cells[ri][c].Top = side(0, c)
		}
		t.Cells[ri][c].Bottom = side(2, c)
	}
	if !top && ri > 0 {
		// The row above, of the same range, has no bottom inside it.
		for c := tc.col; c <= right; c++ {
			t.Cells[ri-1][c].Bottom = model.Border{}
		}
	}
}

// readRow reads a w:tr: its cells, in the columns of the grid they start
// at, after those the row skips.
func (r *reader) readRow(x *xmlx.Reader) ([]tableCell, error) {
	var row []tableCell
	col := 0
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("trPr"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == w("gridBefore") {
					if v, ok := number(se, "val"); ok && v > 0 && v < maxColumns {
						col += int(v)
					}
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
			row = append(row, tc)
			return err
		case w("sdt"), w("sdtContent"), w("customXml"):
			cells, err := r.readRow(x)
			for _, c := range cells {
				c.col = col
				col += c.span
				row = append(row, c)
			}
			return err
		}
		return nil
	})
	return row, err
}

// readCell reads a w:tc: its span, merge, borders and fill, and its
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
				case w("vMerge"):
					tc.vMerge = "continue"
					if attr(se, "val") == "restart" {
						tc.vMerge = "restart"
					}
				case w("tcBorders"):
					sides, _, set, err := readBorders(x)
					tc.borders = sides
					copy(tc.set[:], set[:4])
					return err
				case w("shd"):
					if c, ok := model.ParseHex(attr(se, "fill")); ok {
						tc.fill = model.Some(c)
					}
				}
				return nil
			})
		case w("p"), w("tbl"), w("sdt"), w("customXml"):
			return r.readBlock(x, se, &blocks)
		}
		return nil
	})
	r.breaker.End(&blocks)
	model.BlockParagraphs(blocks, func(p *model.Paragraph) { tc.paragraphs = append(tc.paragraphs, p) })
	// A cell holds a paragraph at least: an empty one alone is none.
	if len(tc.paragraphs) == 1 && isEmpty(tc.paragraphs[0]) {
		tc.paragraphs = nil
	}
	return tc, err
}
