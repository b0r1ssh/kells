package kells

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// reread writes doc and reads it back.
func reread(t *testing.T, doc *Document) *Document {
	t.Helper()

	var b bytes.Buffer
	check(t, doc.Write(&b))
	read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
	check(t, err)
	return read
}

// blockTexts returns the text of each block, a table as its cells between
// brackets, row by row.
func blockTexts(blocks []Block) []string {
	var texts []string
	for _, b := range blocks {
		switch b := b.(type) {
		case *Paragraph:
			texts = append(texts, b.Text())
		case *Table:
			var cells []string
			for r := 1; r <= b.Rows(); r++ {
				for c := 1; c <= b.Columns(); c++ {
					cell, _ := b.Cell(r, c)
					cells = append(cells, cell.Text())
				}
			}
			texts = append(texts, "["+strings.Join(cells, "|")+"]")
		}
	}
	return texts
}

func TestEditBlocks(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		a := doc.AddParagraph("a")
		c := doc.AddParagraph("c")
		table, _ := doc.AddTable(1, 2)
		cell, _ := table.Cell(1, 1)
		x := cell.AddParagraph("x")
		h, _ := doc.AddHeader(AllPages)
		hp := h.AddParagraph("header")

		_, err := doc.InsertParagraphBefore(c, "b")
		check(t, err)
		_, err = doc.InsertParagraphAfter(table, "after")
		check(t, err)
		_, err = doc.InsertParagraphBefore(table, "before")
		check(t, err)
		_, err = doc.InsertParagraphAfter(x, "y")
		check(t, err)
		_, err = doc.InsertParagraphBefore(hp, "top")
		check(t, err)
		t2, err := doc.InsertTableAfter(a, 1, 1)
		check(t, err)
		c2, _ := t2.Cell(1, 1)
		c2.AddParagraph("t2")
		gone, err := doc.InsertParagraphAfter(c, "gone")
		check(t, err)
		check(t, doc.RemoveParagraph(gone))

		want := []string{"a", "[t2]", "b", "c", "before", "[x\ny|]", "after"}
		if got := blockTexts(doc.Blocks()); !slices.Equal(got, want) {
			t.Fatalf("%v: blocks %q, want %q", format, got, want)
		}
		if got := blockTexts(h.Blocks()); !slices.Equal(got, []string{"top", "header"}) {
			t.Errorf("%v: header %q", format, got)
		}
		read := reread(t, doc)
		if got := blockTexts(read.Blocks()); !slices.Equal(got, want) {
			t.Errorf("%v: blocks read %q, want %q", format, got, want)
		}
		rh, _ := read.Header(AllPages)
		if got := blockTexts(rh.Blocks()); !slices.Equal(got, []string{"top", "header"}) {
			t.Errorf("%v: header read %q", format, got)
		}

		// Editing what was read.
		rb := read.Blocks()
		check(t, read.RemoveTable(rb[1].(*Table)))
		check(t, read.RemoveParagraph(rb[0].(*Paragraph)))
		rt := rb[5].(*Table)
		rc, _ := rt.Cell(1, 1)
		check(t, read.RemoveParagraph(rc.Paragraphs()[0]))
		check(t, read.RemoveParagraph(rh.Paragraphs()[0]))
		want = []string{"b", "c", "before", "[y|]", "after"}
		if got := blockTexts(reread(t, read).Blocks()); !slices.Equal(got, want) {
			t.Errorf("%v: blocks edited %q, want %q", format, got, want)
		}
	}
}

