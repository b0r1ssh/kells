package kells

import (
	"bytes"
	"testing"
)

// frameCase sets how the text of a shape sits, and checks it read back.
type frameCase struct {
	set   func(sh *Shape) error
	check func(sh *Shape) bool
}

var frameCases = []frameCase{
	{func(sh *Shape) error { return sh.SetTextInsets(Cm(1), Cm(0.5), Cm(1), Cm(0.5)) }, func(sh *Shape) bool {
		l, t, r, b, set := sh.TextInsets()
		return set && nearLength(l, Cm(1)) && nearLength(t, Cm(0.5)) && nearLength(r, Cm(1)) && nearLength(b, Cm(0.5))
	}},
	{func(sh *Shape) error { return sh.SetVerticalAlignment(AlignBottom) }, func(sh *Shape) bool {
		a, set := sh.VerticalAlignment()
		return set && a == AlignBottom
	}},
	{func(sh *Shape) error { return sh.SetTextWrap(false) }, func(sh *Shape) bool { return !sh.TextWraps() }},
	{func(sh *Shape) error { return sh.SetAutoFit(ShrinkTextOnOverflow) }, func(sh *Shape) bool { return sh.AutoFit() == ShrinkTextOnOverflow }},
	{func(sh *Shape) error { return sh.SetAutoFit(ResizeShapeToFitText) }, func(sh *Shape) bool { return sh.AutoFit() == ResizeShapeToFitText }},
	{func(sh *Shape) error { return sh.SetTextDirection(VerticalText) }, func(sh *Shape) bool { return sh.TextDirection() == VerticalText }},
	{func(sh *Shape) error { return sh.SetTextDirection(VerticalText270) }, func(sh *Shape) bool { return sh.TextDirection() == VerticalText270 }},
	// A shape that sets nothing takes what office suites give it.
	{func(sh *Shape) error { return nil }, func(sh *Shape) bool {
		_, _, _, _, set := sh.TextInsets()
		a, anchored := sh.VerticalAlignment()
		return !set && !anchored && a == AlignMiddle && sh.TextWraps() && sh.AutoFit() == NoAutoFit && sh.TextDirection() == HorizontalText
	}},
}

// TestTextFrames writes and reads how the text of shapes sits in them, in
// the three families.
func TestTextFrames(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		for i, c := range frameCases {
			sh := s.AddShape(Rectangle, Rect{X: Cm(float64(3 * i)), Width: Cm(3), Height: Cm(2)})
			addParagraph(t, sh, "text")
			check(t, c.set(sh))
		}
		var b bytes.Buffer
		check(t, pres.Write(&b))
		read, err := ReadPresentation(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		for i, sh := range read.Slides()[0].Shapes() {
			if !frameCases[i].check(sh) {
				t.Errorf("%v: case %d read wrong", format, i)
			}
		}
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("shapes")
		for i, c := range frameCases {
			sh, err := p.AddShape(Rectangle, Rect{X: Cm(float64(3 * i)), Width: Cm(3), Height: Cm(2)})
			check(t, err)
			addParagraph(t, sh, "text")
			check(t, c.set(sh))
		}
		var b bytes.Buffer
		check(t, doc.Write(&b))
		read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		for i, sh := range read.Paragraphs()[0].Shapes() {
			if !frameCases[i].check(sh) {
				t.Errorf("%v: case %d read wrong", format, i)
			}
		}
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shapes")
		for i, c := range frameCases {
			sh, err := sheet.AddShape(Rectangle, cellRef(1, 3*i)+":"+cellRef(2, 3*i+1))
			check(t, err)
			addParagraph(t, sh, "text")
			check(t, c.set(sh))
		}
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		for i, sh := range read.Sheets()[0].Shapes() {
			if !frameCases[i].check(sh) {
				t.Errorf("%v: case %d read wrong", format, i)
			}
		}
	}
}

func TestTextFrameErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	line := s.AddLine(Point{}, Point{X: Cm(1), Y: Cm(1)})
	if err := line.SetVerticalAlignment(AlignTop); err == nil {
		t.Error("a vertical alignment for a line")
	}
	box := s.AddTextBox(Rect{Width: Cm(2), Height: Cm(1)}, "box")
	for _, err := range []error{
		box.SetTextInsets(-1, 0, 0, 0), box.SetVerticalAlignment(VerticalAlignment(9)), box.SetAutoFit(AutoFit(9)), box.SetTextDirection(TextDirection(9)),
		line.SetTextInsets(0, 0, 0, 0), line.SetTextWrap(false), line.SetAutoFit(NoAutoFit), line.SetTextDirection(HorizontalText),
	} {
		if err == nil {
			t.Error("a text frame set wrong")
		}
	}
	if a, set := box.VerticalAlignment(); a != AlignTop || set {
		t.Errorf("text box anchored %v, %v", a, set)
	}
}
