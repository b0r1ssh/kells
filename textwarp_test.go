package kells

import (
	"bytes"
	"reflect"
	"testing"
)

// warps are the text warps TestTextWarps gives shapes: an arch of its
// defaults, a wave of adjustments of its own, and an inflated rectangle.
var warps = []struct {
	preset string
	adjust []int
}{{"textArchUp", nil}, {"textWave1", []int{20000, 5000}}, {"textInflate", nil}}

// warpShapes gives the shapes textBox and rectangle add the warps, their
// letters orange.
func warpShapes(t *testing.T, textBox func(i int) *Shape, rectangle func() *Shape) {
	t.Helper()
	for i, w := range warps {
		var sh *Shape
		if i == 2 {
			sh = rectangle()
			addParagraph(t, sh, "WordArt")
		} else {
			sh = textBox(i)
		}
		sh.Paragraphs()[0].Runs()[0].SetColor(RGB(0xFF, 0xC0, 0))
		check(t, sh.SetTextWarp(w.preset, w.adjust...))
		if i == 0 {
			check(t, sh.SetThreeD(ThreeD{Camera: "isometricOffAxis2Left", Depth: Pt(12)})) // of its letters
		}
	}
}

// checkWarps checks the warps of the shapes read back: in ODF, Fontwork,
// the rectangle a text box, as LibreOffice reads it, its letters orange.
func checkWarps(t *testing.T, format Format, shapes []*Shape) {
	t.Helper()
	odf := format == Odp || format == Odt || format == Ods
	var got []*Shape
	for _, sh := range shapes {
		if p, _ := sh.TextWarp(); p != "" {
			got = append(got, sh)
		}
	}
	if len(got) != len(warps) {
		t.Fatalf("%v: %d warps read back", format, len(got))
	}
	for i, w := range warps {
		preset, adjust := got[i].TextWarp()
		if preset != w.preset || !reflect.DeepEqual(adjust, w.adjust) {
			t.Errorf("%v: warp %d: %q %v, want %q %v", format, i, preset, adjust, w.preset, w.adjust)
		}
		if c, _ := got[i].Paragraphs()[0].Runs()[0].Color(); c != RGB(0xFF, 0xC0, 0) {
			t.Errorf("%v: warp %d: letters %v", format, i, c)
		}
		if odf && got[i].Kind() != TextBox {
			t.Errorf("%v: warp %d read back as a %v", format, i, got[i].Kind())
		}
		if look, ok := got[i].ThreeD(); ok != (i == 0) || ok && look.Depth-Pt(12) > 40 {
			t.Errorf("%v: warp %d: 3D look %v %+v", format, i, ok, look)
		}
	}
}

func TestTextWarps(t *testing.T) {
	t.Parallel()

	frame := func(i int) Rect { return Rect{X: Cm(float64(6 * i)), Y: Cm(2), Width: Cm(5), Height: Cm(3)} }
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		warpShapes(t, func(i int) *Shape { return s.AddTextBox(frame(i), "WordArt") }, func() *Shape { return s.AddShape(Rectangle, frame(2)) })
		checkWarps(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("warps")
		warpShapes(t, func(i int) *Shape {
			sh, err := p.AddTextBox(frame(i), "WordArt")
			check(t, err)
			return sh
		}, func() *Shape {
			sh, err := p.AddShape(Rectangle, frame(2))
			check(t, err)
			return sh
		})
		checkWarps(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Warps")
		warpShapes(t, func(i int) *Shape {
			sh, err := sheet.AddTextBox(cellRef(1, 3*i)+":"+cellRef(5, 3*i+1), "WordArt")
			check(t, err)
			return sh
		}, func() *Shape {
			sh, err := sheet.AddShape(Rectangle, cellRef(1, 9)+":"+cellRef(5, 10))
			check(t, err)
			return sh
		})
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkWarps(t, format, read.Sheets()[0].Shapes())
	}
}

func TestTextWarpErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	box := s.AddTextBox(Rect{Width: Cm(4), Height: Cm(2)}, "WordArt")
	line := s.AddLine(Point{}, Point{X: Cm(1)})
	for _, err := range []error{
		line.SetTextWarp("textPlain"), box.SetTextWarp("textSpiral"), box.SetTextWarp("textArchUp", 1, 2),
	} {
		if err == nil {
			t.Error("a text warp out of its range set")
		}
	}
	check(t, box.SetTextWarp("textCircle", 5400000))
	check(t, box.SetTextWarp(""))
	if p, _ := box.TextWarp(); p != "" {
		t.Errorf("a text warp %q after its removal", p)
	}
}
