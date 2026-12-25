package kells

import (
	"bytes"
	"math"
	"testing"
)

// effect is the glow, the soft edges and the reflection of a shape of
// TestEffects.
type effect struct {
	glow       Glow
	softEdges  Length
	reflection Reflection
}

// effects are those TestEffects gives shapes: a glow, soft edges, a
// reflection, all three on a picture, and a glow on a line.
var effects = []effect{
	{glow: Glow{Radius: Pt(10), Color: RGB(0xFF, 0xC0, 0), Transparency: 0.4}},
	{softEdges: Pt(5)},
	{reflection: Reflection{Size: 0.5, Transparency: 0.5, Distance: Pt(2), Blur: Pt(1)}},
	{glow: Glow{Radius: Pt(5), Color: RGB(0x44, 0x72, 0xC4)}, softEdges: Pt(2.5), reflection: Reflection{Size: 1, Transparency: 0.6}},
	{glow: Glow{Radius: Pt(8), Color: RGB(0, 0xB0, 0x50), Transparency: 0.6}},
}

// effectShapes gives the shapes that shape, picture and line add the
// effects.
func effectShapes(t *testing.T, shape func(i int) *Shape, picture func(pic []byte) *Shape, line func() *Shape) {
	t.Helper()
	for i, e := range effects {
		var sh *Shape
		switch i {
		case 3:
			sh = picture(testPNG(t, 8, 6))
		case 4:
			sh = line()
		default:
			sh = shape(i)
		}
		if e.glow.Radius > 0 {
			check(t, sh.SetGlow(e.glow))
		}
		check(t, sh.SetSoftEdges(e.softEdges))
		if e.reflection.Size > 0 {
			check(t, sh.SetReflection(e.reflection))
		}
	}
}

// checkEffects checks the effects of the shapes shapes read back: those
// the format keeps. ODF has no reflection.
func checkEffects(t *testing.T, format Format, shapes []*Shape) {
	t.Helper()
	odf := format == Odp || format == Odt || format == Ods
	if len(shapes) != len(effects) {
		t.Fatalf("%v: %d shapes read back", format, len(shapes))
	}
	near := func(x, y Length) bool { return x-y <= 40 && y-x <= 40 }
	for i, want := range effects {
		if odf {
			want.reflection = Reflection{}
		}
		sh := shapes[i]
		g, _ := sh.Glow()
		r, _ := sh.Reflection()
		if !near(g.Radius, want.glow.Radius) || g.Color != want.glow.Color || math.Abs(g.Transparency-want.glow.Transparency) > 1e-3 {
			t.Errorf("%v: glow %d: %+v, want %+v", format, i, g, want.glow)
		}
		if !near(sh.SoftEdges(), want.softEdges) {
			t.Errorf("%v: soft edges %d: %d, want %d", format, i, sh.SoftEdges(), want.softEdges)
		}
		if math.Abs(r.Size-want.reflection.Size) > 1e-4 || math.Abs(r.Transparency-want.reflection.Transparency) > 1e-4 ||
			!near(r.Distance, want.reflection.Distance) || !near(r.Blur, want.reflection.Blur) {
			t.Errorf("%v: reflection %d: %+v, want %+v", format, i, r, want.reflection)
		}
	}
}

func TestEffects(t *testing.T) {
	t.Parallel()

	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Y: Cm(2), Width: Cm(4), Height: Cm(3)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		effectShapes(t, func(i int) *Shape { return s.AddShape(Rectangle, frame(i)) }, func(pic []byte) *Shape {
			sh, err := s.AddPicture(frame(3), pic)
			check(t, err)
			return sh
		}, func() *Shape { return s.AddLine(Point{X: Cm(1), Y: Cm(8)}, Point{X: Cm(10), Y: Cm(10)}) })
		checkEffects(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("effects")
		effectShapes(t, func(i int) *Shape {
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
		checkEffects(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Effects")
		effectShapes(t, func(i int) *Shape {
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
		checkEffects(t, format, read.Sheets()[0].Shapes())
	}
}

func TestEffectErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	g, err := s.GroupShapes(rect, s.AddShape(Ellipse, Rect{Width: Cm(1), Height: Cm(1)}))
	check(t, err)
	other := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	for _, err := range []error{
		g.SetGlow(Glow{Radius: Pt(1)}), g.SetSoftEdges(Pt(1)), g.SetReflection(Reflection{Size: 1}),
		other.SetGlow(Glow{}), other.SetGlow(Glow{Radius: Pt(1), Transparency: -1}), other.SetSoftEdges(-1),
		other.SetReflection(Reflection{}), other.SetReflection(Reflection{Size: 1.5}),
		other.SetReflection(Reflection{Size: 1, Transparency: 2}), other.SetReflection(Reflection{Size: 1, Blur: -1}),
	} {
		if err == nil {
			t.Error("an effect out of its range set")
		}
	}
	check(t, other.SetGlow(Glow{Radius: Pt(2)}))
	check(t, other.SetReflection(Reflection{Size: 0.5}))
	other.RemoveGlow()
	other.RemoveReflection()
	if _, ok := other.Glow(); ok {
		t.Error("a glow after its removal")
	}
	if _, ok := other.Reflection(); ok {
		t.Error("a reflection after its removal")
	}
}
