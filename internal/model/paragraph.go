package model

import "slices"

// Block is a block of the body of a document: a *Paragraph or a *Table.
type Block interface{ block() }

// Paragraph is a paragraph of text, of a document or of a shape.
type Paragraph struct {
	Style  string // the name of its paragraph style, "" for the default one
	Format ParagraphFormat
	Runs   []*Run
	// List makes the paragraph an item of a list, at level ListLevel from
	// 0. Restart, from 1, restarts the numbering of its level at it.
	List      *List
	ListLevel int
	Restart   int
	// HiddenMark hides the mark that ends a paragraph of a document, which
	// its styles do otherwise: office suites then show nothing of it when its
	// text is hidden too, and else run it on into the next one.
	HiddenMark Opt[bool]
}

func (*Paragraph) block() {}

// Text returns the text of the paragraph.
func (p *Paragraph) Text() string {
	if len(p.Runs) == 1 {
		return p.Runs[0].Text
	}
	var b []byte
	for _, r := range p.Runs {
		b = append(b, r.Text...)
	}
	return string(b)
}

// Copy returns a copy of p whose formats, and those of its runs, may change
// without changing p. Its drawings and its list are those of p.
func (p *Paragraph) Copy() *Paragraph {
	c := *p
	c.Runs = slices.Clone(p.Runs)
	for i, r := range c.Runs {
		run := *r
		c.Runs[i] = &run
	}
	return &c
}

// SetHidden hides the whole of p, a paragraph of a document, or shows it:
// its text, its drawings and the mark that ends it.
func (p *Paragraph) SetHidden(hidden bool) {
	for _, r := range p.Runs {
		if r.Shape != nil {
			r.Shape.Hidden = hidden
		} else {
			r.Format.Hidden = Some(hidden)
		}
	}
	p.HiddenMark = Some(hidden)
}

// Hidden reports whether p hides all it holds, as SetHidden does.
func (p *Paragraph) Hidden() bool {
	for _, r := range p.Runs {
		if r.Shape != nil && !r.Shape.Hidden || r.Shape == nil && !r.Format.Hidden.Value {
			return false
		}
	}
	return p.HiddenMark.Value
}

// Run is a piece of the text of a paragraph, of one formatting. Its text
// holds tabs ("\t") and line breaks ("\n").
type Run struct {
	Text   string
	Style  string // the name of its character style, "" for none
	Format RunFormat
	Link   string // the target of a hyperlink: a URL, or a path relative to the file
	// Shape is a drawing of the paragraph, such as a picture, in place of
	// text: in the line of the text, or anchored to the paragraph.
	Shape *Shape
	// Field is a value the office suite fills in, in place of text, such
	// as the number of the page.
	Field Field
}

// Field is a value an office suite fills in.
type Field uint8

// The fields.
const (
	NoField    Field = iota
	PageNumber       // the number of the page
	PageCount        // the number of pages of the document
)

// BlockParagraphs calls fn on each paragraph of blocks, in order, with
// those of the cells of its tables, row by row, each followed by those of
// the drawings it holds, such as text boxes.
func BlockParagraphs(blocks []Block, fn func(p *Paragraph)) {
	for _, b := range blocks {
		switch b := b.(type) {
		case *Paragraph:
			paragraphAndDrawings(b, fn)
		case *Table:
			for _, row := range b.Cells {
				for _, c := range row {
					for _, p := range c.Paragraphs {
						paragraphAndDrawings(p, fn)
					}
				}
			}
		}
	}
}

// FlatParagraphs returns the paragraphs of blocks, in order, those of the
// cells of its tables in place of the tables, row by row: what a cell or a
// shape, which hold paragraphs alone, keeps of blocks read in it. Those of
// a drawing stay in the drawing.
func FlatParagraphs(blocks []Block) []*Paragraph {
	var ps []*Paragraph
	for _, b := range blocks {
		switch b := b.(type) {
		case *Paragraph:
			ps = append(ps, b)
		case *Table:
			for _, row := range b.Cells {
				for _, c := range row {
					ps = append(ps, c.Paragraphs...)
				}
			}
		}
	}
	return ps
}

// paragraphAndDrawings calls fn on p, then on the paragraphs of its
// drawings and of the shapes of their groups.
func paragraphAndDrawings(p *Paragraph, fn func(p *Paragraph)) {
	fn(p)
	for _, r := range p.Runs {
		if r.Shape == nil {
			continue
		}
		for sh := range AllShapes([]*Shape{r.Shape}) {
			for _, q := range sh.Paragraphs {
				paragraphAndDrawings(q, fn)
			}
		}
	}
}

// Drawings calls fn on each drawing of the paragraphs of blocks, in order,
// and on the shapes of their groups, after the group.
func Drawings(blocks []Block, fn func(sh *Shape)) {
	BlockParagraphs(blocks, func(p *Paragraph) {
		for _, r := range p.Runs {
			if r.Shape != nil {
				for sh := range AllShapes([]*Shape{r.Shape}) {
					fn(sh)
				}
			}
		}
	})
}