func TestEditBlockErrors(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	other, _ := NewDocument(Docx)
	p := doc.AddParagraph("p")
	foreign := other.AddParagraph("other")
	table, _ := doc.AddTable(1, 1)
	cell, _ := table.Cell(1, 1)
	inCell := cell.AddParagraph("cell")
	pres, _ := NewPresentation(Pptx)
	slide := pres.AddSlide()
	box := slide.AddTextBox(Rect{Width: Inch(1), Height: Inch(1)}, "box")
	var nilParagraph *Paragraph

	for name, at := range map[string]Block{"foreign": foreign, "slide": box.Paragraphs()[0], "nil": nil, "nil paragraph": nilParagraph} {
		if _, err := doc.InsertParagraphBefore(at, "x"); err == nil {
			t.Errorf("%s: inserted", name)
		}
		if _, err := doc.InsertTableAfter(at, 1, 1); err == nil {
			t.Errorf("%s: table inserted", name)
		}
	}
	if err := doc.RemoveParagraph(foreign); err == nil {
		t.Error("removed a paragraph of another document")
	}
	if _, err := doc.InsertTableBefore(inCell, 1, 1); err == nil {
		t.Error("table inserted in a cell")
	}
	if _, err := doc.InsertTableBefore(p, 0, 1); err == nil {
		t.Error("table of no rows inserted")
	}
	check(t, doc.RemoveParagraph(p))
	if err := doc.RemoveParagraph(p); err == nil {
		t.Error("removed twice")
	}
	if _, err := doc.InsertParagraphAfter(p, "x"); err == nil {
		t.Error("inserted after a paragraph removed")
	}
	check(t, doc.RemoveTable(table))
	if err := doc.RemoveTable(table); err == nil {
		t.Error("table removed twice")
	}
}

func TestEditRuns(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("")
		b := p.AddText("b")
		b.SetBold(true)
		d := p.AddText("d")
		a, err := p.InsertTextBefore(b, "a ")
		check(t, err)
		a.SetItalic(true)
		_, err = p.InsertTextAfter(p.Runs()[1], " c ")
		check(t, err)
		pic, err := p.AddPicture(Rect{}, testPNG(t, 4, 4))
		check(t, err)
		page, err := p.AddPageNumber()
		check(t, err)
		if p.Text() != "a b c d" || page.Field() != PageNumberField || d.Text() != "d" {
			t.Fatalf("%v: text %q, its last run %q", format, p.Text(), d.Text())
		}
		check(t, p.RemoveRun(d))
		check(t, p.RemoveShape(pic))
		if err := p.RemoveShape(pic); err == nil {
			t.Errorf("%v: drawing removed twice", format)
		}
		runs := p.Runs()
		if len(runs) != 4 || runs[3].Field() != PageNumberField {
			t.Fatalf("%v: %d runs", format, len(runs))
		}
		_, err = p.InsertTextAfter(runs[3], " end")
		check(t, err)
		runs[3].SetText("1")
		if runs[3].Field() != NoField {
			t.Errorf("%v: the field stayed", format)
		}
		if got := p.Text(); got != "a b c 1 end" {
			t.Errorf("%v: text %q", format, got)
		}
		for _, r := range []*Run{d, nil} {
			if err := p.RemoveRun(r); err == nil {
				t.Errorf("%v: removed a run out of the paragraph", format)
			}
		}
		other := doc.AddParagraph("other")
		if err := p.RemoveRun(other.Runs()[0]); err == nil {
			t.Errorf("%v: removed a run of another paragraph", format)
		}

		read := reread(t, doc).Paragraphs()[0]
		if got := read.Text(); got != "a b c 1 end" {
			t.Errorf("%v: text read %q", format, got)
		}
		rr := read.Runs()
		if bold, _ := rr[1].Bold(); !bold || rr[1].Text() != "b" {
			t.Errorf("%v: b lost its formatting", format)
		}
		if italic, _ := rr[0].Italic(); !italic || rr[0].Text() != "a " {
			t.Errorf("%v: the run inserted read %q", format, rr[0].Text())
		}

		rr[1].SetText("B")
		read.SetText("all\tnew")
		if italic, _ := read.Runs()[0].Italic(); !italic || len(read.Runs()) != 1 || read.Text() != "all\tnew" {
			t.Errorf("%v: SetText gave %q", format, read.Text())
		}
		read.SetText("")
		if len(read.Runs()) != 0 {
			t.Errorf("%v: SetText of nothing left runs", format)
		}
	}
}

