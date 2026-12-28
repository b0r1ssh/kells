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
	model *model.Table
	doc   *model.Document // nil for the table of a slide
	shape *model.Shape    // the shape of the table of a slide
}

// TableCell is a cell of a table.
type TableCell struct {
	model    *model.TableCell
	doc      *model.Document
	table    *model.Table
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
	return &Table{model: t, doc: d.model}, nil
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
	return &Table{model: t, shape: sh}, nil
}

// Table returns the table of a table shape, and false for other shapes.
func (sh *Shape) Table() (*Table, bool) {
	if sh.model.Table == nil {
		return nil, false
	}
	return &Table{model: sh.model.Table, shape: sh.model}, true
}

// Tables returns the tables of the document, in order.
func (d *Document) Tables() []*Table {
	var tables []*Table
	for _, b := range d.model.Body {
		if t, ok := b.(*model.Table); ok {
			tables = append(tables, &Table{model: t, doc: d.model})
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
	return &TableCell{model: &t.model.Cells[r][c], doc: t.doc, table: t.model, row: r, col: c}, nil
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
// spreads over the width of the text.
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
	b, err := borderOf(sides, style, c)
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
	return wrapParagraph(p, c.doc)
}

// Paragraphs returns the paragraphs of the cell.
func (c *TableCell) Paragraphs() []*Paragraph {
	ps := make([]*Paragraph, len(c.model.Paragraphs))
	for i, p := range c.model.Paragraphs {
		ps[i] = wrapParagraph(p, c.doc)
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
func (c *TableCell) SetFillColor(col Color) {
	c.model.Fill, c.model.NoFill = model.Some(model.Color(col.rgb())), false
}

// RemoveFill leaves the cell without fill, whatever the style of the table
// says.
func (c *TableCell) RemoveFill() {
	c.model.Fill, c.model.NoFill = model.Opt[model.Color]{}, c.table.Style != ""
}

// look returns how the cell shows: what it sets, over what the style of its
// table gives it.
func (c *TableCell) look() model.CellLook {
	var styled model.CellLook
	if c.table.Style != "" && c.doc != nil {
		styled = c.doc.TableStyles.Index().Looks(c.table).Cell(c.row, c.col)
	}
	return c.model.Show(styled)
}

// FillColor returns the color the cell is filled with, by itself or by the
// style of its table, and false when it has no fill.
func (c *TableCell) FillColor() (Color, bool) { return color(c.look().Fill) }

// SetBorder draws sides of the cell in style and color col, whatever the
// style of the table says; BorderAll and BorderOutline draw its four sides,
// and style BorderNone removes them. A side the cell shares with another is
// one line, which office suites draw from both cells: SetBorder sets the
// side of the other cell too.
func (c *TableCell) SetBorder(sides BorderSides, style BorderStyle, col Color) error {
	b, err := borderOf(sides, style, col)
	if err != nil {
		return err
	}
	line, cells := cellBorder(b, c.table), c.table.Cells
	sides = sides.on(onTop | onBottom | onLeft | onRight)
	setSides(c.model, sides, line)
	for _, s := range [...]struct {
		side, other BorderSides
		dr, dc      int // the cell across the side
	}{{BorderTop, BorderBottom, -1, 0}, {BorderBottom, BorderTop, 1, 0}, {BorderLeft, BorderRight, 0, -1}, {BorderRight, BorderLeft, 0, 1}} {
		r, k := c.row+s.dr, c.col+s.dc
		if sides&s.side != 0 && r >= 0 && r < len(cells) && k >= 0 && k < len(cells[r]) {
			setSides(&cells[r][k], s.other, line)
		}
	}
	return nil
}

// Border returns the style and the color of side of the cell, BorderTop,
// BorderBottom, BorderLeft or BorderRight, which it has by itself or by the
// style of its table: BorderNone for none.
func (c *TableCell) Border(side BorderSides) (BorderStyle, Color) {
	look := c.look()
	switch side {
	case BorderTop:
		return borderStyle(look.Sides[model.TopLine])
	case BorderBottom:
		return borderStyle(look.Sides[model.BottomLine])
	case BorderLeft:
		return borderStyle(look.Sides[model.LeftLine])
	case BorderRight:
		return borderStyle(look.Sides[model.RightLine])
	}
	return BorderNone, Color{}
}
