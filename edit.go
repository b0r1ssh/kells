package kells

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Block is a block of the text of a document: a *Paragraph or a *Table.
// Document.Blocks and HeaderFooter.Blocks return them in order, and the
// Insert methods of Document take one as the place to insert at.
type Block interface {
	block() model.Block
}

func (p *Paragraph) block() model.Block {
	if p == nil {
		return nil
	}
	return p.model
}

func (t *Table) block() model.Block {
	if t == nil {
		return nil
	}
	return t.model
}

// Blocks returns the paragraphs and the tables of the body of the
// document, in order: a type switch tells them apart.
func (d *Document) Blocks() []Block { return blocksOf(d.model.Body, d.model) }

// Blocks returns the paragraphs and the tables of the header or footer, in
// order.
func (h *HeaderFooter) Blocks() []Block { return blocksOf(h.model.Body, h.doc) }

func blocksOf(body []model.Block, doc *model.Document) []Block {
	blocks := make([]Block, 0, len(body))
	for _, b := range body {
		switch b := b.(type) {
		case *model.Paragraph:
			blocks = append(blocks, wrapParagraph(b, doc))
		case *model.Table:
			blocks = append(blocks, &Table{model: b, doc: doc})
		}
	}
	return blocks
}

// errNotInDocument is the error of a paragraph or a table that is not in
// the document: removed, of another document, or of a slide.
var errNotInDocument = errors.New("kells: not a paragraph or a table of the document")

// place is where a block of a document is: at index in blocks, the body
// or a header or footer, or, for a paragraph of a table, in the
// paragraphs of cell.
type place struct {
	blocks *[]model.Block
	cell   *model.TableCell
	index  int
}

// find returns the place of b in the document: in its body, in a header
// or a footer, or in a cell of one of their tables.
func (d *Document) find(b Block) (place, error) {
	var target model.Block
	if b != nil {
		target = b.block()
	}
	if target != nil {
		if pl, ok := findIn(&d.model.Body, target); ok {
			return pl, nil
		}
		for _, hfs := range []*[model.HeaderKinds]*model.HeaderFooter{&d.model.Headers, &d.model.Footers} {
			for _, hf := range hfs {
				if hf == nil {
					continue
				}
				if pl, ok := findIn(&hf.Body, target); ok {
					return pl, nil
				}
			}
		}
	}
	return place{}, errNotInDocument
}

func findIn(blocks *[]model.Block, target model.Block) (place, bool) {
	for i, b := range *blocks {
		if b == target {
			return place{blocks: blocks, index: i}, true
		}
		t, ok := b.(*model.Table)
		if !ok {
			continue
		}
		for r := range t.Cells {
			for c := range t.Cells[r] {
				cell := &t.Cells[r][c]
				for j, p := range cell.Paragraphs {
					if model.Block(p) == target {
						return place{cell: cell, index: j}, true
					}
				}
			}
		}
	}
	return place{}, false
}

// InsertParagraphBefore inserts a paragraph of text before at, a paragraph
// or a table of the document, wherever it is: in the body, a header, a
// footer or a cell. In text, "\t" is a tab, and "\n", "\r\n" or "\r" a
// line break. It fails when at is not in the document.
func (d *Document) InsertParagraphBefore(at Block, text string) (*Paragraph, error) {
	return d.insertParagraph(at, text, 0)
}

// InsertParagraphAfter inserts a paragraph of text after at, a paragraph
// or a table of the document, as InsertParagraphBefore.
func (d *Document) InsertParagraphAfter(at Block, text string) (*Paragraph, error) {
	return d.insertParagraph(at, text, 1)
}

func (d *Document) insertParagraph(at Block, text string, after int) (*Paragraph, error) {
	pl, err := d.find(at)
	if err != nil {
		return nil, err
	}
	p := newParagraph(text)
	if pl.cell != nil {
		pl.cell.Paragraphs = slices.Insert(pl.cell.Paragraphs, pl.index+after, p)
	} else {
		*pl.blocks = slices.Insert(*pl.blocks, pl.index+after, model.Block(p))
	}
	return wrapParagraph(p, d.model), nil
}

// InsertTableBefore inserts a table of rows by columns empty cells before
// at, a paragraph or a table of the body, a header or a footer, as
// AddTable makes one. It fails when at is not in the document or is in a
// cell, which holds no table.
func (d *Document) InsertTableBefore(at Block, rows, columns int) (*Table, error) {
	return d.insertTable(at, rows, columns, 0)
}

