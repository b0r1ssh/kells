package kells

import (
	"bytes"
	"math"
	"testing"
)

// transparentShapes fills shapes with add, and a picture with addPicture:
// a color, a gradient, a pattern, all of their own transparency, an outline
// half transparent, and a picture a quarter transparent and cropped.
func transparentShapes(t *testing.T, add func(i int) *Shape, addPicture func(pic []byte) *Shape) {
	t.Helper()
	solid := add(0)
	check(t, solid.SetFillTransparency(0.25))
	check(t, solid.SetOutlineTransparency(0.5))
	check(t, add(1).SetGradient(Gradient{Angle: 90, Stops: []GradientStop{{0, RGB(0xC0, 0, 0), 0}, {1, RGB(0, 0, 0xC0), 0.6}}}))
	pattern := add(2)
	check(t, pattern.SetPattern(CrossPattern, RGB(0, 0x70, 0xC0), RGB(0xFF, 0xFF, 0xFF)))
	check(t, pattern.SetFillTransparency(0.4))
	pic := addPicture(testPNG(t, 40, 20))
	check(t, pic.SetPictureTransparency(0.25))
	check(t, pic.SetCrop(Crop{Left: 0.1, Top: 0.2, Right: 0.25, Bottom: -0.5}))
}

// nearShare reports whether a and b are within the rounding of the formats.
func nearShare(a, b float64) bool { return math.Abs(a-b) < 0.002 }

// checkTransparency checks the shapes of transparentShapes read back.
func checkTransparency(t *testing.T, format Format, shapes []*Shape) {
	t.Helper()
	if len(shapes) != 4 {
		t.Fatalf("%v: %d shapes", format, len(shapes))
	}
	if f, o := shapes[0].FillTransparency(), shapes[0].OutlineTransparency(); !nearShare(f, 0.25) || !nearShare(o, 0.5) {
		t.Errorf("%v: fill %g, outline %g", format, f, o)
	}
	if g, ok := shapes[1].Gradient(); !ok || len(g.Stops) != 2 || !nearShare(g.Stops[0].Transparency, 0) || !nearShare(g.Stops[1].Transparency, 0.6) {
		t.Errorf("%v: gradient %+v", format, g)
	}
	if f := shapes[2].FillTransparency(); !nearShare(f, 0.4) {
		t.Errorf("%v: pattern transparency %g", format, f)
	}
	c := shapes[3].Crop()
	if p := shapes[3].PictureTransparency(); !nearShare(p, 0.25) || !nearShare(c.Left, 0.1) || !nearShare(c.Top, 0.2) || !nearShare(c.Right, 0.25) || !nearShare(c.Bottom, -0.5) {
		t.Errorf("%v: picture transparency %g, crop %+v", format, p, c)
	}
}

// TestTransparencyAndCrop writes and reads transparencies and crops in the
// three families.
func TestTransparencyAndCrop(t *testing.T) {
	t.Parallel()

	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Width: Cm(4), Height: Cm(3)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		transparentShapes(t, func(i int) *Shape { return s.AddShape(Rectangle, frame(i)) }, func(pic []byte) *Shape {
			sh, err := s.AddPicture(frame(3), pic)
			check(t, err)
			return sh
		})
		checkTransparency(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("transparency")
		transparentShapes(t, func(i int) *Shape {
			sh, err := p.AddShape(Rectangle, frame(i))
			check(t, err)
			return sh
		}, func(pic []byte) *Shape {
			sh, err := p.AddPicture(frame(3), pic)
			check(t, err)
			return sh
		})
		checkTransparency(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Transparency")
		transparentShapes(t, func(i int) *Shape {
			sh, err := sheet.AddShape(Rectangle, cellRef(1, 3*i)+":"+cellRef(5, 3*i+1))
			check(t, err)
			return sh
		}, func(pic []byte) *Shape {
			sh, err := sheet.AddPicture(cellRef(1, 9), pic)
			check(t, err)
			return sh
		})
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkTransparency(t, format, read.Sheets()[0].Shapes())
	}
}

func TestTransparencyErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	line := s.AddLine(Point{}, Point{X: Cm(1)})
	pic, err := s.AddPicture(Rect{}, testPNG(t, 4, 4))
	check(t, err)
	for _, err := range []error{
		rect.SetFillTransparency(-0.1), rect.SetFillTransparency(math.NaN()), rect.SetOutlineTransparency(1.5),
		line.SetFillTransparency(0.5), rect.SetPictureTransparency(0.5), pic.SetPictureTransparency(2),
		rect.SetCrop(Crop{Left: 0.1}), pic.SetCrop(Crop{Left: 0.6, Right: 0.5}), pic.SetCrop(Crop{Top: -11}),
		rect.SetGradient(Gradient{Stops: []GradientStop{{0, RGB(0, 0, 0), 2}, {1, RGB(0, 0, 0), 0}}}),
	} {
		if err == nil {
			t.Error("a transparency or a crop out of its range set")
		}
	}
	check(t, line.SetOutlineTransparency(0.3))
	// A fill transparency goes to every stop of a gradient.
	check(t, rect.SetGradient(Gradient{Stops: []GradientStop{{0, RGB(0, 0, 0), 0}, {1, RGB(0xFF, 0xFF, 0xFF), 0.5}}}))
	check(t, rect.SetFillTransparency(0.2))
	if g, _ := rect.Gradient(); g.Stops[1].Transparency != 0.2 || rect.FillTransparency() != 0.2 {
		t.Errorf("gradient %+v", g)
	}
}
