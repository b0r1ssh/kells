package kells

import (
	"fmt"
	"strings"
	"testing"
)

// hiddenText tells what of the paragraphs of doc shows: the texts of each, those
// hidden in brackets, those a style hides in braces, its drawings after "@",
// and "|" for a mark that ends it hidden.
func hiddenText(doc *Document) string {
	var b strings.Builder
	for _, p := range doc.Paragraphs() {
		for _, r := range p.Runs() {
			if r.model.Shape != nil {
				continue
			}
			switch hidden, set := r.Hidden(); {
			case hidden:
				fmt.Fprintf(&b, "[%s]", r.Text())
			case !set && (p.Style() == "Secret" || r.Style() == "Whisper"):
				fmt.Fprintf(&b, "{%s}", r.Text())
			default:
				b.WriteString(r.Text())
			}
		}
		for _, sh := range p.Shapes() {
			b.WriteString("@")
			if sh.Hidden() {
				b.WriteString("[" + sh.Kind().String() + "]")
			} else {
				b.WriteString(sh.Kind().String())
			}
		}
		if p.model.HiddenMark.Value {
			b.WriteString("|")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// TestHiddenText hides the text of documents, by itself, with its paragraph or
// by its styles: it stays hidden once written and read, in the other format
// too.
func TestHiddenText(t *testing.T) {
	t.Parallel()

	for format, other := range map[Format]Format{Docx: Odt, Odt: Docx} {
		doc, _ := NewDocument(format)
		check(t, doc.AddParagraph("shown ").AddText("hidden").SetHidden(true))

		whole := doc.AddParagraph("whole")
		_, err := whole.AddShape(Rectangle, Rect{Width: Cm(1), Height: Cm(1)})
		check(t, err)
		if whole.Hidden() {
			t.Error("a new paragraph is hidden")
		}
		check(t, whole.SetHidden(true))
		if !whole.Hidden() {
			t.Error("SetHidden(true) did not hide the paragraph")
		}
		check(t, doc.AddParagraph("").SetHidden(true))

		secret, err := doc.AddParagraphStyle("Secret")
		check(t, err)
		check(t, secret.SetHidden(true))
		styled := doc.AddParagraph("styled ")
		check(t, styled.SetStyle("Secret"))
		check(t, styled.AddText("but shown").SetHidden(false))

		whisper, err := doc.AddCharacterStyle("Whisper")
		check(t, err)
		check(t, whisper.SetHidden(true))
		check(t, doc.AddParagraph("loud ").AddText("low").SetStyle("Whisper"))

		again := doc.AddParagraph("again")
		check(t, again.SetHidden(true))
		check(t, again.SetHidden(false))
		if again.Hidden() {
			t.Error("SetHidden(false) did not show the paragraph")
		}

		const want = "shown [hidden]\n[whole]@[rectangle]|\n|\n{styled }but shown\nloud {low}\nagain\n"
		if got := hiddenText(doc); got != want {
			t.Fatalf("%v: the document shows\n%s\nwant\n%s", format, got, want)
		}
		read := savedAs(t, doc, format.String()).(*Document)
		if got := hiddenText(read); got != want {
			t.Errorf("%v: read again, it shows\n%s\nwant\n%s", format, got, want)
		}
		for _, name := range []StyleName{"Secret", "Whisper"} {
			for _, s := range read.model.Styles {
				if s.Name == string(name) && !s.Run.Hidden.Value {
					t.Errorf("%v: the style %q hides nothing once read", format, name)
				}
			}
		}
		if got := hiddenText(savedAs(t, read, other.String()).(*Document)); got != want {
			t.Errorf("%v as %v: it shows\n%s\nwant\n%s", format, other, got, want)
		}
	}
}

// TestHiddenTextOfDrawings hides text of a text box, and a paragraph of it.
func TestHiddenTextOfDrawings(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		box, err := doc.AddParagraph("").AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "shown ")
		check(t, err)
		check(t, box.Paragraphs()[0].AddText("hidden").SetHidden(true))
		check(t, addParagraph(t, box, "whole").SetHidden(true))

		ps := reread(t, doc).Paragraphs()[0].Shapes()[0].Paragraphs()
		if len(ps) != 2 || len(ps[0].Runs()) != 2 || ps[0].Hidden() || !ps[1].Hidden() {
			t.Fatalf("%v: the text box holds %v", format, ps)
		}
		for i, want := range []bool{false, true} {
			if hidden, _ := ps[0].Runs()[i].Hidden(); hidden != want {
				t.Errorf("%v: %q is hidden: %v", format, ps[0].Runs()[i].Text(), hidden)
			}
		}
	}
}

func TestHiddenTextErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	slide := pres.AddSlide()
	notes := slide.AddNotesParagraph("notes")
	box := slide.AddTextBox(Rect{Width: Cm(5), Height: Cm(1)}, "slide").Paragraphs()[0]
	wb, _ := NewWorkbook(Xlsx)
	sheet, _ := wb.AddSheet("A")
	drawn, err := sheet.AddTextBox("B2:C3", "sheet")
	check(t, err)
	style, err := pres.AddTableStyle("Lines")
	check(t, err)
	whole, err := style.Part(TableWhole)
	check(t, err)
	for name, err := range map[string]error{
		"text of a slide":              box.Runs()[0].SetHidden(true),
		"paragraph of a slide":         box.SetHidden(true),
		"paragraph of notes":           notes.SetHidden(true),
		"text of a sheet":              drawn.Paragraphs()[0].Runs()[0].SetHidden(true),
		"paragraph of a sheet":         drawn.Paragraphs()[0].SetHidden(true),
		"table style of presentations": whole.SetHidden(true),
	} {
		if err == nil {
			t.Errorf("%s hidden", name)
		}
	}
	if hidden, set := box.Runs()[0].Hidden(); hidden || set || box.Hidden() {
		t.Error("the text of the slide is hidden")
	}
}