// InsertTableAfter inserts a table of rows by columns empty cells after
// at, as InsertTableBefore.
func (d *Document) InsertTableAfter(at Block, rows, columns int) (*Table, error) {
	return d.insertTable(at, rows, columns, 1)
}

func (d *Document) insertTable(at Block, rows, columns, after int) (*Table, error) {
	pl, err := d.find(at)
	if err != nil {
		return nil, err
	}
	if pl.cell != nil {
		return nil, fmt.Errorf("kells: a table in a cell, which holds paragraphs only")
	}
	t, err := newTable(rows, columns)
	if err != nil {
		return nil, err
	}
	*pl.blocks = slices.Insert(*pl.blocks, pl.index+after, model.Block(t))
	return &Table{model: t, doc: d.model}, nil
}

// RemoveParagraph removes paragraph p from the document, wherever it is.
// It fails when p is not in the document.
func (d *Document) RemoveParagraph(p *Paragraph) error {
	pl, err := d.find(p)
	if err != nil {
		return err
	}
	pl.remove()
	return nil
}

// RemoveTable removes table t from the document, from its body, a header
// or a footer. It fails when t is not in the document.
func (d *Document) RemoveTable(t *Table) error {
	pl, err := d.find(t)
	if err != nil {
		return err
	}
	pl.remove()
	return nil
}

func (pl place) remove() {
	if pl.cell != nil {
		pl.cell.Paragraphs = slices.Delete(pl.cell.Paragraphs, pl.index, pl.index+1)
		return
	}
	*pl.blocks = slices.Delete(*pl.blocks, pl.index, pl.index+1)
}

// run returns the index of run r of the paragraph, or an error when r is
// not one of its runs.
func (p *Paragraph) run(r *Run) (int, error) {
	if r == nil || r.paragraph != p.model || r.index >= len(p.model.Runs) {
		return 0, fmt.Errorf("kells: not a run of the paragraph")
	}
	return r.index, nil
}

// InsertTextBefore inserts a run of text, without formatting, before run
// r of the paragraph, and returns it to be formatted. Runs are taken by
// their place: those of the paragraph after it move up by one, so get them
// again with Runs. In text, "\t" is a tab, and "\n", "\r\n" or "\r" a line
// break. It fails when r is not a run of the paragraph.
func (p *Paragraph) InsertTextBefore(r *Run, text string) (*Run, error) {
	return p.insertText(r, text, 0)
}

// InsertTextAfter inserts a run of text, without formatting, after run r
// of the paragraph, as InsertTextBefore.
func (p *Paragraph) InsertTextAfter(r *Run, text string) (*Run, error) {
	return p.insertText(r, text, 1)
}

func (p *Paragraph) insertText(r *Run, text string, after int) (*Run, error) {
	i, err := p.run(r)
	if err != nil {
		return nil, err
	}
	p.model.Runs = slices.Insert(p.model.Runs, i+after, model.Run{Text: normalizeNewlines(text)})
	return newRun(p.model, i+after, p.doc), nil
}

// RemoveRun removes run r from the paragraph: text, a field or a drawing.
// The runs after it move down by one: get them again with Runs. It fails
// when r is not a run of the paragraph.
func (p *Paragraph) RemoveRun(r *Run) error {
	i, err := p.run(r)
	if err != nil {
		return err
	}
	p.model.Runs = slices.Delete(p.model.Runs, i, i+1)
	return nil
}

// RemoveShape removes drawing sh, such as a picture, from the paragraph.
// It fails when sh is not a drawing of the paragraph.
func (p *Paragraph) RemoveShape(sh *Shape) error {
	if sh != nil {
		for i, r := range p.model.Runs {
			if r.Shape != nil && r.Shape == sh.model {
				p.model.Runs = slices.Delete(p.model.Runs, i, i+1)
				return nil
			}
		}
	}
	return fmt.Errorf("kells: not a drawing of the paragraph")
}

// SetText replaces what the paragraph holds, its text, fields and
// drawings, by text, of the character style, formatting and hyperlink of
// its first run of text. In text, "\t" is a tab, and "\n", "\r\n" or "\r"
// a line break; an empty text leaves the paragraph empty.
func (p *Paragraph) SetText(text string) {
	var run model.Run
	for _, r := range p.model.Runs {
		if r.Shape == nil && r.Field == model.NoField {
			run = r
			break
		}
	}
	if text == "" {
		p.model.Runs = nil
		return
	}
	run.Text = normalizeNewlines(text)
	p.model.Runs = []model.Run{run}
}

