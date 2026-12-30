package model

import (
	"fmt"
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

// TestSectionBreaks checks what a section starts on: the block it starts
// with, a table by its first cell, or an empty paragraph before one that
// starts a column.
func TestSectionBreaks(t *testing.T) {
	t.Parallel()

	var b Breaker
	var blocks []Block
	b.Add(&blocks, runs("one"), nil)
	b.Break(&blocks, PageBreak)
	b.Add(&blocks, runs("two"), nil)
	b.Break(&blocks, ColumnBreak)
	b.End(&blocks)
	if got := texts(blocks); !reflect.DeepEqual(got, []string{"one", "page|two", "column|"}) {
		t.Errorf("sections as %q", got)
	}
	b.Break(&blocks, PageBreak)
	if a, c, d := b.Take(new([]Block)), b.Take(&blocks), b.Take(&blocks); a != NoBreak || c != NoBreak || d != NoBreak {
		t.Errorf("breaks taken in other blocks: %v, %v, %v", a, c, d)
	}
	b.Break(&blocks, PageBreak)
	if a, c := b.Take(&blocks), b.Take(&blocks); a != PageBreak || c != NoBreak {
		t.Errorf("a break taken twice: %v, %v", a, c)
	}

	empty, full := &Table{Cells: [][]TableCell{{{}, {}}}}, &Table{Cells: [][]TableCell{{{Paragraphs: []*Paragraph{runs("cell"), runs("more")}}}}}
	blocks = []Block{runs("one"), runs("two"), empty, full, &Table{}, runs("three")}
	StartAt(&blocks, 6, PageBreak) // no block
	StartAt(&blocks, 5, ColumnBreak)
	StartAt(&blocks, 4, PageBreak)
	StartAt(&blocks, 3, ColumnBreak)
	StartAt(&blocks, 3, NoBreak)
	StartAt(&blocks, 2, PageBreak)
	StartAt(&blocks, 1, PageBreak)
	StartAt(&blocks, 1, ColumnBreak) // on a new page already
	var got []string
	for _, b := range blocks {
		if table, ok := b.(*Table); ok {
			got = append(got, fmt.Sprintf("table: %t", table.StartsPage()))
			continue
		}
		got = append(got, texts([]Block{b})...)
	}
	if want := []string{"one", "page|two", "table: true", "column|", "table: false", "page|", "table: false", "column|three"}; !reflect.DeepEqual(got, want) {
		t.Errorf("blocks start as %q, want %q", got, want)
	}
	StartAt(&blocks, 4, PageBreak)
	if ps := full.Cells[0][0].Paragraphs; !full.StartsPage() || len(ps) != 2 || ps[0].Text() != "cell" || ps[1].Format.BreakBefore.Set {
		t.Errorf("a table on a new page with %q in its first cell", texts([]Block{ps[0], ps[1]}))
	}
}

// TestOwnHeaders checks that the pages of a kind get empty headers of their
// own, unless they have some, or the document has none.
func TestOwnHeaders(t *testing.T) {
	t.Parallel()

	d := &Document{}
	d.OwnHeaders(FirstPage)
	if d.HasHeaders(FirstPage) {
		t.Error("a first page of its own in a document without headers")
	}
	d.Footers[AllPages] = &HeaderFooter{}
	own := &HeaderFooter{}
	d.Footers[EvenPages] = own
	d.OwnHeaders(FirstPage)
	d.OwnHeaders(EvenPages)
	if d.Headers != [HeaderKinds]*HeaderFooter{} || d.Footers[FirstPage] == nil || d.Footers[EvenPages] != own {
		t.Errorf("headers %v, footers %v", d.Headers, d.Footers)
	}
	d = &Document{Headers: [HeaderKinds]*HeaderFooter{own}, Footers: [HeaderKinds]*HeaderFooter{own}}
	d.OwnHeaders(FirstPage)
	if h := d.Headers[FirstPage]; h == nil || h == own || d.HasHeaders(EvenPages) {
		t.Errorf("under a header: headers %v, footers %v", d.Headers, d.Footers)
	}
}
