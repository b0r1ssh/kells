package kells

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// slideTitles returns the titles of the slides, or their first text where
// they have no title.
func slideTitles(pres *Presentation) []string {
	slides := pres.Slides()
	titles := make([]string, 0, len(slides))
	for _, s := range slides {
		t, ok := s.Title()
		if !ok && len(s.Shapes()) > 0 {
			t = s.Shapes()[0].Text()
		}
		titles = append(titles, t)
	}
	return titles
}

// rereadPresentation writes pres and reads it back.
func rereadPresentation(t *testing.T, pres *Presentation) *Presentation {
	t.Helper()

	var b bytes.Buffer
	check(t, pres.Write(&b))
	read, err := ReadPresentation(bytes.NewReader(b.Bytes()), int64(b.Len()))
	check(t, err)
	return read
}

func TestEditSlides(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		for _, title := range []string{"a", "b", "c"} {
			s, _ := pres.AddSlideWithLayout(TitleContentLayout)
			check(t, s.SetTitle(title))
		}
		read := rereadPresentation(t, pres)

		s, err := read.InsertSlide(1)
		check(t, err)
		s.AddTextBox(Rect{Width: Cm(5), Height: Cm(1)}, "first")
		_, err = read.InsertSlide(5)
		check(t, err)
		check(t, read.RemoveSlide(5))
		check(t, read.MoveSlide(2, 4)) // a after c
		dup, err := read.DuplicateSlide(3)
		check(t, err)
		check(t, dup.SetTitle("c copy"))
		_, err = dup.AddContentParagraph("only in the copy", 1)
		check(t, err)
		want := []string{"first", "b", "c", "c copy", "a"}
		if got := slideTitles(read); !slices.Equal(got, want) {
			t.Fatalf("%v: slides %q, want %q", format, got, want)
		}
		if n := len(read.Slides()[2].ContentParagraphs()); n != 0 {
			t.Errorf("%v: the copy changed the slide: %d paragraphs", format, n)
		}
		for _, err := range []error{read.RemoveSlide(0), read.RemoveSlide(6), read.MoveSlide(1, 6), func() error { _, err := read.InsertSlide(7); return err }(),
			func() error { _, err := read.DuplicateSlide(0); return err }()} {
			if err == nil {
				t.Errorf("%v: no error out of the slides", format)
			}
		}
		again := rereadPresentation(t, read)
		if got := slideTitles(again); !slices.Equal(got, want) {
			t.Errorf("%v: slides read %q, want %q", format, got, want)
		}
		if got := again.Slides()[3].ContentParagraphs(); len(got) != 1 || got[0].Text() != "only in the copy" {
			t.Errorf("%v: content of the copy read %d paragraphs", format, len(got))
		}
	}
}

func TestDuplicateSlideCopiesAll(t *testing.T) {
	t.Parallel()

	pres := objectsPresentation(t, Pptx)
	pres.Slides()[0].SetNotes("notes")
	dup, err := pres.DuplicateSlide(1)
	check(t, err)
	orig := pres.Slides()[0]
	dup.Shapes()[0].SetAltText("changed")
	dup.SetNotes("other")
	tb, _ := pres.Slides()[3].Shapes()[0].Table() // the table of the slide after the copy
	dupTable, err := pres.DuplicateSlide(4)
	check(t, err)
	dt, _ := dupTable.Shapes()[0].Table()
	check(t, dt.InsertRow(1))
	cell, _ := dt.Cell(2, 1)
	cell.AddParagraph("more")
	if orig.Shapes()[0].AltText() == "changed" || orig.Notes() != "notes" {
		t.Error("the copy of a slide shares its shapes or notes")
	}
	if tb.Rows() == dt.Rows() {
		t.Error("the copy of a slide shares its table")
	}
	if c, _ := tb.Cell(1, 1); strings.Contains(c.Text(), "more") {
		t.Error("the copy of a slide shares the paragraphs of its cells")
	}
}

