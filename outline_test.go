package kells

import (
	"bytes"
	"testing"
)

// outlineShapes adds, with add, a rectangle of a dashed outline of bevel
// joins and round ends, and a line of short dots and arrowheads of their
// own sizes.
func outlineShapes(t *testing.T, add func(kind ShapeKind, i int) *Shape) {
	t.Helper()
	rect := add(Rectangle, 0)
	check(t, rect.SetLineDash(LongDashDotLine))
	check(t, rect.SetLineJoin(BevelJoin))
	check(t, rect.SetLineCap(RoundCap))
	line := add(Line, 1)
	check(t, line.SetOutline(RGB(0, 0, 0), Pt(2)))
	check(t, line.SetLineDash(ShortDotLine))
	check(t, line.SetArrowheads(ArrowTriangle, ArrowOval))
	check(t, line.SetArrowheadSizes(ArrowheadSize{Width: LargeArrow, Length: SmallArrow}, ArrowheadSize{Width: SmallArrow}))
}

// checkOutlines checks the shapes of outlineShapes read back.
func checkOutlines(t *testing.T, format Format, shapes []*Shape) {
	t.Helper()
	if len(shapes) != 2 {
		t.Fatalf("%v: %d shapes", format, len(shapes))
	}
	rect, line := shapes[0], shapes[1]
	join, joined := rect.LineJoin()
	cap, capped := rect.LineCap()
	if rect.LineDash() != LongDashDotLine || !joined || join != BevelJoin || !capped || cap != RoundCap {
		t.Errorf("%v: rectangle outline %v %v %v", format, rect.LineDash(), join, cap)
	}
	start, end := line.ArrowheadSizes()
	if line.LineDash() != ShortDotLine || start != (ArrowheadSize{Width: LargeArrow, Length: SmallArrow}) || end != (ArrowheadSize{Width: SmallArrow}) {
		t.Errorf("%v: line %v, arrowheads %+v %+v", format, line.LineDash(), start, end)
	}
}

// TestOutlines writes and reads the dashes, joins and ends of outlines and
// the sizes of arrowheads, in the three families.
func TestOutlines(t *testing.T) {
	t.Parallel()

	frame := func(i int) Rect { return Rect{X: Cm(float64(4 * i)), Width: Cm(3), Height: Cm(2)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		outlineShapes(t, func(kind ShapeKind, i int) *Shape { return s.AddShape(kind, frame(i)) })
		checkOutlines(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("shapes")
		outlineShapes(t, func(kind ShapeKind, i int) *Shape {
			sh, err := p.AddShape(kind, frame(i))
			check(t, err)
			return sh
		})
		checkOutlines(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shapes")
		outlineShapes(t, func(kind ShapeKind, i int) *Shape {
			sh, err := sheet.AddShape(kind, cellRef(1, 3*i)+":"+cellRef(4, 3*i+1))
			check(t, err)
			return sh
		})
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkOutlines(t, format, read.Sheets()[0].Shapes())
	}
}

func TestOutlineErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	if join, set := rect.LineJoin(); set || join != RoundJoin {
		t.Errorf("default join %v %v", join, set)
	}
	if cap, set := rect.LineCap(); set || cap != FlatCap {
		t.Errorf("default cap %v %v", cap, set)
	}
	if rect.LineDash() != SolidLine {
		t.Errorf("default dash %v", rect.LineDash())
	}
	for _, err := range []error{
		rect.SetLineDash(LineDash(42)), rect.SetLineJoin(LineJoin(0)), rect.SetLineCap(LineCap(9)),
		rect.SetArrowheadSizes(ArrowheadSize{}, ArrowheadSize{}),
	} {
		if err == nil {
			t.Error("an outline kells does not take set")
		}
	}
	line := s.AddLine(Point{}, Point{X: Cm(1)})
	if err := line.SetArrowheadSizes(ArrowheadSize{Width: ArrowExtent(7)}, ArrowheadSize{}); err == nil {
		t.Error("an unknown arrowhead extent")
	}
	g, err := s.GroupShapes(rect, line)
	check(t, err)
	if err := g.SetLineDash(DashLine); err == nil {
		t.Error("a dash for a group")
	}
}
