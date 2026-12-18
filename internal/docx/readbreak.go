package docx

import "github.com/b0r1ssh/kells/internal/model"

// runBreak is a page or column break, of a w:br, in the paragraph read,
// before its run at.
type runBreak struct {
	at   int
	kind model.Break
}

// addParagraph adds p, read, to blocks, split at the page and column
// breaks of its runs, as LibreOffice reads them: the runs after a break go
// to a paragraph of the same style and format, out of any list, that
// starts on a new page or column. A break that starts p starts p itself on
// a new page or column; one that ends it, the paragraph after it.
func (r *reader) addParagraph(blocks *[]model.Block, p *model.Paragraph) {
	if r.pending != model.NoBreak && r.pendingIn == blocks && p.Format.BreakBefore.Value != model.PageBreak {
		p.Format.BreakBefore = model.Some(r.pending)
	}
	r.pending, r.pendingIn = model.NoBreak, nil
	runs, breaks := p.Runs, r.breaks[:0:0]
	for _, b := range r.breaks {
		if b.at <= len(runs) && (len(breaks) == 0 || b.at >= breaks[len(breaks)-1].at) {
			breaks = append(breaks, b)
		}
	}
	if len(breaks) == 0 {
		*blocks = append(*blocks, p)
		return
	}
	p.Runs = runs[:breaks[0].at:breaks[0].at]
	out := []*model.Paragraph{p}
	for i, b := range breaks {
		end := len(runs)
		if i+1 < len(breaks) {
			end = breaks[i+1].at
		}
		seg := runs[b.at:end:end]
		last := out[len(out)-1]
		switch {
		case len(out) == 1 && len(last.Runs) == 0:
			if last.Format.BreakBefore.Value != model.PageBreak {
				last.Format.BreakBefore = model.Some(b.kind)
			}
			last.Runs = seg
		case len(seg) == 0 && i == len(breaks)-1:
			r.pending, r.pendingIn = b.kind, blocks
		default:
			q := &model.Paragraph{Style: p.Style, Format: p.Format, Runs: seg}
			q.Format.BreakBefore = model.Some(b.kind)
			out = append(out, q)
		}
	}
	for _, q := range out {
		*blocks = append(*blocks, q)
	}
}

// endBreak adds the break that ended the last paragraph of blocks, the
// text of a body, header, footer or cell read or before a table, as an
// empty paragraph that starts on a new page or column.
func (r *reader) endBreak(blocks *[]model.Block) {
	if r.pending != model.NoBreak && r.pendingIn == blocks {
		*blocks = append(*blocks, &model.Paragraph{Format: model.ParagraphFormat{BreakBefore: model.Some(r.pending)}})
	}
	r.pending, r.pendingIn = model.NoBreak, nil
}
