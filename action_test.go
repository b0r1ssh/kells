package kells

import (
	"bytes"
	"testing"
)

// TestSlideClickActions writes and reads each action of a click on the
// shapes of a slide, a jump to a slide that moves and one that goes.
func TestSlideClickActions(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		first := pres.AddSlide()
		gone := pres.AddSlide()
		second := pres.AddSlide()
		actions := []ClickAction{
			{Kind: OpenLink, Target: "https://example.com/"},
			{Kind: GoToSlide, Slide: second},
			{Kind: NextSlide}, {Kind: PreviousSlide}, {Kind: FirstSlide}, {Kind: LastSlide},
			{Kind: LastViewedSlide}, {Kind: EndShow},
			{Kind: RunProgram, Target: "notepad.exe"},
			{Kind: GoToSlide, Slide: gone},
		}
		for i, a := range actions {
			sh := first.AddShape(Rectangle, Rect{X: Cm(float64(i)), Width: Cm(1), Height: Cm(1)})
			check(t, sh.SetClickAction(a))
		}
		pic, err := first.AddPicture(Rect{Y: Cm(5), Width: Cm(1), Height: Cm(1)}, testPNG(t, 2, 2))
		check(t, err)
		check(t, pic.SetLink("../local.pdf"))
		a := first.AddShape(Ellipse, Rect{Y: Cm(8), Width: Cm(1), Height: Cm(1)})
		b := first.AddShape(Ellipse, Rect{X: Cm(2), Y: Cm(8), Width: Cm(1), Height: Cm(1)})
		check(t, b.SetClickAction(ClickAction{Kind: EndShow}))
		g, err := first.GroupShapes(a, b)
		check(t, err)
		check(t, g.SetLink("https://example.com/group"))
		check(t, pres.MoveSlide(3, 2)) // the jump follows its slide, now second
		check(t, pres.RemoveSlide(3))  // and goes with its slide, now third

		var buf bytes.Buffer
		check(t, pres.Write(&buf))
		read, err := ReadPresentation(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		check(t, err)
		slides := read.Slides()
		if len(slides) != 2 {
			t.Fatalf("%v: %d slides", format, len(slides))
		}
		got := slides[0].Shapes()
		if len(got) != len(actions)+2 {
			t.Fatalf("%v: %d shapes", format, len(got))
		}
		for i, want := range actions[:len(actions)-1] {
			a := got[i].ClickAction()
			switch {
			case want.Kind == GoToSlide:
				if a.Kind != GoToSlide || a.Slide == nil || a.Slide.model != slides[1].model {
					t.Errorf("%v: shape %d goes to %+v, want the last slide", format, i, a)
				}
			case a != want:
				t.Errorf("%v: shape %d does %+v, want %+v", format, i, a, want)
			}
		}
		if a := got[len(actions)-1].ClickAction(); a.Kind != NoAction {
			t.Errorf("%v: a jump to a slide gone does %+v", format, a)
		}
		if l := got[len(actions)].Link(); l != "../local.pdf" {
			t.Errorf("%v: picture opens %q", format, l)
		}
		rg := got[len(actions)+1]
		if rg.Link() != "https://example.com/group" || rg.Shapes()[1].ClickAction().Kind != EndShow || rg.Shapes()[0].ClickAction().Kind != NoAction {
			t.Errorf("%v: group opens %q, its shapes do %v and %v", format, rg.Link(), rg.Shapes()[0].ClickAction(), rg.Shapes()[1].ClickAction())
		}
	}
}

// TestDrawingLinks writes and reads the links of the drawings of
// documents and sheets.
func TestDrawingLinks(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("links")
		rect, err := p.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
		check(t, err)
		check(t, rect.SetLink("https://example.com/rect"))
		pic, err := p.AddPicture(Rect{Width: Cm(1), Height: Cm(1)}, testPNG(t, 2, 2))
		check(t, err)
		check(t, pic.SetLink("https://example.com/pic"))
		a, err := p.AddShape(Ellipse, Rect{X: Cm(3), Width: Cm(1), Height: Cm(1)})
		check(t, err)
		b, err := p.AddShape(Ellipse, Rect{X: Cm(5), Width: Cm(1), Height: Cm(1)})
		check(t, err)
		check(t, b.SetLink("https://example.com/member"))
		_, err = p.GroupShapes(a, b)
		check(t, err)

		var buf bytes.Buffer
		check(t, doc.Write(&buf))
		read, err := ReadDocument(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		check(t, err)
		got := read.Paragraphs()[0].Shapes()
		if len(got) != 3 || got[0].Link() != "https://example.com/rect" || got[1].Link() != "https://example.com/pic" ||
			got[2].Shapes()[1].Link() != "https://example.com/member" || got[2].Shapes()[0].Link() != "" {
			t.Errorf("%v: links of %d drawings", format, len(got))
			for _, sh := range got {
				t.Logf("%v %q", sh.Kind(), sh.Link())
			}
		}
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sh, _ := book.AddSheet("Links")
		_, _ = book.AddSheet("Other")
		web, err := sh.AddShape(Rectangle, "B2:C3")
		check(t, err)
		check(t, web.SetLink("https://example.com/"))
		inside, err := sh.AddTextBox("E2:F3", "to Other")
		check(t, err)
		check(t, inside.SetLink("#Other!A1"))

		var buf bytes.Buffer
		check(t, book.Write(&buf))
		read, err := ReadWorkbook(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		check(t, err)
		got := read.Sheets()[0].Shapes()
		if len(got) != 2 || got[0].Link() != "https://example.com/" || got[1].Link() != "#Other!A1" {
			t.Errorf("%v: links of %d drawings", format, len(got))
			for _, s := range got {
				t.Logf("%v %q", s.Kind(), s.Link())
			}
		}
	}
}

func TestClickActionErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	sh := s.AddShape(Rectangle, Rect{Width: Cm(1), Height: Cm(1)})
	other, _ := NewPresentation(Pptx)
	for _, a := range []ClickAction{
		{Kind: ActionKind(42)},
		{Kind: OpenLink},
		{Kind: RunProgram, Target: "a\x00b"},
		{Kind: GoToSlide},
		{Kind: GoToSlide, Slide: other.AddSlide()},
	} {
		if err := sh.SetClickAction(a); err == nil {
			t.Errorf("%+v set", a)
		}
	}
	check(t, sh.SetLink("https://example.com/"))
	check(t, sh.SetLink(""))
	if a := sh.ClickAction(); a.Kind != NoAction || sh.Link() != "" {
		t.Errorf("an empty link leaves %+v", a)
	}
	doc, _ := NewDocument(Docx)
	d, err := doc.AddParagraph("").AddShape(Rectangle, Rect{})
	check(t, err)
	if err := d.SetClickAction(ClickAction{Kind: NextSlide}); err == nil {
		t.Error("a jump of the slide show for a drawing of a document")
	}
	if NextSlide.String() != "NextSlide" || ActionKind(42).String() != "ActionKind(42)" {
		t.Errorf("kinds named %s, %s", NextSlide, ActionKind(42))
	}
}