// SetText sets the text of the run, which keeps its formatting. In text,
// "\t" is a tab, and "\n", "\r\n" or "\r" a line break. A field or a
// drawing the run was becomes text.
func (r *Run) SetText(text string) {
	m := r.model()
	m.Text, m.Field, m.Shape = normalizeNewlines(text), model.NoField, nil
}

// InsertRow inserts a row of empty cells before row, from 1, or after the
// last row when row is Rows()+1. Its cells take the fill and the borders
// of the row above it, of the first row for a row inserted first, as Word
// inserts rows; merged cells it goes through span it too, and among the
// header rows that repeat, it repeats too. Cells taken
// before with Cell no longer hold: take them again. It fails for a row out
// of 1 to Rows()+1, and past 32767 rows.
func (t *Table) InsertRow(row int) error {
	n := t.Rows()
	if row < 1 || row > n+1 {
		return fmt.Errorf("kells: row %d out of 1 to %d", row, n+1)
	}
	if n >= maxTableRows {
		return fmt.Errorf("kells: a table of %d rows already", maxTableRows)
	}
	r := row - 1
	like := t.model.Cells[max(r-1, 0)]
	cells := make([]model.TableCell, len(like))
	for c := range like {
		cells[c] = like[c]
		cells[c].Paragraphs = nil
	}
	t.model.Cells = slices.Insert(t.model.Cells, r, cells)
	if r < t.model.HeaderRows {
		t.model.HeaderRows++
	}
	for i := range t.model.Merges {
		m := &t.model.Merges[i]
		switch {
		case m.Top >= r:
			m.Top, m.Bottom = m.Top+1, m.Bottom+1
		case m.Bottom >= r:
			m.Bottom++
		}
	}
	return nil
}

// RemoveRow removes row, from 1, and its cells. Merged cells it goes
// through lose it, and keep the paragraphs of their first cell when it is
// in that row. Cells taken before with Cell no longer hold: take them
// again. It fails for a row out of the table, and for the one row of a
// table: remove the table instead.
func (t *Table) RemoveRow(row int) error {
	n := t.Rows()
	if row < 1 || row > n {
		return fmt.Errorf("kells: row %d out of 1 to %d", row, n)
	}
	if n == 1 {
		return fmt.Errorf("kells: the one row of a table; remove the table")
	}
	r := row - 1
	merges := t.model.Merges[:0]
	for _, m := range t.model.Merges {
		switch {
		case m.Bottom < r:
		case m.Top > r:
			m.Top, m.Bottom = m.Top-1, m.Bottom-1
		case m.Top == m.Bottom:
			continue // a merge in that row only
		default:
			if m.Top == r {
				t.model.Cells[r+1][m.Left].Paragraphs = t.model.Cells[r][m.Left].Paragraphs
			}
			m.Bottom--
		}
		if m.Top != m.Bottom || m.Left != m.Right {
			merges = append(merges, m)
		}
	}
	t.model.Merges = merges
	t.model.Cells = slices.Delete(t.model.Cells, r, r+1)
	if r < t.model.HeaderRows {
		t.model.HeaderRows--
	}
	return nil
}

// InsertColumn inserts a column of empty cells before column, from 1, or
// after the last column when column is Columns()+1. Its cells take the
// fill and the borders of the column on its left, of the first column for
// a column inserted first, and, when the table has widths, the width of
// that column, the table growing wider; merged cells it goes through span
// it too. Cells taken before with Cell no longer hold: take them again. It
// fails for a column out of 1 to Columns()+1, past 63 columns, and when
// the widths would pass 22 inches.
func (t *Table) InsertColumn(column int) error {
	n := t.Columns()
	if column < 1 || column > n+1 {
		return fmt.Errorf("kells: column %d out of 1 to %d", column, n+1)
	}
	if n >= maxTableColumns {
		return fmt.Errorf("kells: a table of %d columns already", maxTableColumns)
	}
	c := column - 1
	like := max(c-1, 0)
	if widths := t.model.ColumnWidths; len(widths) == n {
		total := widths[like]
		for _, w := range widths {
			total += w
		}
		if Length(total) > maxColumnTotal {
			return fmt.Errorf("kells: columns of %v in all, over 22 inches", Length(total))
		}
		t.model.ColumnWidths = slices.Insert(widths, c, widths[like])
	}
	for r := range t.model.Cells {
		l := t.model.Cells[r][like]
		l.Paragraphs = nil
		t.model.Cells[r] = slices.Insert(t.model.Cells[r], c, l)
	}
	for i := range t.model.Merges {
		m := &t.model.Merges[i]
		switch {
		case m.Left >= c:
			m.Left, m.Right = m.Left+1, m.Right+1
		case m.Right >= c:
			m.Right++
		}
	}
	return nil
}

