package model

import "slices"

// RunBreak is a page or column break among the runs of a paragraph read,
// before its run At.
type RunBreak struct {
	At   int
	Kind Break
}

// Breaker adds the paragraphs read to blocks, split at the page and column
// breaks of their runs, as LibreOffice reads them: the runs after a break
// go to a paragraph of the same style and format, out of any list, that
// starts on a new page or column. A break that starts a paragraph starts
// the paragraph itself on a new page or column; one that ends it, the
// paragraph after it, in the same blocks. The mark that ends the paragraph
// ends what is after its last break. Its zero value is ready to use.
type Breaker struct {
	pending   Break
	pendingIn *[]Block
}

// Add adds p, read, to blocks, split at breaks, those of its runs, in
// order.
func (b *Breaker) Add(blocks *[]Block, p *Paragraph, breaks []RunBreak) {
	if b.pending != NoBreak && b.pendingIn == blocks && p.Format.BreakBefore.Value != PageBreak {
		p.Format.BreakBefore = Some(b.pending)
	}
	b.pending, b.pendingIn = NoBreak, nil
	runs, kept := p.Runs, breaks[:0:0]
	for _, br := range breaks {
		if br.At <= len(runs) && (len(kept) == 0 || br.At >= kept[len(kept)-1].At) {
			kept = append(kept, br)
		}
	}
	if len(kept) == 0 {
		*blocks = append(*blocks, p)
		return
	}
	mark := p.HiddenMark
	p.Runs, p.HiddenMark = runs[:kept[0].At:kept[0].At], Opt[bool]{}
	out := []*Paragraph{p}
	for i, br := range kept {
		end := len(runs)
		if i+1 < len(kept) {
			end = kept[i+1].At
		}
		seg := runs[br.At:end:end]
		last := out[len(out)-1]
		switch {
		case len(out) == 1 && len(last.Runs) == 0:
			if last.Format.BreakBefore.Value != PageBreak {
				last.Format.BreakBefore = Some(br.Kind)
			}
			last.Runs = seg
		case len(seg) == 0 && i == len(kept)-1:
			b.pending, b.pendingIn = br.Kind, blocks
		default:
			q := &Paragraph{Style: p.Style, Format: p.Format, Runs: seg}
			q.Format.BreakBefore = Some(br.Kind)
			out = append(out, q)
		}
	}
	if b.pending == NoBreak {
		out[len(out)-1].HiddenMark = mark
	}
	for _, q := range out {
		*blocks = append(*blocks, q)
	}
}

// Break makes what blocks take next, a paragraph or a table, start on a new
// page or column, as a section does.
func (b *Breaker) Break(blocks *[]Block, kind Break) { b.pending, b.pendingIn = kind, blocks }

// Take returns what the next one of blocks starts on, a table, which the
// caller makes start there with StartAt once it is read.
func (b *Breaker) Take(blocks *[]Block) Break {
	kind := b.pending
	if b.pendingIn != blocks {
		kind = NoBreak
	}
	b.pending, b.pendingIn = NoBreak, nil
	return kind
}

// End adds the break that ended the last paragraph of blocks, the text of
// a body, header, footer or cell read, as an empty paragraph that starts on
// a new page or column.
func (b *Breaker) End(blocks *[]Block) {
	if kind := b.Take(blocks); kind != NoBreak {
		*blocks = append(*blocks, &Paragraph{Format: ParagraphFormat{BreakBefore: Some(kind)}})
	}
}

// StartAt makes block i of blocks, if there is one, start on a new page or
// column: a paragraph does it itself, a table the first paragraph of its
// first cell, or, for a column, which cells do not start, an empty one
// before the table.
func StartAt(blocks *[]Block, i int, kind Break) {
	if i >= len(*blocks) || kind == NoBreak {
		return
	}
	var p *Paragraph
	switch b := (*blocks)[i].(type) {
	case *Paragraph:
		p = b
	case *Table:
		if kind == PageBreak && b.Columns() > 0 {
			first := &b.Cells[0][0]
			if len(first.Paragraphs) == 0 {
				first.Paragraphs = []*Paragraph{{}}
			}
			p = first.Paragraphs[0]
		}
	}
	if p == nil {
		p = &Paragraph{}
		*blocks = slices.Insert(*blocks, i, Block(p))
	}
	if p.Format.BreakBefore.Value != PageBreak {
		p.Format.BreakBefore = Some(kind)
	}
}
