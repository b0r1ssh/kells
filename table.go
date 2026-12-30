package kells

import (
	"fmt"
	"sort"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// The limits of tables: the 63 columns of Word, and as many rows as the
// rows of a cell reference count.
const (
	maxTableColumns = 63
	maxTableRows    = 32767
	maxColumnTotal  = Length(22 * model.Inch) // the widest page of Word, 22 inches
)

// Table is a table of a document or of a slide: a grid of cells, which
// hold paragraphs. Rows and columns count from 1.
type Table struct {
	tableParts
	themed
	model *model.Table
	owner anyModel        // its document or its presentation
	doc   *model.Document // its document, nil on a slide
	shape *model.Shape    // the shape of the table of a slide
}

// wrapTable returns t, a table of doc.
func wrapTable(t *model.Table, doc *model.Document) *Table {
	return &Table{tableParts: tableParts{&t.Style, &t.Look}, themed: themed{file: &doc.File}, model: t, owner: doc, doc: doc}
}

// TableCell is a cell of a table.
type TableCell struct {
	model    *model.TableCell
	table    *Table
	row, col int // from 0
}

// AddTable adds a table of rows by columns empty cells at the end of the
// document, as Word and LibreOffice insert one: as wide as the text, its
// columns alike, its cells with thin black borders. Columns go from 1 to
// 63, rows from 1 to 32767.
func (d *Document) AddTable(rows, columns int) (*Table, error) {
	t, err := newTable(rows, columns)
	if err != nil {
		return nil, err
	}
	d.model.Body = append(d.model.Body, t)
	return wrapTable(t, d.model), nil
}

// newTable returns a table of rows by columns empty cells with thin black
// borders.
func newTable(rows, columns int) (*model.Table, error) {
	if rows < 1 || rows > maxTableRows || columns < 1 || columns > maxTableColumns {
		return nil, fmt.Errorf("kells: table of %d by %d cells, out of 1 to %d rows and 1 to %d columns", rows, columns, maxTableRows, maxTableColumns)
	}
	t := &model.Table{Cells: make([][]model.TableCell, rows)}
	grid := model.Some(model.Border{Style: model.BorderThin})
	for r := range t.Cells {
		t.Cells[r] = make([]model.TableCell, columns)
		for c := range t.Cells[r] {
			t.Cells[r][c] = model.TableCell{Top: grid, Bottom: grid, Left: grid, Right: grid}
		}
	}
	return t, nil
}

// AddTable adds a table of rows by columns empty cells in frame, in front
// of the other shapes: its columns alike and its rows alike across frame,
// its cells with thin black borders, as for documents. Columns go from 1
// to 63, rows from 1 to 32767. SetColumnWidths sets the width of the
// frame to their sum.
func (s *Slide) AddTable(frame Rect, rows, columns int) (*Table, error) {
	t, err := newTable(rows, columns)
	if err != nil {
		return nil, err
	}
	sh := &model.Shape{Kind: model.TableShape, Frame: modelRect(frame), Table: t}
	s.model.Shapes = append(s.model.Shapes, sh)
	return s.shape(sh).table(), nil
}

// table returns the table of the shape, a table of a slide.
func (sh *Shape) table() *Table {
	t := sh.model.Table
	return &Table{tableParts: tableParts{&t.Style, &t.Look}, themed: sh.themed, model: t, owner: sh.pres, shape: sh.model}
}

// Table returns the table of a table shape, and false for other shapes.
func (sh *Shape) Table() (*Table, bool) {
	if sh.model.Table == nil {
		return nil, false
	}
	return sh.table(), true
}

// Tables returns the tables of the document, in order.
func (d *Document) Tables() []*Table {
	var tables []*Table
	for _, b := range d.model.Body {
		if t, ok := b.(*model.Table); ok {
			tables = append(tables, wrapTable(t, d.model))
		}
	}
	return tables
}

// Rows returns the number of rows of the table.
func (t *Table) Rows() int { return len(t.model.Cells) }

// Columns returns the number of columns of the table.
func (t *Table) Columns() int { return t.model.Columns() }

// index returns the indexes, from 0, of the cell at row and column, from
// 1.
func (t *Table) index(row, column int) (int, int, error) {
	if row < 1 || row > t.Rows() || column < 1 || column > t.Columns() {
		return 0, 0, fmt.Errorf("kells: cell %d, %d out of a table of %d by %d", row, column, t.Rows(), t.Columns())
	}
	return row - 1, column - 1, nil
}

// Cell returns the cell at row and column. A cell another one covers when
// they merge holds paragraphs that office suites do not show, which kells
// does not write.
func (t *Table) Cell(row, column int) (*TableCell, error) {
	r, c, err := t.index(row, column)
	if err != nil {
		return nil, err
	}
	return &TableCell{model: &t.model.Cells[r][c], table: t, row: r, col: c}, nil
}

// SetColumnWidths sets the widths of the columns of the table, one per
// column, each above 0 and 22 inches in all. Without widths, the table
// spreads over the width of the text, its columns alike.
func (t *Table) SetColumnWidths(widths ...Length) error {
	if len(widths) == 0 {
		t.model.ColumnWidths = nil
		return nil
	}
	if len(widths) != t.Columns() {
		return fmt.Errorf("kells: %d column widths for a table of %d columns", len(widths), t.Columns())
	}
	var total Length
	for _, w := range widths {
		if w <= 0 {
			return fmt.Errorf("kells: column width %v not above 0", w)
		}
		total += w
	}
	if total > maxColumnTotal {
		return fmt.Errorf("kells: columns %v wide in all, over 22 inches", total)
	}
	t.model.ColumnWidths = make([]int64, len(widths))
	for i, w := range widths {
		t.model.ColumnWidths[i] = int64(w)
	}
	if t.shape != nil {
		t.shape.Frame.Width = int64(total)
	}
	return nil
}

// ColumnWidths returns the widths of the columns of the table, nil when it
// spreads over the width of the text, its columns alike.
func (t *Table) ColumnWidths() []Length {
	if t.model.ColumnWidths == nil {
		return nil
	}
	widths := make([]Length, len(t.model.ColumnWidths))
	for i, w := range t.model.ColumnWidths {
		widths[i] = Length(w)
	}
	return widths
}

// SetBorder draws the sides of the cells of the table in style and color
// c: those of each cell, with BorderOutline the outer sides of the table, or
// with BorderInsideHorizontal and BorderInsideVertical the lines inside it.
// Style BorderNone removes them.
func (t *Table) SetBorder(sides BorderSides, style BorderStyle, c Color) error {
	b, err := borderOf(sides, style, t.own(c))
	if err != nil {
		return err
	}
	line := cellBorder(b, t.model)
	for r := range t.model.Cells {
		for col := range t.model.Cells[r] {
			setSides(&t.model.Cells[r][col], sides.on(edgesOf(r, col, t.Rows(), t.Columns())), line)
		}
	}
	return nil
}

// cellBorder returns b as a cell of t sets it: without a line, it takes off
// that of the style of t.
func cellBorder(b model.Border, t *model.Table) model.Opt[model.Border] {
	return model.Opt[model.Border]{Value: b, Set: b.Style != model.NoBorder || t.Style != ""}
}

// setSides gives the sides of c the border line.
func setSides(c *model.TableCell, sides BorderSides, line model.Opt[model.Border]) {
	if sides&BorderTop != 0 {
		c.Top = line
	}
	if sides&BorderBottom != 0 {
		c.Bottom = line
	}
	if sides&BorderLeft != 0 {
		c.Left = line
	}
	if sides&BorderRight != 0 {
		c.Right = line
	}
}

// MergeCells merges the cells of rows by columns from the cell at row and
// column into one, which shows the paragraphs of the first. It fails for a
// range of one cell, out of the table, or overlapping cells merged
// already.
func (t *Table) MergeCells(row, column, rows, columns int) error {
	r, c, err := t.index(row, column)
	if err != nil {
		return err
	}
	if _, _, err := t.index(row+rows-1, column+columns-1); err != nil || rows < 1 || columns < 1 {
		return fmt.Errorf("kells: %d by %d cells from %d, %d, out of a table of %d by %d", rows, columns, row, column, t.Rows(), t.Columns())
	}
	if rows*columns == 1 {
		return fmt.Errorf("kells: one cell to merge")
	}
	m := model.CellRange{Top: r, Left: c, Bottom: r + rows - 1, Right: c + columns - 1}
	for _, o := range t.model.Merges {
		if o.Overlaps(m) {
			return fmt.Errorf("kells: cells from %d, %d overlap cells merged already", row, column)
		}
	}
	merges := t.model.Merges
	i := sort.Search(len(merges), func(i int) bool {
		return merges[i].Top > m.Top || merges[i].Top == m.Top && merges[i].Left > m.Left
	})
	merges = append(merges, model.CellRange{})
	copy(merges[i+1:], merges[i:])
	merges[i] = m
	t.model.Merges = merges
	return nil
}

// UnmergeCells splits the merged cells that hold the cell at row and
// column back into cells.
func (t *Table) UnmergeCells(row, column int) {
	r, c, err := t.index(row, column)
	if err != nil {
		return
	}
	merges := t.model.Merges[:0]
	for _, m := range t.model.Merges {
		if r < m.Top || r > m.Bottom || c < m.Left || c > m.Right {
			merges = append(merges, m)
		}
	}
	t.model.Merges = merges
}

// CellSpan returns the rows and the columns the cell at row and column
// spans: 1 and 1 for a cell alone, more for the first cell of merged
// cells, and 0 and 0 for a cell another one covers or one out of the
// table.
func (t *Table) CellSpan(row, column int) (rows, columns int) {
	r, c, err := t.index(row, column)
	if err != nil {
		return 0, 0
	}
	m, ok := t.model.Merge(r, c)
	switch {
	case !ok:
		return 1, 1
	case m.Top == r && m.Left == c:
		return m.Bottom - m.Top + 1, m.Right - m.Left + 1
	}
	return 0, 0
}

// AddParagraph adds a paragraph of text at the end of the cell. In text,
// "\t" is a tab, and "\n", "\r\n" or "\r" a line break.
func (c *TableCell) AddParagraph(text string) *Paragraph {
	p := newParagraph(text)
	c.model.Paragraphs = append(c.model.Paragraphs, p)
	return c.table.paragraph(p, c.table.doc)
}

// Paragraphs returns the paragraphs of the cell.
func (c *TableCell) Paragraphs() []*Paragraph {
	ps := make([]*Paragraph, len(c.model.Paragraphs))
	for i, p := range c.model.Paragraphs {
		ps[i] = c.table.paragraph(p, c.table.doc)
	}
	return ps
}

// Text returns the text of the cell: its paragraphs, one per line.
func (c *TableCell) Text() string {
	lines := make([]string, len(c.model.Paragraphs))
	for i, p := range c.model.Paragraphs {
		lines[i] = p.Text()
	}
	return strings.Join(lines, "\n")
}

// SetFillColor fills the cell with color c, behind its text, whatever the
// style of the table says.
func (c *TableCell) SetFillColor(col Color) { setCellFill(&c.model.Fill, c.table.own(col)) }

// setCellFill fills a cell or the cells of a part with color c, in place of
// another fill, of the transparency it had.
func setCellFill(fill *model.Opt[model.CellFill], c model.Color) {
	*fill = model.Some(model.CellFill{Filled: true, Color: c, Transparency: fill.Value.Transparency})
}

// cellFillColor returns the color of f, and false when it fills with none.
func cellFillColor(f model.CellFill) (Color, bool) {
	return color(model.Opt[model.Color]{Value: f.Color, Set: f.Filled})
}

// RemoveFill leaves the cell without fill, whatever the style of the table
// says.
func (c *TableCell) RemoveFill() {
	c.model.Fill = model.Opt[model.CellFill]{Set: c.table.model.Style != ""}
}

// SetFillTransparency makes the fill of the cell, its own or the one it has
// from the style of its table, show what is behind the table, from 0, opaque,
// to 1, invisible. It fails out of that range, for a cell without fill, and
// for a document, whose cells have opaque fills.
func (c *TableCell) SetFillTransparency(t float64) error {
	return setCellTransparency(&c.model.Fill, c.table.look(c.row, c.col).Fill, t, c.table.owner)
}

// setCellTransparency gives a cell, or the cells of a part, which show the
// fill shown, that fill of transparency t. It fails for those of m that take
// none.
func setCellTransparency(fill *model.Opt[model.CellFill], shown model.CellFill, t float64, m anyModel) error {
	if err := unitRange("fill transparency", t); err != nil {
		return err
	}
	if _, ok := m.(*model.Presentation); !ok {
		return fmt.Errorf("kells: a fill transparency for cells out of a presentation")
	}
	if !shown.Filled {
		return fmt.Errorf("kells: a fill transparency for cells without fill")
	}
	shown.Transparency = t
	*fill = model.Some(shown)
	return nil
}

// FillTransparency returns the transparency of the fill of the cell, 0 for
// an opaque fill or none.
func (c *TableCell) FillTransparency() float64 { return c.table.look(c.row, c.col).Fill.Transparency }

// look returns how the cell at row and col, from 0, shows: what it sets, over
// what the style of the table gives it.
func (t *Table) look(row, col int) model.CellLook {
	var styled model.CellLook
	if t.model.Style != "" {
		styles := t.file.TableStyles
		index := styles.Index()
		if t.doc == nil {
			index = styles.SlideIndex()
		}
		styled = index.Look(t.model, row, col)
	}
	return t.model.Cells[row][col].Show(styled)
}

// FillColor returns the color the cell is filled with, by itself or by the
// style of its table, and false when it has no fill.
func (c *TableCell) FillColor() (Color, bool) {
	return cellFillColor(c.table.look(c.row, c.col).Fill)
}

// span returns the cells c shows as: those merged with it, when it is the
// first of them, or c alone.
func (c *TableCell) span() model.CellRange {
	if m := c.table.model.Span(c.row, c.col); m.Top == c.row && m.Left == c.col {
		return m
	}
	return model.CellRange{Top: c.row, Left: c.col, Bottom: c.row, Right: c.col}
}

// SetBorder draws sides of the cell in style and color col, whatever the
// style of the table says; BorderAll and BorderOutline draw its four sides,
// and style BorderNone removes them. The sides of the first of merged cells
// are those of all of them. A side the cell shares with another is one line,
// which office suites draw from both cells: SetBorder sets the side of the
// other cell too.
func (c *TableCell) SetBorder(sides BorderSides, style BorderStyle, col Color) error {
	b, err := borderOf(sides, style, c.table.own(col))
	if err != nil {
		return err
	}
	t, m := c.table.model, c.span()
	line := cellBorder(b, t)
	sides = sides.on(onTop | onBottom | onLeft | onRight)
	for _, s := range [...]struct {
		side        BorderSides
		line, other int             // the side of the cell, and that of those across it
		across      model.CellRange // the cells across it
	}{
		{BorderTop, model.TopLine, model.BottomLine, model.CellRange{Top: m.Top - 1, Left: m.Left, Bottom: m.Top - 1, Right: m.Right}},
		{BorderLeft, model.LeftLine, model.RightLine, model.CellRange{Top: m.Top, Left: m.Left - 1, Bottom: m.Bottom, Right: m.Left - 1}},
		{BorderBottom, model.BottomLine, model.TopLine, model.CellRange{Top: m.Bottom + 1, Left: m.Left, Bottom: m.Bottom + 1, Right: m.Right}},
		{BorderRight, model.RightLine, model.LeftLine, model.CellRange{Top: m.Top, Left: m.Right + 1, Bottom: m.Bottom, Right: m.Right + 1}},
	} {
		if sides&s.side == 0 {
			continue
		}
		t.SetSide(m, s.line, line)
		if a := s.across; a.Top >= 0 && a.Left >= 0 && a.Bottom < len(t.Cells) && a.Right < t.Columns() {
			t.SetSide(a, s.other, line)
		}
	}
	return nil
}

// Border returns the style and the color of side of the cell, BorderTop,
// BorderBottom, BorderLeft or BorderRight, which it has by itself or by the
// style of its table: BorderNone for none.
func (c *TableCell) Border(side BorderSides) (BorderStyle, Color) {
	m := c.span()
	row, col, line := m.Top, m.Left, 0
	switch side {
	case BorderTop:
		line = model.TopLine
	case BorderBottom:
		row, line = m.Bottom, model.BottomLine
	case BorderLeft:
		line = model.LeftLine
	case BorderRight:
		col, line = m.Right, model.RightLine
	default:
		return BorderNone, Color{}
	}
	return borderStyle(c.table.look(row, col).Sides[line])
}