// hiddenShapes lists the shapes, the hidden ones in brackets, those of groups
// in parentheses.
func hiddenShapes(shapes []*Shape) string {
	names := make([]string, len(shapes))
	for i, sh := range shapes {
		name := sh.Kind().String()
		if sh.Kind() == Group {
			name += "(" + hiddenShapes(sh.Shapes()) + ")"
		}
		if sh.Hidden() {
			name = "[" + name + "]"
		}
		names[i] = name
	}
	return strings.Join(names, " ")
}

// TestHiddenShapes hides a shape of each kind, a group and a shape of another,
// in the files of the three families, then in the other format of the family.
func TestHiddenShapes(t *testing.T) {
	t.Parallel()

	t.Run("slides", func(t *testing.T) {
		t.Parallel()
		for format, other := range map[Format]Format{Pptx: Odp, Odp: Pptx} {
			pres, _ := NewPresentation(format)
			s := pres.AddSlide()
			at := func(i int) Rect { return Rect{X: Cm(float64(2 * i)), Width: Cm(1), Height: Cm(1)} }
			pic, err := s.AddPicture(at(1), testPNG(t, 2, 2))
			check(t, err)
			_, err = s.AddTable(at(3), 1, 1)
			check(t, err)
			for _, sh := range []*Shape{s.AddShape(Rectangle, at(0)), pic, s.AddTextBox(at(2), "box"), s.AddLine(Point{}, Point{X: Cm(1), Y: Cm(1)}), s.AddShape(ElbowConnector, at(4))} {
				sh.SetHidden(true)
			}
			for _, sh := range s.Shapes() {
				if sh.Kind() == TableFrame {
					sh.SetHidden(true)
				}
			}
			whole, err := s.GroupShapes(s.AddShape(Ellipse, at(5)), s.AddShape(Ellipse, at(6)))
			check(t, err)
			whole.SetHidden(true)
			part := s.AddShape(Ellipse, at(7))
			part.SetHidden(true)
			_, err = s.GroupShapes(part, s.AddShape(Ellipse, at(8)))
			check(t, err)
			s.AddShape(Rectangle, at(9))

			const want = "[picture] [table] [rectangle] [text box] [line] [elbow connector] [group(ellipse ellipse)] group([ellipse] ellipse) rectangle"
			if got := hiddenShapes(s.Shapes()); got != want {
				t.Fatalf("%v: the slide shows %s", format, got)
			}
			read := savedAs(t, pres, format.String()).(*Presentation)
			if got := hiddenShapes(read.Slides()[0].Shapes()); got != want {
				t.Errorf("%v: read again, the slide shows %s\nwant %s", format, got, want)
			}
			if got := hiddenShapes(savedAs(t, read, other.String()).(*Presentation).Slides()[0].Shapes()); got != want {
				t.Errorf("%v as %v: the slide shows %s\nwant %s", format, other, got, want)
			}
		}
	})

	t.Run("placeholders", func(t *testing.T) {
		t.Parallel()
		for _, format := range []Format{Pptx, Odp} {
			pres, _ := NewPresentation(format)
			s, err := pres.AddSlideWithLayout(TitleLayout)
			check(t, err)
			title := s.Shapes()[0]
			addParagraph(t, title, "title")
			title.SetHidden(true)
			if got := hiddenShapes(rereadPresentation(t, pres).Slides()[0].Shapes()); got != "[text box] text box" {
				t.Errorf("%v: the slide shows %s", format, got)
			}
		}
	})

	t.Run("sheets", func(t *testing.T) {
		t.Parallel()
		for format, other := range map[Format]Format{Xlsx: Ods, Ods: Xlsx} {
			wb, _ := NewWorkbook(format)
			s, _ := wb.AddSheet("A")
			add := func(sh *Shape, err error) *Shape {
				t.Helper()
				check(t, err)
				return sh
			}
			for _, sh := range []*Shape{
				add(s.AddShape(Rectangle, "B2:C3")), add(s.AddPicture("E2", testPNG(t, 9, 9))), add(s.AddTextBox("G2:H3", "box")), add(s.AddShape(Line, "J2:K3")),
			} {
				sh.SetHidden(true)
			}
			add(s.GroupShapes(add(s.AddShape(Ellipse, "B5:C6")), add(s.AddShape(Ellipse, "D5:E6")))).SetHidden(true)
			part := add(s.AddShape(Ellipse, "B8:C9"))
			part.SetHidden(true)
			add(s.GroupShapes(part, add(s.AddShape(Ellipse, "D8:E9"))))
			add(s.AddShape(Rectangle, "B11:C12"))

			const want = "[rectangle] [picture] [text box] [line] [group(ellipse ellipse)] group([ellipse] ellipse) rectangle"
			read := savedAs(t, wb, format.String()).(*Workbook)
			if got := hiddenShapes(read.Sheets()[0].Shapes()); got != want {
				t.Errorf("%v: read again, the sheet shows %s\nwant %s", format, got, want)
			}
			if got := hiddenShapes(savedAs(t, read, other.String()).(*Workbook).Sheets()[0].Shapes()); got != want {
				t.Errorf("%v as %v: the sheet shows %s\nwant %s", format, other, got, want)
			}
		}
	})
}