// TestKeptRuns edits a paragraph around runs taken before: each stays its piece of
// text, and one removed changes nothing of the paragraph.
func TestKeptRuns(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	box := pres.AddSlide().AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "")
	doc, _ := NewDocument(Odt)
	for name, p := range map[string]*Paragraph{"document": doc.AddParagraph(""), "text box": addParagraph(t, box, "")} {
		one, two, three, link := p.AddText("one"), p.AddText("two"), p.AddText("three"), p.AddLink("", "https://example.com")
		zero, err := p.InsertTextBefore(one, "zero ")
		check(t, err)
		two.SetBold(true)
		check(t, p.RemoveRun(one))
		one.SetText("lost")
		one.SetItalic(true)
		_, err = p.InsertTextAfter(two, " ")
		check(t, err)
		three.SetText("THREE")
		var bold []string
		for _, r := range p.Runs() {
			if b, _ := r.Bold(); b {
				bold = append(bold, r.Text())
			}
			if i, _ := r.Italic(); i {
				t.Errorf("%s: %q took the format of the run removed", name, r.Text())
			}
		}
		if p.Text() != "zero two THREE" || !slices.Equal(bold, []string{"two"}) || link.Link() == "" {
			t.Errorf("%s: text %q, bold %q", name, p.Text(), bold)
		}

		p.SetText("new")
		if zero.Text() != "new" || two.Text() != "two" {
			t.Errorf("%s: SetText left the runs %q and %q", name, zero.Text(), two.Text())
		}
		two.SetText("lost")
		zero.SetBold(true)
		if b, _ := p.Runs()[0].Bold(); p.Text() != "new" || !b {
			t.Errorf("%s: text %q, bold %v", name, p.Text(), b)
		}
		p.AddText(" end")
		for _, r := range p.Runs() {
			check(t, p.RemoveRun(r))
		}
		if len(p.Runs()) != 0 {
			t.Errorf("%s: runs left: %q", name, p.Text())
		}
	}
}

// spans returns the span of each cell of t, row by row, as "rows×columns".
func spans(t *Table) string {
	var b strings.Builder
	for r := 1; r <= t.Rows(); r++ {
		for c := 1; c <= t.Columns(); c++ {
			rows, columns := t.CellSpan(r, c)
			b.WriteByte(byte('0' + rows))
			b.WriteByte(byte('0' + columns))
			b.WriteByte(' ')
		}
		b.WriteByte('/')
	}
	return b.String()
}

func TestEditTableRowsAndColumns(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		table, _ := doc.AddTable(3, 3)
		check(t, table.SetColumnWidths(Inch(1), Inch(2), Inch(3)))
		for r := 1; r <= 3; r++ {
			for c := 1; c <= 3; c++ {
				cell, _ := table.Cell(r, c)
				cell.AddParagraph(string(rune('a' + (r-1)*3 + c - 1)))
			}
		}
		first, _ := table.Cell(1, 1)
		first.SetFillColor(RGB(0xFF, 0, 0))
		check(t, table.MergeCells(1, 1, 2, 2))

		check(t, table.InsertRow(2)) // through the merge
		check(t, table.InsertRow(1)) // before it
		check(t, table.InsertRow(6)) // last
		if got, want := spans(table), "11 11 11 /32 00 11 /00 00 11 /00 00 11 /11 11 11 /11 11 11 /"; got != want {
			t.Fatalf("%v: spans %s, want %s", format, got, want)
		}
		top, _ := table.Cell(1, 1)
		if fill, ok := top.FillColor(); !ok || fill != RGB(0xFF, 0, 0) {
			t.Errorf("%v: the first row took no fill", format)
		}
		check(t, table.InsertColumn(2))
		check(t, table.InsertColumn(5))
		if w := table.ColumnWidths(); !slices.Equal(w, []Length{Inch(1), Inch(1), Inch(2), Inch(3), Inch(3)}) {
			t.Errorf("%v: widths %v", format, w)
		}
		check(t, table.RemoveColumn(1)) // the first column of the merge
		check(t, table.RemoveRow(2))    // the first row of the merge
		if got, want := spans(table), "11 11 11 11 /22 00 11 11 /00 00 11 11 /11 11 11 11 /11 11 11 11 /"; got != want {
			t.Errorf("%v: spans %s, want %s", format, got, want)
		}
		if got := blockTexts([]Block{table})[0]; got != "[||||a|||||e|f|||h|i|||||]" {
			t.Errorf("%v: cells %q", format, got)
		}
		merged, _ := table.Cell(2, 1)
		if merged.Text() != "a" {
			t.Errorf("%v: merged cell %q, want a", format, merged.Text())
		}

		read := reread(t, doc).Tables()[0]
		if got, want := spans(read), spans(table); got != want {
			t.Errorf("%v: spans read %s, want %s", format, got, want)
		}
		if got := blockTexts([]Block{read}); got[0] != "[||||a||||||f|||h|i|||||]" {
			t.Errorf("%v: cells read %q", format, got[0])
		}
	}
}

