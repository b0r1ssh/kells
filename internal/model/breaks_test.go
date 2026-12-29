package model

import (
	"reflect"
	"testing"
)

// texts returns the paragraphs of blocks as their texts and breaks.
func texts(blocks []Block) []string {
	out := make([]string, 0, len(blocks))
	for _, b := range blocks {
		p := b.(*Paragraph)
		s := p.Text()
		switch p.Format.BreakBefore.Value {
		case PageBreak:
			s = "page|" + s
		case ColumnBreak:
			s = "column|" + s
		}
		out = append(out, s)
	}
	return out
}

// runs returns a paragraph of a run for each text.
func runs(ts ...string) *Paragraph {
	p := &Paragraph{Style: "Body"}
	for _, t := range ts {
		p.Runs = append(p.Runs, &Run{Text: t})
	}
	return p
}

func TestBreaker(t *testing.T) {
	t.Parallel()

	var b Breaker
	var blocks []Block
	b.Add(&blocks, runs("plain"), nil)
	b.Add(&blocks, runs("a", "b", "c"), []RunBreak{{1, PageBreak}, {2, ColumnBreak}})
	b.Add(&blocks, runs("starts"), []RunBreak{{0, PageBreak}})
	b.Add(&blocks, runs("ends"), []RunBreak{{1, PageBreak}, {0, ColumnBreak}, {9, PageBreak}}) // out of order or of the runs: left out
	b.Add(&blocks, runs("after the end"), nil)
	b.Add(&blocks, runs("last"), []RunBreak{{1, ColumnBreak}})
	b.End(&blocks)
	want := []string{"plain", "a", "page|b", "column|c", "page|starts", "ends", "page|after the end", "last", "column|"}
	if got := texts(blocks); !reflect.DeepEqual(got, want) {
		t.Errorf("split as %q, want %q", got, want)
	}
	if p := blocks[2].(*Paragraph); p.Style != "Body" {
		t.Errorf("the part after a break of style %q", p.Style)
	}

	// A break that ends the text of a cell starts nothing out of it.
	cell, body := make([]Block, 0, 2), make([]Block, 0, 1)
	b.Add(&cell, runs("cell"), []RunBreak{{1, PageBreak}})
	b.Add(&body, runs("body"), nil)
	b.End(&cell)
	if got := texts(append(cell, body...)); !reflect.DeepEqual(got, []string{"cell", "body"}) {
		t.Errorf("a break out of its blocks: %q", got)
	}
}