func TestSetLayout(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s, _ := pres.AddSlideWithLayout(TitleLayout)
		check(t, s.SetTitle("Title"))
		check(t, s.SetSubtitle("becomes content"))
		box := s.AddTextBox(Rect{X: Cm(1), Y: Cm(1), Width: Cm(4), Height: Cm(1)}, "box")

		check(t, s.SetLayout(layoutOf(t, pres, TitleContentLayout)))
		if title, _ := s.Title(); title != "Title" || s.Layout().Kind() != TitleContentLayout {
			t.Errorf("%v: title %q, layout %v", format, title, s.Layout().Kind())
		}
		content := s.ContentParagraphs()
		if len(content) != 1 || content[0].Text() != "becomes content" {
			t.Errorf("%v: content %d paragraphs", format, len(content))
		}
		ph, _ := s.Placeholder(ContentPlaceholder)
		if ph.Frame() != (Rect{X: 838200, Y: 1825625, Width: 10515600, Height: 4351338}) {
			t.Errorf("%v: content at %+v", format, ph.Frame())
		}

		check(t, s.SetLayout(layoutOf(t, pres, BlankLayout)))
		if _, ok := s.Placeholder(TitlePlaceholder); ok || len(s.Shapes()) != 3 {
			t.Errorf("%v: blank slide of %d shapes", format, len(s.Shapes()))
		}
		check(t, s.SetLayout(layoutOf(t, pres, TitleLayout))) // the title, a text box now, stays one
		if sub, ok := s.Subtitle(); !ok || sub != "" {
			t.Errorf("%v: subtitle %q", format, sub)
		}
		other, _ := NewPresentation(format)
		removed := layoutOf(t, pres, TwoContentLayout)
		check(t, pres.Masters()[0].RemoveLayout(removed))
		for what, l := range map[string]*Layout{"no layout": nil, "a layout of another presentation": layoutOf(t, other, TitleLayout), "a layout removed": removed} {
			if err := s.SetLayout(l); err == nil {
				t.Errorf("%v: %s set", format, what)
			}
		}
		check(t, s.RemoveShape(box))
		if err := s.RemoveShape(box); err == nil {
			t.Errorf("%v: shape removed twice", format)
		}
		read := rereadPresentation(t, pres)
		rs := read.Slides()[0]
		if rs.Layout().Kind() != TitleLayout || len(rs.Shapes()) != 4 {
			t.Errorf("%v: read %v of %d shapes", format, rs.Layout().Kind(), len(rs.Shapes()))
		}
	}
}

func TestEditShapeAndNotesParagraphs(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s, _ := pres.AddSlideWithLayout(TitleContentLayout)
		one, _ := s.AddContentParagraph("one", 1)
		three, _ := s.AddContentParagraph("three", 2)
		s.SetNotes("first\nlast")
		read := rereadPresentation(t, pres)

		rs := read.Slides()[0]
		content, _ := rs.Placeholder(ContentPlaceholder)
		ps := content.Paragraphs()
		two, err := content.InsertParagraphAfter(ps[0], "two")
		check(t, err)
		_, err = content.InsertParagraphBefore(ps[1], "two and a half")
		check(t, err)
		check(t, content.RemoveParagraph(two))
		if err := content.RemoveParagraph(two); err == nil {
			t.Errorf("%v: paragraph removed twice", format)
		}
		if _, err := content.InsertParagraphAfter(one, "x"); err == nil {
			t.Errorf("%v: inserted after a paragraph of another presentation", format)
		}
		notes := rs.NotesParagraphs()
		_, err = rs.InsertNotesParagraphAfter(notes[0], "middle")
		check(t, err)
		_, err = rs.InsertNotesParagraphBefore(notes[0], "top")
		check(t, err)
		check(t, rs.RemoveNotesParagraph(notes[1]))

		again := rereadPresentation(t, read).Slides()[0]
		var texts []string
		var levels []int
		for _, p := range again.ContentParagraphs() {
			texts = append(texts, p.Text())
			levels = append(levels, p.Level())
		}
		if !slices.Equal(texts, []string{"one", "two and a half", "three"}) || !slices.Equal(levels, []int{1, 2, 2}) {
			t.Errorf("%v: content %q at levels %v", format, texts, levels)
		}
		if got := again.Notes(); got != "top\nfirst\nmiddle" {
			t.Errorf("%v: notes %q", format, got)
		}
		_ = three
	}
}
