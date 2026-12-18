package odt

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// maxColumns and maxRepeat bound what a table read holds: Word takes 63
// columns, and a repeated row or cell stands for at most so many.
const (
	maxColumns = 63
	maxRepeat  = 1024
)

// dropSeparators returns blocks without the empty paragraphs between two
// tables, which the writer adds back, as Word joins tables that follow
// each other.
func dropSeparators(blocks []model.Block) []model.Block {
	out := blocks[:0]
	for i, b := range blocks {
		if p, ok := b.(*model.Paragraph); ok && i > 0 && i+1 < len(blocks) && isEmpty(p) {
			_, after := blocks[i-1].(*model.Table)
			_, before := blocks[i+1].(*model.Table)
			if after && before {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// isEmpty reports whether p is a paragraph without text nor anything set.
func isEmpty(p *model.Paragraph) bool {
	return len(p.Runs) == 0 && p.Style == "" && p.List == nil && p.Format == (model.ParagraphFormat{})
}

// tableCell is a table:table-cell read: where it starts, the columns and
// rows it spans, its style and paragraphs.
type tableCell struct {
	col, span, rows int
	style           string
	paragraphs      []*model.Paragraph
}

// repeated returns the attribute local of se as a count of repetitions, 1
// when it is none, at most maxRepeat.
func repeated(se xml.StartElement, local string) int {
	n, err := strconv.Atoi(attr(se, odf.NSTable, local))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, maxRepeat)
}

// readTable reads a table:table, se: its columns, its rows and their
// cells, a cell spanning others as a merged range. A table aligned other
// than on the margins keeps the widths of its columns.
func (r *reader) readTable(x *xmlx.Reader, se xml.StartElement) (*model.Table, error) {
	var columns []string
	var rows [][]tableCell
	var read func() error
	read = func() error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name.Space != odf.NSTable {
				return nil
			}
			switch se.Name.Local {
			case "table-column":
				for range repeated(se, "number-columns-repeated") {
					if len(columns) < maxColumns {
						columns = append(columns, attr(se, odf.NSTable, "style-name"))
					}
				}
			case "table-columns", "table-header-columns", "table-column-group",
				"table-rows", "table-header-rows", "table-row-group":
				return read()
			case "table-row":
				row, err := r.readRow(x)
				for range repeated(se, "number-rows-repeated") {
					if len(rows) < maxRepeat {
						rows = append(rows, row)
					}
				}
				return err
			}
			return nil
		})
	}
	if err := read(); err != nil || len(rows) == 0 {
		return nil, err
	}
	cols := len(columns)
	for _, row := range rows {
		if n := len(row); n > 0 {
			cols = max(cols, row[n-1].col+row[n-1].span)
		}
	}
	cols = min(cols, maxColumns)
	if cols == 0 {
		return nil, nil
	}
	t := &model.Table{Cells: make([][]model.TableCell, len(rows))}
	for i := range t.Cells {
		t.Cells[i] = make([]model.TableCell, cols)
	}
	if r.tableAligns[attr(se, odf.NSTable, "style-name")] != "margins" && len(columns) == cols {
		widths := make([]int64, cols)
		for i, c := range columns {
			if widths[i] = r.columns[c]; widths[i] <= 0 {
				widths = nil
				break
			}
		}
		t.ColumnWidths = widths
	}
	for ri, row := range rows {
		for _, tc := range row {
			if tc.col >= cols {
				continue
			}
			m := model.CellRange{Top: ri, Left: tc.col, Bottom: min(ri+tc.rows, len(rows)) - 1, Right: min(tc.col+tc.span, cols) - 1}
			first := &t.Cells[ri][tc.col]
			first.Paragraphs = tc.paragraphs
			if c := r.cells[tc.style]; c != nil {
				first.Fill = c.fill
				first.Top, first.Left = c.borders[0], c.borders[1]
				t.Cells[m.Bottom][m.Left].Bottom = c.borders[2]
				t.Cells[m.Top][m.Right].Right = c.borders[3]
			}
			if m.Bottom > m.Top || m.Right > m.Left {
				t.Merges = append(t.Merges, m)
			}
		}
	}
	return t, nil
}

// readRow reads a table:table-row: its cells, in the columns they start
// at, those covered skipped.
func (r *reader) readRow(x *xmlx.Reader) ([]tableCell, error) {
	var row []tableCell
	col := 0
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSTable, "covered-table-cell"):
			col += repeated(se, "number-columns-repeated")
		case name(odf.NSTable, "table-cell"):
			tc := tableCell{
				col: col, style: attr(se, odf.NSTable, "style-name"),
				span: repeated(se, "number-columns-spanned"), rows: repeated(se, "number-rows-spanned"),
			}
			var blocks []model.Block
			if err := r.readBlocks(x, &blocks, nil, 0, 0); err != nil {
				return err
			}
			model.BlockParagraphs(blocks, func(p *model.Paragraph) { tc.paragraphs = append(tc.paragraphs, p) })
			// A cell holds a paragraph at least: an empty one alone is none.
			if len(tc.paragraphs) == 1 && isEmpty(tc.paragraphs[0]) {
				tc.paragraphs = nil
			}
			// The columns a cell spans hold covered cells, which come next.
			for range repeated(se, "number-columns-repeated") {
				if col < maxColumns {
					c := tc
					c.col = col
					row = append(row, c)
				}
				col++
			}
		}
		return nil
	})
	return row, err
}

// readFrame reads a draw:frame of a paragraph, se: a picture as a
// character or anchored to the paragraph, at its place, with its wrap,
// border and description, its picture held or linked; nil for another
// frame, as a text box, or a picture of a format kells does not take.
func (r *reader) readFrame(x *xmlx.Reader, se xml.StartElement) (*model.Shape, error) {
	length := func(local string) int64 {
		v, _ := odf.ParseLength(attr(se, odf.NSSVG, local))
		return v
	}
	s := &model.Shape{Kind: model.PictureShape, Frame: model.Rect{Width: max(length("width"), 0), Height: max(length("height"), 0)}}
	if attr(se, odf.NSText, "anchor-type") != "as-char" {
		s.Frame.X, s.Frame.Y = length("x"), length("y")
		s.Wrap = model.WrapTopBottom
		if f := r.frames[attr(se, odf.NSDraw, "style-name")]; f != nil {
			switch f.wrap {
			case "run-through":
				s.Wrap = model.WrapInFront
				if f.runThrough == "background" {
					s.Wrap = model.WrapBehind
				}
			case "parallel", "left", "right", "dynamic", "biggest":
				s.Wrap = model.WrapSquare
			}
		}
	}
	if f := r.frames[attr(se, odf.NSDraw, "style-name")]; f != nil && f.hasBorder {
		s.HasLine, s.Line, s.LineWidth = true, f.border.Color, f.borderWidth
	}
	picture := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSDraw, "image"):
			if picture {
				return nil
			}
			href := strings.TrimPrefix(attr(se, odf.NSXLink, "href"), "./")
			if href != "" && r.zr.File(href) != nil {
				data, err := r.zr.ReadFile(href)
				if err != nil {
					return err
				}
				if pic, err := model.DecodePicture(data); err == nil {
					s.Picture, picture = pic, true
				}
			} else if href != "" && !strings.HasPrefix(href, "Pictures/") {
				s.PictureLink, picture = odf.Unhref(href), true
			}
		case name(odf.NSSVG, "desc"):
			text, err := x.Text()
			s.Alt = text
			return err
		}
		return nil
	})
	if err != nil || !picture {
		return nil, err
	}
	return s, nil
}
