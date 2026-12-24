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

// readGraphicStyle reads the graphic properties of a graphic style into g.
func readGraphicStyle(x *xmlx.Reader, g *odf.GraphicStyle) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSStyle, "graphic-properties") {
			g.ReadProperties(se)
		}
		return nil
	})
}

// readDrawing reads a drawing of a paragraph, se, of kind: a picture in a
// frame, held or linked, with its border; a text box, a rectangle, an
// ellipse or a line, with the outline, the fill and the arrowheads of its
// graphic style and its paragraphs; in the line of the text, or floating
// from its paragraph or its page, wrapped as its style says. It returns
// nil for a frame of something else, such as an object.
func (r *reader) readDrawing(x *xmlx.Reader, se xml.StartElement, kind model.ShapeKind) (*model.Shape, error) {
	look := r.graphics.Look(attr(se, odf.NSDraw, "style-name"))
	watermarked := r.watermarked
	sh, textBox, err := odf.ReadShape(x, se, kind,
		func(sh *model.Shape, se xml.StartElement) error { return r.readShapeText(x, sh, se) },
		r.readImage)
	r.watermarked = watermarked // the paragraphs of the shape are not those of the watermark
	if err != nil {
		return nil, err
	}
	switch {
	case sh.Kind == model.PictureShape:
		sh.Paragraphs = nil
		if look.HasBorder {
			sh.HasLine, sh.Line, sh.LineWidth = true, look.Border.Color, look.BorderWidth
		}
	case kind == model.TextBoxShape && !textBox:
		return nil, nil
	default:
		look.Apply(sh)
		if sh.Kind == model.LineShape {
			sh.Paragraphs = nil
		}
	}
	switch attr(se, odf.NSText, "anchor-type") {
	case "as-char":
		sh.Wrap, sh.Frame.X, sh.Frame.Y = model.WrapInline, 0, 0
	case "page":
		sh.Wrap, sh.Anchor = look.Wrap(), model.AnchorPage
	default:
		sh.Wrap = look.Wrap()
	}
	return sh, nil
}

// readShapeText reads the paragraphs of the shape sh that se holds: those
// of a text box or a list, those of the cells of its tables included, or
// one paragraph.
func (r *reader) readShapeText(x *xmlx.Reader, sh *model.Shape, se xml.StartElement) error {
	var blocks []model.Block
	var err error
	switch se.Name {
	case name(odf.NSText, "p"), name(odf.NSText, "h"):
		var p *model.Paragraph
		p, err = r.readParagraph(x, se)
		blocks = append(blocks, p)
	case name(odf.NSText, "list"):
		err = r.readList(x, se, &blocks, nil, 0)
	default:
		err = r.readBlocks(x, &blocks, nil, 0, 0)
	}
	for _, b := range blocks {
		switch b := b.(type) {
		case *model.Paragraph:
			sh.Paragraphs = append(sh.Paragraphs, b)
		case *model.Table:
			for _, row := range b.Cells {
				for _, c := range row {
					sh.Paragraphs = append(sh.Paragraphs, c.Paragraphs...)
				}
			}
		}
	}
	return err
}

// readImage reads the draw:image se of a frame, sh, which makes it a
// picture: held in the package, or linked to.
func (r *reader) readImage(sh *model.Shape, se xml.StartElement) error {
	if se.Name != name(odf.NSDraw, "image") || sh.Kind != model.TextBoxShape {
		return nil
	}
	href := strings.TrimPrefix(attr(se, odf.NSXLink, "href"), "./")
	switch {
	case href != "" && r.zr.File(href) != nil:
		data, err := r.zr.ReadFile(href)
		if err != nil {
			return err
		}
		if pic, err := model.DecodePicture(data); err == nil {
			sh.Kind, sh.Picture = model.PictureShape, pic
		}
	case href != "" && !strings.HasPrefix(href, "Pictures/"):
		sh.Kind, sh.PictureLink = model.PictureShape, odf.Unhref(href)
	}
	return nil
}
