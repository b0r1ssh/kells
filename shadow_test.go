package kells

import (
	"bytes"
	"math"
	"testing"
)

// shadows are those TestShadows gives shapes, of each kind: an outer one
// blurred, one in perspective, an inner one, and one on a picture and on
// a line.
var shadows = []Shadow{
	{Color: RGB(0, 0, 0), Transparency: 0.6, Blur: Pt(4), Distance: Pt(3), Angle: 45},
	{Color: RGB(0x1F, 0x4E, 0x79), Transparency: 0.8, Blur: Pt(6), Distance: Pt(2), Angle: 135,
		ScaleX: 1, ScaleY: 0.23, SkewX: -20, Align: BottomRightPoint},
	{Kind: InnerShadow, Color: RGB(0x40, 0x40, 0x40), Transparency: 0.5, Blur: Pt(5), Distance: Pt(4), Angle: 225},
	{Color: RGB(0x80, 0, 0), Distance: Pt(5), Angle: 90},
	{Color: RGB(0, 0x60, 0), Transparency: 0.3, Blur: Pt(2), Distance: Pt(3), Angle: 315},
}

// shadowShapes gives the shapes that shape, picture and line add the
// shadows.
func shadowShapes(t *testing.T, shape func(i int) *Shape, picture func(pic []byte) *Shape, line func() *Shape) {
	t.Helper()
	for i, s := range shadows {
		var sh *Shape
		switch i {
		case 3:
			sh = picture(testPNG(t, 8, 6))
		case 4:
			sh = line()
		default:
			sh = shape(i)
		}
		check(t, sh.SetShadow(s))
	}
}

// checkShadows checks the shadows of the shapes shapes read back: those
// the format keeps. ODF casts outer shadows only, without perspective.
func checkShadows(t *testing.T, format Format, shapes []*Shape) {
	t.Helper()
	odf := format == Odp || format == Odt || format == Ods
	if len(shapes) != len(shadows) {
		t.Fatalf("%v: %d shapes read back", format, len(shapes))
	}
	for i, want := range shadows {
		if want.ScaleX == 0 {
			want.ScaleX = 1
		}
		if want.ScaleY == 0 {
			want.ScaleY = 1
		}
		if odf {
			want.ScaleX, want.ScaleY, want.SkewX, want.Align = 1, 1, 0, BottomPoint
		}
		got, ok := shapes[i].Shadow()
		switch {
		case odf && want.Kind == InnerShadow:
			if ok {
				t.Errorf("%v: shadow %d: an inner shadow read back", format, i)
			}
		case !ok:
			t.Errorf("%v: shadow %d not read back", format, i)
		case !sameShadow(got, want):
			t.Errorf("%v: shadow %d: %+v, want %+v", format, i, got, want)
		}
	}
}

// sameShadow reports whether a and b are the same shadow, up to what ODF
// rounds its offsets to.
func sameShadow(a, b Shadow) bool {
	near := func(x, y Length) bool { return x-y <= 40 && y-x <= 40 }
	angle := math.Abs(math.Mod(a.Angle-b.Angle+540, 360) - 180)
	return a.Kind == b.Kind && a.Color == b.Color && math.Abs(a.Transparency-b.Transparency) < 1e-3 &&
		near(a.Blur, b.Blur) && near(a.Distance, b.Distance) && angle < 0.1 &&
		math.Abs(a.ScaleX-b.ScaleX) < 1e-4 && math.Abs(a.ScaleY-b.ScaleY) < 1e-4 &&
		math.Abs(a.SkewX-b.SkewX) < 1e-3 && math.Abs(a.SkewY-b.SkewY) < 1e-3 && a.Align == b.Align
}

func TestShadows(t *testing.T) {
	t.Parallel()

	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Y: Cm(2), Width: Cm(4), Height: Cm(3)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		shadowShapes(t, func(i int) *Shape { return s.AddShape(Rectangle, frame(i)) }, func(pic []byte) *Shape {
			sh, err := s.AddPicture(frame(3), pic)
			check(t, err)
			return sh
		}, func() *Shape { return s.AddLine(Point{X: Cm(1), Y: Cm(8)}, Point{X: Cm(10), Y: Cm(10)}) })
		checkShadows(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("shadows")
		shadowShapes(t, func(i int) *Shape {
			sh, err := p.AddShape(Rectangle, frame(i))
			check(t, err)
			return sh
		}, func(pic []byte) *Shape {
			sh, err := p.AddPicture(frame(3), pic)
			check(t, err)
			return sh
		}, func() *Shape {
			sh, err := p.AddLine(Point{X: Cm(1), Y: Cm(8)}, Point{X: Cm(10), Y: Cm(10)})
			check(t, err)
			return sh
		})
		checkShadows(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shadows")
		shadowShapes(t, func(i int) *Shape {
			sh, err := sheet.AddShape(Rectangle, cellRef(1, 3*i)+":"+cellRef(5, 3*i+1))
			check(t, err)
			return sh
		}, func(pic []byte) *Shape {
			sh, err := sheet.AddPicture(cellRef(1, 9), pic)
			check(t, err)
			return sh
		}, func() *Shape {
			sh, err := sheet.AddLine(cellRef(8, 1), cellRef(10, 4))
			check(t, err)
			return sh
		})
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkShadows(t, format, read.Sheets()[0].Shapes())
	}
}

func TestShadowErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	g, err := s.GroupShapes(rect, s.AddShape(Ellipse, Rect{Width: Cm(1), Height: Cm(1)}))
	check(t, err)
	other := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	for _, err := range []error{
		g.SetShadow(Shadow{}), other.SetShadow(Shadow{Kind: 5}), other.SetShadow(Shadow{Align: 12}),
		other.SetShadow(Shadow{Transparency: 1.2}), other.SetShadow(Shadow{Blur: -1}),
		other.SetShadow(Shadow{Angle: math.Inf(1)}), other.SetShadow(Shadow{ScaleX: 101}), other.SetShadow(Shadow{SkewY: 90}),
	} {
		if err == nil {
			t.Error("a shadow out of its range set")
		}
	}
	check(t, other.SetShadow(Shadow{Distance: Pt(2)}))
	other.RemoveShadow()
	if _, ok := other.Shadow(); ok {
		t.Error("a shadow after its removal")
	}
}