// TestHiddenDrawings hides the drawings of documents, in the line of the text
// and floating, where they stay, but for a picture in an odt file, which goes
// to the line of its text.
func TestHiddenDrawings(t *testing.T) {
	t.Parallel()

	for format, other := range map[Format]Format{Docx: Odt, Odt: Docx} {
		doc, _ := NewDocument(format)
		for _, wrap := range []Wrap{WrapInline, WrapInFront} {
			p := doc.AddParagraph("holds ")
			at := Rect{X: Cm(2), Y: Cm(1), Width: Cm(2), Height: Cm(1)}
			rect, err := p.AddShape(Rectangle, at)
			check(t, err)
			pic, err := p.AddPicture(at, testPNG(t, 2, 2))
			check(t, err)
			box, err := p.AddTextBox(at, "box")
			check(t, err)
			line, err := p.AddLine(Point{}, Point{X: Cm(1), Y: Cm(1)})
			check(t, err)
			shown, err := p.AddShape(Ellipse, at)
			check(t, err)
			for _, sh := range []*Shape{rect, pic, box, line, shown} {
				check(t, sh.SetWrap(wrap))
				sh.SetHidden(sh != shown)
			}
		}
		p := doc.AddParagraph("grouped ")
		var ovals [3]*Shape
		for i := range ovals {
			oval, err := p.AddShape(Ellipse, Rect{X: Cm(float64(i)), Width: Cm(1), Height: Cm(1)})
			check(t, err)
			check(t, oval.SetWrap(WrapInFront))
			ovals[i] = oval
		}
		pic, err := p.AddPicture(Rect{X: Cm(5), Width: Cm(1), Height: Cm(1)}, testPNG(t, 2, 2))
		check(t, err)
		check(t, pic.SetWrap(WrapInFront))
		pic.SetHidden(true)
		_, err = p.GroupShapes(ovals[0], pic)
		check(t, err)
		whole, err := p.GroupShapes(ovals[1], ovals[2])
		check(t, err)
		whole.SetHidden(true)

		const (
			each    = "[rectangle] [picture] [text box] [line] ellipse"
			grouped = "group(ellipse [picture]) [group(ellipse ellipse)]"
		)
		verify := func(what string, doc *Document, odt bool) {
			t.Helper()
			ps := doc.Paragraphs()
			for i, want := range []string{each, each, grouped} {
				if got := hiddenShapes(ps[i].Shapes()); got != want {
					t.Errorf("%s: paragraph %d shows %s\nwant %s", what, i, got, want)
				}
			}
			for _, sh := range ps[1].Shapes() {
				want := WrapInFront
				if odt && sh.Kind() == Picture {
					want = WrapInline
				}
				if sh.Wrap() != want || want != WrapInline && sh.Kind() != Line && sh.Frame() != (Rect{X: Cm(2), Y: Cm(1), Width: Cm(2), Height: Cm(1)}) {
					t.Errorf("%s: a hidden %v is %v at %v", what, sh.Kind(), sh.Wrap(), sh.Frame())
				}
			}
			if got := ps[1].Shapes()[2].Text(); got != "box" {
				t.Errorf("%s: the hidden text box holds %q", what, got)
			}
		}
		read := savedAs(t, doc, format.String()).(*Document)
		verify(format.String(), read, format == Odt)
		verify(fmt.Sprintf("%v as %v", format, other), savedAs(t, read, other.String()).(*Document), true)
	}
}

