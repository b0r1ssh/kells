package odt

import (
	"cmp"
	"encoding/xml"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// maxColumns, maxRepeat and maxCopied bound what the tables read hold: Word
// takes 63 columns, the rows a table repeats, which the file holds once, add
// at most so many to those it holds, and what the cells repeated hold, so
// many paragraphs and runs over the document.
const (
	maxColumns = 63
	maxRepeat  = 1024
	maxCopied  = 1 << 18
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
// rows it spans, its style, the fill of its row and its paragraphs.
type tableCell struct {
	col, span, rows int
	style           string
	rowFill         model.Opt[model.Color]
	paragraphs      []*model.Paragraph
}

// count returns the attribute local of se, how many rows or columns it
// stands for or spans: 1 when it is none, at most most.
func count(se xml.StartElement, local string, most int) int {
	n, err := strconv.Atoi(attr(se, odf.NSTable, local))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, most)
}

// repeats reports whether the document may hold what cells do once more, and
// counts it if so.
func (r *reader) repeats(cells ...tableCell) bool {
	var blocks []model.Block
	for _, tc := range cells {
		for _, p := range tc.paragraphs {
			blocks = append(blocks, p)
		}
	}
	size := 0
	model.BlockParagraphs(blocks, func(p *model.Paragraph) { size += 1 + len(p.Runs) })
	if size > maxCopied-r.copied {
		return false
	}
	r.copied += size
	return true
}

// share returns the number s of unit unit, of a share; 0 when it is none.
func share(s, unit string) float64 {
	n, ok := strings.CutSuffix(strings.TrimSpace(s), unit)
	v, err := strconv.ParseFloat(n, 64)
	if !ok || err != nil || !(v > 0 && v < 1e9) {
		return 0
	}
	return v
}

// setWidths gives the columns of t, a table of style, the widths of their own
// styles, columns: the lengths they state, or their shares of the width of the
// table. That is the width it states, or a share of the text, all of it for a
// table on the margins, which is known once the page of the document is.
func (r *reader) setWidths(t *model.Table, style tableStyle, columns []string) {
	widths, shares := make([]float64, len(columns)), make([]float64, len(columns))
	for i, c := range columns {
		widths[i], shares[i] = r.columns[c].width, r.columns[c].share
	}
	if slices.Min(shares) <= 0 {
		shares = widths
	}
	margins := style.align == "margins"
	switch {
	case slices.Min(widths) > 0 && !margins:
		t.SetWidths(widths, int64(model.Sum(widths)))
	case slices.Min(shares) <= 0: // a column states nothing
	case style.width > 0 && !margins:
		t.SetWidths(shares, style.width)
	default:
		r.spread = append(r.spread, func(text int64) {
			t.Spread(shares, int64(cmp.Or(style.share, 1)*float64(text)), text)
		})
	}
}

// readTable reads a table:table, se: its columns, its rows and their
// cells, a cell spanning others as a merged range.
func (r *reader) readTable(x *xmlx.Reader, se xml.StartElement) (*model.Table, error) {
	copied := r.copied
	var columns []string
	var rows [][]tableCell
	repeats := 0 // the rows added by those repeated
	header := 0  // the first rows, which repeat on each page
	var read func() error
	read = func() error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name.Space != odf.NSTable {
				return nil
			}
			switch se.Name.Local {
			case "table-column":
				for range count(se, "number-columns-repeated", maxColumns) {
					if len(columns) < maxColumns {
						columns = append(columns, attr(se, odf.NSTable, "style-name"))
					}
				}
			case "table-columns", "table-header-columns", "table-column-group", "table-rows", "table-row-group":
				return read()
			case "table-header-rows":
				first := len(rows)
				err := read()
				if first == header {
					header = len(rows)
				}
				return err
			case "table-row":
				row, err := r.readRow(x, r.rowFills[attr(se, odf.NSTable, "style-name")])
				rows = append(rows, row)
				for n := count(se, "number-rows-repeated", maxRepeat); n > 1 && repeats < maxRepeat && r.repeats(row...); n-- {
					rows = append(rows, row)
					repeats++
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
	t := &model.Table{Cells: make([][]model.TableCell, len(rows)), HeaderRows: header}
	for i := range t.Cells {
		t.Cells[i] = make([]model.TableCell, cols)
	}
	style := r.tables[attr(se, odf.NSTable, "style-name")]
	left := len(rows) * cols // the cells merged ranges may still take, which do not overlap
	for ri, row := range rows {
		for _, tc := range row {
			if tc.col >= cols {
				continue
			}
			m := model.CellRange{Top: ri, Left: tc.col, Bottom: ri + min(tc.rows, len(rows)-ri) - 1, Right: min(tc.col+tc.span, cols) - 1}
			if n := (m.Bottom - m.Top + 1) * (m.Right - m.Left + 1); n > left {
				m.Bottom, m.Right = m.Top, m.Left
			} else if n > 1 {
				left -= n
				t.Merges = append(t.Merges, m)
			}
			first := &t.Cells[ri][tc.col]
			first.Paragraphs, first.Fill = tc.paragraphs, model.FillOf(cmp.Or(tc.rowFill, style.fill))
			if c := r.cells[tc.style]; c != nil {
				first.Fill = cmp.Or(model.FillOf(c.fill), first.Fill)
				for side, b := range c.borders {
					t.SetSide(m, side, b.Opt())
				}
			}
		}
	}
	if r.copied > copied {
		t = t.Clone() // for the cells repeated to hold paragraphs of their own
	}
	if len(columns) == cols {
		r.setWidths(t, style, columns)
	}
	return t, nil
}

// readRow reads a table:table-row of the fill fill: its cells, in the
// columns they start at, those covered skipped.
func (r *reader) readRow(x *xmlx.Reader, fill model.Opt[model.Color]) ([]tableCell, error) {
	var row []tableCell
	col := 0
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSTable, "covered-table-cell"):
			col += count(se, "number-columns-repeated", maxColumns)
		case name(odf.NSTable, "table-cell"):
			tc := tableCell{
				col: col, style: attr(se, odf.NSTable, "style-name"), rowFill: fill,
				span: count(se, "number-columns-spanned", maxColumns), rows: count(se, "number-rows-spanned", math.MaxInt),
			}
			var blocks []model.Block
			if err := r.readBlocks(x, &blocks, item{}); err != nil {
				return err
			}
			tc.paragraphs = model.FlatParagraphs(blocks)
			// A cell holds a paragraph at least: an empty one alone is none.
			if len(tc.paragraphs) == 1 && isEmpty(tc.paragraphs[0]) {
				tc.paragraphs = nil
			}
			// The columns a cell spans hold covered cells, which come next.
			for i := range count(se, "number-columns-repeated", maxColumns) {
				if col < maxColumns && (i == 0 || r.repeats(tc)) {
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
		func(sh *model.Shape, se xml.StartElement) error { return odf.ReadImage(r.zr, sh, se) })
	r.watermarked = watermarked // the paragraphs of the shape are not those of the watermark
	if err != nil {
		return nil, err
	}
	switch {
	case sh.Kind == model.PictureShape:
		sh.Paragraphs = nil
		look.Apply(sh)
	case kind == model.TextBoxShape && !textBox:
		return nil, nil
	default:
		noWrap := sh.Text.NoWrap
		look.Apply(sh)
		if kind == model.TextBoxShape && look.Parent != "" {
			// A frame, whose lines wrap whatever its style says unless it
			// widens with them, and whose text goes to its edges.
			sh.Text.NoWrap = noWrap
			if !sh.Text.Insets.Set {
				sh.Text.Insets = model.Some(model.Insets{})
			}
		}
		model.SettleText(sh)
		align, color := look.Text(sh, r.d.Background)
		r.d.SettleParagraphs(sh, r.index, align, color)
		if sh.Kind == model.LineShape {
			sh.Paragraphs = nil
		}
	}
	placeDrawing(sh, se, look)
	if sh.Hidden {
		hide(sh)
	}
	return sh, nil
}

// hide hides sh, and shows the text of its shapes that is all hidden, as
// text.hidden has it: sh hides it.
func hide(sh *model.Shape) {
	sh.Hidden = true
	for s := range model.AllShapes([]*model.Shape{sh}) {
		if slices.ContainsFunc(s.Paragraphs, func(p *model.Paragraph) bool { return !p.Hidden() }) {
			continue
		}
		for _, p := range s.Paragraphs {
			p.HiddenMark = model.Opt[bool]{}
			for _, r := range p.Runs {
				if r.Format.Hidden = (model.Opt[bool]{}); r.Shape != nil {
					r.Shape.Hidden = false
				}
			}
		}
	}
}

// placeDrawing places sh, a drawing of a paragraph, se, of the graphic
// style look: in the line of the text, or floating from its paragraph or
// its page, wrapped as its style says, among the other drawings as its
// draw:z-index says.
func placeDrawing(sh *model.Shape, se xml.StartElement, look odf.GraphicStyle) {
	switch anchor := attr(se, odf.NSText, "anchor-type"); anchor {
	case "as-char":
		sh.Wrap, sh.Frame.X, sh.Frame.Y = model.WrapInline, 0, 0
	default:
		sh.Wrap = look.Wrap()
		sh.Across, sh.Down = look.Placements(anchor)
	}
	if sh.Wrap != model.WrapInline {
		sh.Z, _ = strconv.Atoi(attr(se, odf.NSDraw, "z-index"))
	}
}

// readFloating reads a drawing of a paragraph or a group, se, at depth
// among groups: a shape, a group, or a shape in a draw:a, which a click on
// opens its link; nil for another element.
func (r *reader) readFloating(x *xmlx.Reader, se xml.StartElement, depth int) (*model.Shape, error) {
	if kind, ok := odf.ShapeKinds[se.Name]; ok {
		return r.readDrawing(x, se, kind)
	}
	switch se.Name {
	case name(odf.NSDraw, "g"):
		return r.readGroup(x, se, depth)
	case name(odf.NSDraw, "a"):
		href := odf.Unhref(strings.TrimSpace(attr(se, odf.NSXLink, "href")))
		var linked *model.Shape
		err := x.Children(func(se xml.StartElement) error {
			if linked != nil {
				return nil
			}
			var err error
			linked, err = r.readFloating(x, se, depth)
			return err
		})
		if linked != nil {
			linked.LinkTo(href)
		}
		return linked, err
	}
	return nil, nil
}

// readGroup reads a draw:g of a paragraph, se, at depth among groups: a
// group of its shapes, from its top left corner, placed as placeDrawing
// places it; nil for a group of no shape.
func (r *reader) readGroup(x *xmlx.Reader, se xml.StartElement, depth int) (*model.Shape, error) {
	if depth >= model.MaxGroupDepth {
		return nil, nil
	}
	var members []*model.Shape
	alt := ""
	err := x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSSVG, "desc") {
			t, err := x.Text()
			alt = strings.TrimSpace(t)
			return err
		}
		sh, err := r.readFloating(x, se, depth+1)
		if sh != nil {
			sh.Wrap, sh.Across, sh.Down, sh.Z = model.WrapInline, model.Placement{}, model.Placement{}, 0 // the group's
			members = append(members, sh)
		}
		return err
	})
	if len(members) == 0 {
		return nil, err
	}
	g := model.GroupOf(members)
	g.Alt = alt
	if odf.IsHidden(se) {
		hide(g)
	}
	placeDrawing(g, se, r.graphics.Look(attr(se, odf.NSDraw, "style-name")))
	if g.Wrap == model.WrapInline {
		g.Frame.X, g.Frame.Y = 0, 0
	}
	return g, err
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
		err = r.readList(x, se, &blocks, item{})
	default:
		err = r.readBlocks(x, &blocks, item{})
	}
	sh.Paragraphs = append(sh.Paragraphs, model.FlatParagraphs(blocks)...)
	return err
}
