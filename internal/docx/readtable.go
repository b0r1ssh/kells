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

// tableRow is a w:tr read: its cells, and whether it repeats at the top of
// each page its table goes on to.
type tableRow struct {
	cells  []tableCell
	header bool
}

// tableCell is a w:tc read: where it starts, how many columns it spans,
// how it merges with the cells above, the borders and the fill it sets, and
// its paragraphs.
type tableCell struct {
	col, span  int
	vMerge     string // "restart", "continue" or "" for none
	lines      [model.PartLines]model.Opt[model.Border]
	fill       model.Opt[model.Color]
	noFill     bool
	paragraphs []*model.Paragraph
}

// readTable reads a w:tbl: its grid, its rows and their cells, a cell
// spanning columns or continuing the cell above as a merged range. A table
// of fixed widths keeps them; one spread over the text, none. A table in a
// cell gives its paragraphs to the cell.
func (r *reader) readTable(x *xmlx.Reader) (*model.Table, error) {
	var grid []int64
	fixed := false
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
					fixed = fixed || attr(se, "type") == "fixed"
				case w("tblW"):
					fixed = fixed || attr(se, "type") == "dxa"
				case w("tblStyle"):
					style = r.tableNames[attr(se, "val")]
				case w("tblLook"):
					look = readLook(se)
				case w("tblBorders"):
					return readLines(x, &own.Lines)
				case w("shd"):
					own.Fill, own.NoFill = readShade(se)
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
	if fixed && len(grid) == cols {
		t.ColumnWidths = make([]int64, cols)
		for i, g := range grid {
			t.ColumnWidths[i] = g * model.Twip
		}
	}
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
			cell.Paragraphs, cell.Fill, cell.NoFill = tc.paragraphs, tc.fill, tc.noFill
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
					return readLines(x, &tc.lines)
				case w("shd"):
					tc.fill, tc.noFill = readShade(se)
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
