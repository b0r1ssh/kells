package kells

import (
	"bytes"
	"math"
	"reflect"
	"testing"
)

// looks are the 3D looks TestThreeD gives shapes: bevels and a contour as
// Office's 3-D Format makes them, a turned camera in perspective, lights
// turned, a depth of its color in metal, and one on a picture.
var looks = []ThreeD{
	{BevelTop: Bevel3D{Kind: "circle", Width: Pt(6), Height: Pt(6)}, Contour: Pt(1), ContourColor: &Color{R: 0xC0, G: 0xC0, B: 0xC0}},
	{Camera: "perspectiveFront", Rotation: &Rotation3D{Latitude: 20, Longitude: 320}, FieldOfView: 45, Depth: Pt(20)},
	{Camera: "isometricTopUp", LightRig: "twoPt", LightRotation: &Rotation3D{Revolution: 130}, Material: "plastic",
		BevelTop: Bevel3D{Kind: "coolSlant", Width: Pt(13), Height: Pt(3)}, BevelBottom: Bevel3D{Kind: "angle", Width: Pt(4), Height: Pt(4)}},
	{Camera: "obliqueBottomRight", LightRig: "harsh", LightDirection: "tl", Material: "metal", Depth: Pt(36), DepthColor: &Color{R: 0x70, G: 0x30, B: 0xA0}},
	{BevelTop: Bevel3D{Kind: "softRound", Width: Pt(8), Height: Pt(4)}, Material: "matte"},
}

func TestThreeD(t *testing.T) {
	t.Parallel()

	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Y: Cm(2), Width: Cm(4), Height: Cm(3)} }
	give := func(shapes []*Shape) {
		for i, sh := range shapes {
			check(t, sh.SetThreeD(looks[i]))
		}
	}
	checkLooks := func(format Format, shapes []*Shape) {
		t.Helper()
		if len(shapes) != len(looks) {
			t.Fatalf("%v: %d shapes read back", format, len(shapes))
		}
		for i, want := range looks {
			got, ok := shapes[i].ThreeD()
			if !ok || !reflect.DeepEqual(got, want) {
				t.Errorf("%v: 3D look %d: %+v, want %+v", format, i, got, want)
			}
		}
	}
	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	shapes := make([]*Shape, 0, 5)
	for i := range 4 {
		shapes = append(shapes, s.AddShape(Rectangle, frame(i)))
	}
	pic, err := s.AddPicture(frame(4), testPNG(t, 8, 6))
	check(t, err)
	give(append(shapes, pic))
	checkLooks(Pptx, rereadPresentation(t, pres).Slides()[0].Shapes())

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("3D")
	shapes = make([]*Shape, 0, 5)
	for i := range 4 {
		sh, err := p.AddShape(Rectangle, frame(i))
		check(t, err)
		shapes = append(shapes, sh)
	}
	pic, err = p.AddPicture(frame(4), testPNG(t, 8, 6))
	check(t, err)
	give(append(shapes, pic))
	checkLooks(Docx, reread(t, doc).Paragraphs()[0].Shapes())

	book, _ := NewWorkbook(Xlsx)
	sheet, _ := book.AddSheet("3D")
	shapes = make([]*Shape, 0, 5)
	for i := range 4 {
		sh, err := sheet.AddShape(Rectangle, cellRef(1, 3*i)+":"+cellRef(5, 3*i+1))
		check(t, err)
		shapes = append(shapes, sh)
	}
	pic, err = sheet.AddPicture(cellRef(1, 13), testPNG(t, 8, 6))
	check(t, err)
	give(append(shapes, pic))
	var b bytes.Buffer
	check(t, book.Write(&b))
	read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
	check(t, err)
	checkLooks(Xlsx, read.Sheets()[0].Shapes())
}

func TestThreeDErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	for _, err := range []error{
		rect.SetThreeD(ThreeD{Camera: "fisheye"}), rect.SetThreeD(ThreeD{LightRig: "candle"}),
		rect.SetThreeD(ThreeD{LightDirection: "up"}), rect.SetThreeD(ThreeD{Material: "wood"}),
		rect.SetThreeD(ThreeD{BevelTop: Bevel3D{Kind: "round"}}), rect.SetThreeD(ThreeD{FieldOfView: 200}),
		rect.SetThreeD(ThreeD{Depth: -1}), rect.SetThreeD(ThreeD{Rotation: &Rotation3D{Latitude: math.Inf(1)}}),
	} {
		if err == nil {
			t.Error("a 3D look out of its range set")
		}
	}
	check(t, rect.SetThreeD(ThreeD{Material: "metal", Depth: Pt(5)}))
	rect.RemoveThreeD()
	if _, ok := rect.ThreeD(); ok {
		t.Error("a 3D look after its removal")
	}
}

// TestPlaceholderEffects gives the title of a slide a shadow, a glow and a
// 3D look, which pptx keeps all, and odp the shadow and the glow.
func TestPlaceholderEffects(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		check(t, s.SetLayout(TitleContentLayout))
		check(t, s.SetTitle("Title"))
		title, ok := s.Placeholder(TitlePlaceholder)
		if !ok {
			t.Fatal("no title")
		}
		check(t, title.SetShadow(Shadow{Distance: Pt(3), Angle: 45, Transparency: 0.5}))
		check(t, title.SetGlow(Glow{Radius: Pt(5), Color: RGB(0xFF, 0xC0, 0)}))
		check(t, title.SetThreeD(ThreeD{BevelTop: Bevel3D{Kind: "circle", Width: Pt(6), Height: Pt(6)}}))
		title, _ = rereadPresentation(t, pres).Slides()[0].Placeholder(TitlePlaceholder)
		_, shadow := title.Shadow()
		_, glow := title.Glow()
		_, threeD := title.ThreeD()
		if !shadow || !glow || threeD != (format == Pptx) {
			t.Errorf("%v: shadow %v, glow %v, 3D look %v read back", format, shadow, glow, threeD)
		}
	}
}