func TestEditTableErrors(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	table, _ := doc.AddTable(1, 1)
	for _, err := range []error{table.InsertRow(0), table.InsertRow(3), table.InsertColumn(0), table.InsertColumn(3),
		table.RemoveRow(1), table.RemoveColumn(1), table.RemoveRow(2), table.RemoveColumn(0)} {
		if err == nil {
			t.Error("no error")
		}
	}
	wide, _ := doc.AddTable(1, 2)
	check(t, wide.SetColumnWidths(Inch(11), Inch(10)))
	if err := wide.InsertColumn(1); err == nil {
		t.Error("columns past 22 inches")
	}
	full, _ := doc.AddTable(1, maxTableColumns)
	if err := full.InsertColumn(1); err == nil {
		t.Error("past 63 columns")
	}
}

func TestRemoveListsAndStyles(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		bullets := doc.AddBulletList()
		numbers := doc.AddNumberedList()
		bullets.AddItem("bullet", 1)
		numbers.AddItem("number", 1)
		base, _ := doc.AddParagraphStyle("Base")
		base.SetBold(true)
		derived, _ := doc.AddParagraphStyle("Derived")
		check(t, derived.SetBasedOn("Base"))
		check(t, base.SetNextStyle("Base"))
		strong, _ := doc.AddCharacterStyle("Strong")
		p := doc.AddParagraph("")
		check(t, p.SetStyle("base"))
		check(t, p.AddText("x").SetStyle("Strong"))

		check(t, doc.RemoveList(bullets))
		if err := doc.RemoveList(bullets); err == nil {
			t.Errorf("%v: list removed twice", format)
		}
		check(t, doc.RemoveParagraphStyle("BASE"))
		check(t, doc.RemoveCharacterStyle(strong.Name()))
		for _, name := range []StyleName{"Normal", "heading 2", "Title", "Base"} {
			if err := doc.RemoveParagraphStyle(name); err == nil {
				t.Errorf("%v: removed %s", format, name)
			}
		}
		if err := doc.RemoveCharacterStyle("Derived"); err == nil {
			t.Errorf("%v: removed a paragraph style as a character style", format)
		}

		read := reread(t, doc)
		if n := len(read.Lists()); n != 1 {
			t.Errorf("%v: %d lists", format, n)
		}
		ps := read.Paragraphs()
		if _, _, ok := ps[0].List(); ok {
			t.Errorf("%v: the bullet is still in a list", format)
		}
		if _, _, ok := ps[1].List(); !ok {
			t.Errorf("%v: the number left its list", format)
		}
		if ps[2].Style() != "" || ps[2].Runs()[0].Style() != "" {
			t.Errorf("%v: styles %q and %q kept", format, ps[2].Style(), ps[2].Runs()[0].Style())
		}
		d, ok := read.ParagraphStyle("Derived")
		if !ok || d.BasedOn() != "Normal" {
			t.Errorf("%v: Derived based on %q", format, d.BasedOn())
		}
		if _, ok := read.ParagraphStyle("Base"); ok {
			t.Errorf("%v: Base read", format)
		}
	}
}