// TestUngroupHidden ungroups a hidden group: its shapes stay hidden.
func TestUngroupHidden(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	g, err := s.GroupShapes(s.AddShape(Rectangle, Rect{Width: Cm(1), Height: Cm(1)}), s.AddShape(Ellipse, Rect{Width: Cm(1), Height: Cm(1)}))
	check(t, err)
	g.SetHidden(true)
	shapes, err := g.Ungroup()
	check(t, err)
	if got := hiddenShapes(shapes); got != "[rectangle] [ellipse]" {
		t.Errorf("ungrouped, the slide shows %s", got)
	}

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("")
	var ovals [2]*Shape
	for i := range ovals {
		oval, err := p.AddShape(Ellipse, Rect{Width: Cm(1), Height: Cm(1)})
		check(t, err)
		check(t, oval.SetWrap(WrapInFront))
		ovals[i] = oval
	}
	g, err = p.GroupShapes(ovals[:]...)
	check(t, err)
	g.SetHidden(true)
	shapes, err = g.Ungroup()
	check(t, err)
	if got := hiddenShapes(shapes); got != "[ellipse] [ellipse]" {
		t.Errorf("ungrouped, the paragraph shows %s", got)
	}
}

// TestHiddenTableStyle hides the text of a part of the tables of a style.
func TestHiddenTableStyle(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		style, err := doc.AddTableStyle("Quiet")
		check(t, err)
		head, err := style.Part(TableHeaderRow)
		check(t, err)
		check(t, head.SetHidden(true))
		if hidden, set := head.Hidden(); !hidden || !set {
			t.Error("the part hides nothing")
		}
		tb, err := doc.AddTable(2, 1)
		check(t, err)
		check(t, tb.SetStyle("Quiet"))
		for i, text := range []string{"head", "body"} {
			c, err := tb.Cell(i+1, 1)
			check(t, err)
			c.AddParagraph(text)
		}
		parts := written(t, doc)
		if format == Docx {
			wantIn(t, parts, "word/styles.xml", `<w:tblStylePr w:type="firstRow">`, `<w:vanish/>`)
			continue
		}
		wantIn(t, parts, "content.xml", `text:display="none"`, `head`, `body`)
	}
}
