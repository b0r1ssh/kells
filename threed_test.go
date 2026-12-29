package kells

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"reflect"
	"regexp"
	"strings"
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
		check(t, s.SetLayout(layoutOf(t, pres, TitleContentLayout)))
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

// TestExtrusion writes 3D looks in the ODF formats as extrusions, as
// LibreOffice converts them: a turned one in perspective, an isometric one
// in metal and an oblique one of its own depth color come back of the
// same depth, material and color, and written again the same; a flat one,
// of a bevel, is lost.
func TestExtrusion(t *testing.T) {
	t.Parallel()

	purple := Color{R: 0x70, G: 0x30, B: 0xA0}
	solids := []ThreeD{
		{Camera: "perspectiveFront", Rotation: &Rotation3D{Latitude: 20, Longitude: 320}, Depth: Pt(20)},
		{Camera: "isometricTopUp", Material: "metal", Depth: Pt(20)},
		{Camera: "obliqueBottomRight", Depth: Pt(25), DepthColor: &purple, LightRig: "harsh"},
		{BevelTop: Bevel3D{Kind: "circle", Width: Pt(6), Height: Pt(6)}},
	}
	frame := func(i int) Rect { return Rect{X: Cm(float64(5 * i)), Y: Cm(2), Width: Cm(4), Height: Cm(3)} }
	extrusions := func(b []byte) string {
		r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		check(t, err)
		f, err := r.Open("content.xml")
		check(t, err)
		data, err := io.ReadAll(f)
		check(t, err)
		return strings.Join(regexp.MustCompile(`(draw|dr3d):(extrusion[a-z-]*|projection|shade-mode)="[^"]*"`).FindAllString(string(data), -1), " ")
	}
	for _, format := range []Format{Odp, Odt, Ods} {
		var file File
		var shapes func(f File) []*Shape
		switch format {
		case Odp:
			pres, _ := NewPresentation(format)
			s := pres.AddSlide()
			for i := range solids {
				s.AddShape(Rectangle, frame(i))
			}
			file, shapes = pres, func(f File) []*Shape { return f.(*Presentation).Slides()[0].Shapes() }
		case Odt:
			doc, _ := NewDocument(format)
			p := doc.AddParagraph("3D")
			for i := range solids {
				_, err := p.AddShape(Rectangle, frame(i))
				check(t, err)
			}
			file, shapes = doc, func(f File) []*Shape { return f.(*Document).Paragraphs()[0].Shapes() }
		case Ods:
			book, _ := NewWorkbook(format)
			sheet, _ := book.AddSheet("3D")
			for i := range solids {
				_, err := sheet.AddShape(Rectangle, cellRef(1, 3*i)+":"+cellRef(5, 3*i+1))
				check(t, err)
			}
			file, shapes = book, func(f File) []*Shape { return f.(*Workbook).Sheets()[0].Shapes() }
		}
		for i, sh := range shapes(file) {
			check(t, sh.SetThreeD(solids[i]))
		}
		var first bytes.Buffer
		check(t, file.Write(&first))
		var read File
		var err error
		switch r := bytes.NewReader(first.Bytes()); format {
		case Odp:
			read, err = ReadPresentation(r, r.Size())
		case Odt:
			read, err = ReadDocument(r, r.Size())
		default:
			read, err = ReadWorkbook(r, r.Size())
		}
		check(t, err)
		back := shapes(read)
		for i, want := range solids {
			got, ok := back[i].ThreeD()
			switch {
			case i == 3:
				if ok {
					t.Errorf("%v: a flat 3D look read back: %+v", format, got)
				}
			case !ok:
				t.Errorf("%v: 3D look %d not read back", format, i)
			case got.Depth-want.Depth > 40 || want.Depth-got.Depth > 40 || got.Material != want.Material || !reflect.DeepEqual(got.DepthColor, want.DepthColor) ||
				want.LightRig != "" && got.LightRig != want.LightRig:
				t.Errorf("%v: 3D look %d read back as %+v", format, i, got)
			}
		}
		var second bytes.Buffer
		check(t, read.Write(&second))
		if a, b := extrusions(first.Bytes()), extrusions(second.Bytes()); a != b || a == "" {
			t.Errorf("%v: extrusions written again otherwise:\n%s\n%s", format, a, b)
		}
	}
}