// RemoveColumn removes column, from 1, its cells and its width. Merged
// cells it goes through lose it, and keep the paragraphs of their first
// cell when it is in that column. Cells taken before with Cell no longer
// hold: take them again. It fails for a column out of the table, and for
// the one column of a table: remove the table instead.
func (t *Table) RemoveColumn(column int) error {
	n := t.Columns()
	if column < 1 || column > n {
		return fmt.Errorf("kells: column %d out of 1 to %d", column, n)
	}
	if n == 1 {
		return fmt.Errorf("kells: the one column of a table; remove the table")
	}
	c := column - 1
	merges := t.model.Merges[:0]
	for _, m := range t.model.Merges {
		switch {
		case m.Right < c:
		case m.Left > c:
			m.Left, m.Right = m.Left-1, m.Right-1
		case m.Left == m.Right:
			continue // a merge in that column only
		default:
			if m.Left == c {
				t.model.Cells[m.Top][c+1].Paragraphs = t.model.Cells[m.Top][c].Paragraphs
			}
			m.Right--
		}
		if m.Top != m.Bottom || m.Left != m.Right {
			merges = append(merges, m)
		}
	}
	t.model.Merges = merges
	if len(t.model.ColumnWidths) == n {
		t.model.ColumnWidths = slices.Delete(t.model.ColumnWidths, c, c+1)
	}
	for r := range t.model.Cells {
		t.model.Cells[r] = slices.Delete(t.model.Cells[r], c, c+1)
	}
	return nil
}

// RemoveList removes list l from the document: its items become
// paragraphs out of any list. It fails when l is not a list of the
// document.
func (d *Document) RemoveList(l *List) error {
	i := -1
	if l != nil {
		i = slices.Index(d.model.Lists, l.model)
	}
	if i < 0 {
		return fmt.Errorf("kells: not a list of the document")
	}
	d.model.Lists = slices.Delete(d.model.Lists, i, i+1)
	d.model.Paragraphs(func(p *model.Paragraph) {
		if p.List == l.model {
			p.List, p.ListLevel, p.Restart = nil, 0, 0
		}
	})
	return nil
}

// RemoveParagraphStyle removes the paragraph style called name, whatever
// the case, as office suites delete a style: its paragraphs take Normal,
// the styles based on it the style it is based on, and those it is the
// next style of their own. It fails when the document has no such style,
// and for the styles every document has: Normal, Heading 1 to 9, Title and
// Subtitle.
func (d *Document) RemoveParagraphStyle(name StyleName) error {
	return d.removeStyle(string(name), model.ParagraphStyle)
}

// RemoveCharacterStyle removes the character style called name, whatever
// the case: its runs lose it, and the styles based on it take the style it
// is based on. It fails when the document has no such style.
func (d *Document) RemoveCharacterStyle(name StyleName) error {
	return d.removeStyle(string(name), model.CharacterStyle)
}

func (d *Document) removeStyle(name string, kind model.StyleKind) error {
	s := d.model.Style(name, kind)
	if s == nil {
		return fmt.Errorf("kells: no style %q", name)
	}
	for _, b := range model.BuiltinStyles() {
		if b.Kind == kind && strings.EqualFold(b.Name, s.Name) {
			return fmt.Errorf("kells: style %q, which every document has", s.Name)
		}
	}
	d.model.Styles = slices.DeleteFunc(d.model.Styles, func(o *model.Style) bool { return o == s })
	for _, o := range d.model.Styles {
		if o.Kind != kind {
			continue
		}
		if o.BasedOn == s.Name {
			o.BasedOn = s.BasedOn
		}
		if o.Next == s.Name {
			o.Next = ""
		}
	}
	d.model.Paragraphs(func(p *model.Paragraph) {
		if kind == model.ParagraphStyle && p.Style == s.Name {
			p.Style = ""
		}
		for i := range p.Runs {
			if kind == model.CharacterStyle && p.Runs[i].Style == s.Name {
				p.Runs[i].Style = ""
			}
		}
	})
	return nil
}
