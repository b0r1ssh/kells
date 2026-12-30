package kells

import (
	"bytes"
	"testing"
)

// fillShapes fills three shapes, with add: two patterns, and a picture
// stretched, then tiled.
func fillShapes(t *testing.T, pic []byte, add func(i int) *Shape) {
	t.Helper()
	check(t, add(0).SetPattern(LightDownwardDiagonalPattern, RGB(0xC0, 0, 0), RGB(0xFF, 0xFF, 0xFF)))
	check(t, add(1).SetPattern(SmallCheckerBoardPattern, RGB(0, 0x70, 0xC0), RGB(0xFF, 0xC0, 0)))
	check(t, add(2).SetFillPicture(pic, false))
	check(t, add(3).SetFillPicture(pic, true))
}

// checkFills checks the shapes of fillShapes read back.
func checkFills(t *testing.T, format Format, pic []byte, shapes []*Shape) {
	t.Helper()
	if len(shapes) != 4 {
		t.Fatalf("%v: %d shapes", format, len(shapes))
	}
	for i, want := range []struct {
		p      Pattern
		fg, bg Color
	}{{LightDownwardDiagonalPattern, RGB(0xC0, 0, 0), RGB(0xFF, 0xFF, 0xFF)}, {SmallCheckerBoardPattern, RGB(0, 0x70, 0xC0), RGB(0xFF, 0xC0, 0)}} {
		p, fg, bg, ok := shapes[i].Pattern()
		if !ok || p != want.p || fg != want.fg || bg != want.bg {
			t.Errorf("%v: shape %d pattern %v %v %v %v", format, i, p, fg, bg, ok)
		}
		if c, _ := shapes[i].FillColor(); c != want.fg {
			t.Errorf("%v: shape %d fill color %v", format, i, c)
		}
	}
	for i, tiled := range []bool{false, true} {
		got, gotTiled, ok := shapes[2+i].FillPicture()
		if !ok || !bytes.Equal(got, pic) || gotTiled != tiled {
			t.Errorf("%v: shape %d picture fill %d bytes, tiled %v, %v", format, 2+i, len(got), gotTiled, ok)
		}
		if _, ok := shapes[2+i].FillColor(); ok {
			t.Errorf("%v: shape %d of a picture fill has a fill color", format, 2+i)
		}
	}
}

// TestPatternsAndPictureFills writes and reads patterns and picture fills
// in the three families.
func TestPatternsAndPictureFills(t *testing.T) {
	t.Parallel()

	pic := testPNG(t, 16, 10)
	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Width: Cm(4), Height: Cm(3)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		fillShapes(t, pic, func(i int) *Shape { return s.AddShape(Rectangle, frame(i)) })
		checkFills(t, format, pic, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("fills")
		fillShapes(t, pic, func(i int) *Shape {
			sh, err := p.AddShape(Ellipse, frame(i))
			check(t, err)
			return sh
		})
		checkFills(t, format, pic, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Fills")
		fillShapes(t, pic, func(i int) *Shape {
			sh, err := sheet.AddShape(Star5, cellRef(1, 3*i)+":"+cellRef(5, 3*i+1))
			check(t, err)
			return sh
		})
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkFills(t, format, pic, read.Sheets()[0].Shapes())
	}
}

func TestFillErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	black, white := RGB(0, 0, 0), RGB(0xFF, 0xFF, 0xFF)
	if err := rect.SetPattern(Pattern(-1), black, white); err == nil {
		t.Error("an unknown pattern set")
	}
	if err := rect.SetPattern(ZigZagPattern+1, black, white); err == nil {
		t.Error("an unknown pattern set")
	}
	if err := rect.SetFillPicture([]byte("not a picture"), false); err == nil {
		t.Error("a picture fill of no picture")
	}
	line := s.AddLine(Point{}, Point{X: Cm(1)})
	if err := line.SetPattern(CrossPattern, black, white); err == nil {
		t.Error("a pattern for a line")
	}
	if err := line.SetFillPicture(testPNG(t, 2, 2), true); err == nil {
		t.Error("a picture fill for a line")
	}
	// Each fill takes the place of the others.
	check(t, rect.SetPattern(CrossPattern, black, white))
	check(t, rect.SetFillPicture(testPNG(t, 2, 2), true))
	if _, _, _, ok := rect.Pattern(); ok {
		t.Error("a pattern after a picture fill")
	}
	check(t, rect.SetGradient(Gradient{Stops: []GradientStop{{0, black, 0}, {1, white, 0}}}))
	if _, _, ok := rect.FillPicture(); ok {
		t.Error("a picture fill after a gradient")
	}
	check(t, rect.SetPattern(CrossPattern, black, white))
	if _, ok := rect.Gradient(); ok {
		t.Error("a gradient after a pattern")
	}
	check(t, rect.SetFillColor(white))
	if _, _, _, ok := rect.Pattern(); ok {
		t.Error("a pattern after a fill color")
	}
	if CrossPattern.String() != "Cross" || Percent5Pattern.String() != "5%" {
		t.Errorf("names %q %q", CrossPattern, Percent5Pattern)
	}
}
