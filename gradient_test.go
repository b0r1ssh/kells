package kells

import (
	"bytes"
	"math"
	"reflect"
	"testing"
)

// gradientShapes are the gradients TestGradients fills shapes with: linear
// of three colors turned, radial and rectangular from their focus, and
// along the outline of the shape.
var gradientShapes = []Gradient{
	{Kind: LinearGradient, Angle: 45, Stops: []GradientStop{{0, RGB(0xC0, 0, 0), 0}, {0.3, RGB(0xFF, 0xC0, 0), 0}, {1, RGB(0, 0x70, 0xC0), 0}}},
	{Kind: RadialGradient, FocusX: 0.25, FocusY: 0.75, Stops: []GradientStop{{0, RGB(0xFF, 0xFF, 0xFF), 0}, {0.6, RGB(0x44, 0x72, 0xC4), 0}}},
	{Kind: RectangularGradient, FocusX: 1, FocusY: 0, Stops: []GradientStop{{0.2, RGB(0, 0xB0, 0x50), 0}, {1, RGB(0, 0, 0), 0}}},
	{Kind: PathGradient, FocusX: 0.5, FocusY: 0.5, Stops: []GradientStop{{0, RGB(0x70, 0x30, 0xA0), 0}, {1, RGB(0xFF, 0xFF, 0), 0}}},
}

// checkGradients checks the shapes read back from a file of format: ODF
// has no gradient along the outline of a shape, read back rectangular.
func checkGradients(t *testing.T, format Format, shapes []*Shape) {
	t.Helper()
	if len(shapes) != len(gradientShapes) {
		t.Fatalf("%v: %d shapes", format, len(shapes))
	}
	for i, sh := range shapes {
		want := gradientShapes[i]
		if want.Kind == PathGradient && (format == Odp || format == Odt || format == Ods) {
			want.Kind = RectangularGradient
		}
		got, ok := sh.Gradient()
		if !ok {
			t.Errorf("%v: shape %d has no gradient", format, i)
			continue
		}
		for j := range got.Stops {
			got.Stops[j].Position = math.Round(got.Stops[j].Position*1e4) / 1e4
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%v: shape %d gradient %+v, want %+v", format, i, got, want)
		}
		if c, _ := sh.FillColor(); c != want.Stops[0].Color {
			t.Errorf("%v: shape %d fill color %v", format, i, c)
		}
	}
}

// TestGradients writes and reads gradients in the three families.
func TestGradients(t *testing.T) {
	t.Parallel()

	fill := func(sh *Shape, i int) {
		check(t, sh.SetGradient(gradientShapes[i]))
	}
	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Width: Cm(4), Height: Cm(3)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		for i := range gradientShapes {
			fill(s.AddShape(Rectangle, frame(i)), i)
		}
		checkGradients(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("gradients")
		for i := range gradientShapes {
			sh, err := p.AddShape(Ellipse, frame(i))
			check(t, err)
			fill(sh, i)
		}
		checkGradients(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Gradients")
		for i := range gradientShapes {
			sh, err := sheet.AddShape(RoundRectangle, cellRef(1, 3*i)+":"+cellRef(5, 3*i+1))
			check(t, err)
			fill(sh, i)
		}
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkGradients(t, format, read.Sheets()[0].Shapes())
	}
}

func TestGradientErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	two := []GradientStop{{0, RGB(0, 0, 0), 0}, {1, RGB(0xFF, 0xFF, 0xFF), 0}}
	for _, g := range []Gradient{
		{Kind: GradientKind(9), Stops: two},
		{Stops: two[:1]},
		{Stops: make([]GradientStop, 257)},
		{Stops: []GradientStop{{-0.1, RGB(0, 0, 0), 0}, {1, RGB(0, 0, 0), 0}}},
		{Kind: RadialGradient, FocusX: 1.5, Stops: two},
		{Angle: math.NaN(), Stops: two},
	} {
		if err := rect.SetGradient(g); err == nil {
			t.Errorf("gradient %+v set", g)
		}
	}
	if _, ok := rect.Gradient(); ok {
		t.Error("a gradient after errors")
	}
	line := s.AddLine(Point{}, Point{X: Cm(1)})
	if err := line.SetGradient(Gradient{Stops: two}); err == nil {
		t.Error("a gradient for a line")
	}
	// Stops come sorted, the angle within a turn; a solid fill takes the
	// place of the gradient, as no fill does.
	check(t, rect.SetGradient(Gradient{Angle: -90, Stops: []GradientStop{two[1], two[0]}}))
	if g, _ := rect.Gradient(); g.Angle != 270 || g.Stops[0] != two[0] {
		t.Errorf("gradient %+v", g)
	}
	check(t, rect.SetFillColor(RGB(1, 2, 3)))
	if _, ok := rect.Gradient(); ok {
		t.Error("a gradient after a fill color")
	}
	check(t, rect.SetGradient(Gradient{Stops: two}))
	rect.RemoveFill()
	if _, ok := rect.Gradient(); ok {
		t.Error("a gradient after no fill")
	}
}
