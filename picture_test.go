package kells

import (
	"bytes"
	"cmp"
	"image"
	imgcolor "image/color"
	"image/gif"
	"image/jpeg"
	"maps"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func TestPictures(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	png := testPNG(t, 200, 100)
	for _, tt := range []struct {
		frame, want Rect
	}{
		{Rect{X: Cm(1), Y: Cm(2)}, Rect{X: Cm(1), Y: Cm(2), Width: 200 * 9525, Height: 100 * 9525}}, // its own size, 96 pixels an inch
		{Rect{Width: Cm(10)}, Rect{Width: Cm(10), Height: Cm(5)}},                                   // the height in proportion
		{Rect{Height: Cm(2)}, Rect{Width: Cm(4), Height: Cm(2)}},                                    // the width in proportion
		{Rect{Width: Cm(3), Height: Cm(3)}, Rect{Width: Cm(3), Height: Cm(3)}},                      // as given
		{Rect{Width: -Cm(1), Height: -Cm(1)}, Rect{Width: 200 * 9525, Height: 100 * 9525}},          // negative counts as none
	} {
		sh, err := s.AddPicture(tt.frame, png)
		check(t, err)
		if got := sh.Frame(); got != tt.want {
			t.Errorf("AddPicture(%+v): frame %+v, want %+v", tt.frame, got, tt.want)
		}
		if sh.Kind() != Picture || sh.Kind().String() != "picture" {
			t.Errorf("kind %v", sh.Kind())
		}
		if data, ok := sh.Picture(); !ok || !bytes.Equal(data, png) {
			t.Error("Picture() lost the picture")
		}
		if _, ok := sh.PictureLink(); ok {
			t.Error("an embedded picture has a link")
		}
		if _, ok := sh.FillColor(); ok {
			t.Error("a new picture has a fill")
		}
		if _, _, ok := sh.Outline(); ok {
			t.Error("a new picture has an outline")
		}
	}

	var j, g bytes.Buffer
	check(t, jpeg.Encode(&j, image.NewGray(image.Rect(0, 0, 8, 4)), nil))
	check(t, gif.Encode(&g, image.NewPaletted(image.Rect(0, 0, 4, 8), imgcolor.Palette{imgcolor.Black, imgcolor.White}), nil))
	for name, data := range map[string][]byte{"jpeg": j.Bytes(), "gif": g.Bytes()} {
		if _, err := s.AddPicture(Rect{}, data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	// A picture given away is a copy: changing it changes nothing.
	sh, _ := s.AddPicture(Rect{}, png)
	data, _ := sh.Picture()
	data[0] = 0
	if again, _ := sh.Picture(); again[0] == 0 {
		t.Error("Picture() returned the bytes the shape holds")
	}

	link, err := s.AddLinkedPicture(Rect{Width: Cm(4), Height: Cm(3)}, "photos/beach.jpg")
	check(t, err)
	if target, ok := link.PictureLink(); !ok || target != "photos/beach.jpg" {
		t.Errorf("PictureLink() = %q, %v", target, ok)
	}
	if _, ok := link.Picture(); ok {
		t.Error("a linked picture holds a picture")
	}
	check(t, link.SetPicture(png))
	if _, ok := link.PictureLink(); ok {
		t.Error("SetPicture kept the link")
	}
	check(t, link.SetPictureLink("https://example.com/a.png"))
	if _, ok := link.Picture(); ok {
		t.Error("SetPictureLink kept the picture")
	}

	rect := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(2)})
	for name, err := range map[string]error{
		"not a picture":            func() error { _, err := s.AddPicture(Rect{}, []byte("not a picture")); return err }(),
		"no picture":               func() error { _, err := s.AddPicture(Rect{}, nil); return err }(),
		"empty link":               func() error { _, err := s.AddLinkedPicture(Rect{Width: 1, Height: 1}, " "); return err }(),
		"control in link":          func() error { _, err := s.AddLinkedPicture(Rect{Width: 1, Height: 1}, "a\nb"); return err }(),
		"link without size":        func() error { _, err := s.AddLinkedPicture(Rect{Width: Cm(1)}, "a.png"); return err }(),
		"picture in a rectangle":   rect.SetPicture(png),
		"link in a rectangle":      rect.SetPictureLink("a.png"),
		"bad picture in a picture": link.SetPicture([]byte("GIF8")),
		"empty link in a picture":  link.SetPictureLink(""),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, ok := rect.Picture(); ok {
		t.Error("a rectangle holds a picture")
	}
}

func TestAltText(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Odp)
	s := pres.AddSlide()
	pic, _ := s.AddPicture(Rect{}, testPNG(t, 2, 2))
	for _, sh := range []*Shape{
		s.AddTextBox(Rect{}, "text"), s.AddShape(Ellipse, Rect{}), s.AddLine(Point{}, Point{X: 1}), pic,
	} {
		if sh.AltText() != "" {
			t.Errorf("a new %v has alt text", sh.Kind())
		}
		sh.SetAltText("what it shows")
		if sh.AltText() != "what it shows" {
			t.Errorf("%v: AltText() = %q", sh.Kind(), sh.AltText())
		}
		sh.SetAltText("")
		if sh.AltText() != "" {
			t.Errorf("%v: \"\" kept the alt text", sh.Kind())
		}
	}
}

// picturesPresentation returns a presentation of two slides with the same
// picture, a linked picture, and shapes of every kind with alt text.
func picturesPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres, _ := NewPresentation(format)
	s := pres.AddSlide()
	pic, err := s.AddPicture(Rect{X: Cm(1), Y: Cm(1)}, testPNG(t, 20, 10))
	check(t, err)
	pic.SetAltText("alt <a> & b")
	check(t, pic.SetOutline(RGB(0, 0, 0), Pt(2)))
	_, err = s.AddLinkedPicture(Rect{Width: Cm(2), Height: Cm(1)}, "linked.png")
	check(t, err)
	s.AddTextBox(Rect{Width: Cm(5), Height: Cm(1)}, "text").SetAltText("box")
	s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(2)}).SetAltText("rectangle")
	s.AddLine(Point{}, Point{X: Cm(1), Y: Cm(1)}).SetAltText("line")
	_, err = pres.AddSlide().AddPicture(Rect{}, testPNG(t, 20, 10))
	check(t, err)
	return pres
}

func TestPicturesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Pptx: {
			"ppt/slides/slide1.xml": {
				`<p:pic><p:nvPicPr><p:cNvPr id="2" name="Picture 1" descr="alt &lt;a&gt; &amp; b"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>` +
					`<p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>` +
					`<p:spPr><a:xfrm><a:off x="360000" y="360000"/><a:ext cx="190500" cy="95250"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>` +
					`<a:ln w="25400"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln></p:spPr></p:pic>`,
				`<p:blipFill><a:blip r:link="rId3"/>`,
				`<p:cNvPr id="4" name="TextBox 3" descr="box"/>`,
				`<p:cNvPr id="5" name="Rectangle 4" descr="rectangle"/>`,
				`<p:cNvPr id="6" name="Straight Connector 5" descr="line"/>`,
			},
			"ppt/slides/_rels/slide1.xml.rels": {
				`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.png"/>`,
				`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="linked.png" TargetMode="External"/>`,
			},
			"ppt/slides/_rels/slide2.xml.rels": {`Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.png"`},
			"[Content_Types].xml":              {`<Override PartName="/ppt/media/image1.png" ContentType="image/png"/>`},
		},
		Odp: {
			"content.xml": {
				`<draw:frame draw:style-name="gr1" svg:x="1cm" svg:y="1cm" svg:width="0.5292cm" svg:height="0.2646cm"><draw:image xlink:href="Pictures/image1.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/><svg:desc>alt &lt;a&gt; &amp; b</svg:desc></draw:frame>`,
				`<draw:image xlink:href="../linked.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/></draw:frame>`,
				`<style:style style:name="gr1" style:family="graphic"><style:graphic-properties draw:stroke="solid" svg:stroke-color="#000000" svg:stroke-width="0.0706cm" draw:fill="none"/></style:style>`,
				`</draw:text-box><svg:desc>box</svg:desc></draw:frame>`,
				`svg:height="2cm"><svg:desc>rectangle</svg:desc><draw:enhanced-geometry svg:viewBox="0 0 21600 21600" draw:type="rectangle" draw:enhanced-path="M 0 0 L 21600 0 21600 21600 0 21600 Z N"/></draw:custom-shape>`,
				`svg:y2="1cm"><svg:desc>line</svg:desc></draw:line>`,
			},
			"META-INF/manifest.xml": {`<manifest:file-entry manifest:full-path="Pictures/image1.png" manifest:media-type="image/png"/>`},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := picturesPresentation(t, format).Write(&b); err != nil {
			t.Fatal(err)
		}
		got, names := readZip(t, b.Bytes())
		pictures := 0
		for _, name := range names {
			if strings.HasSuffix(name, ".png") {
				pictures++
			}
		}
		if pictures != 1 {
			t.Errorf("%v: %d pictures, want the same one once", format, pictures)
		}
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
}

// TestPictureFormats checks the pictures of TIFF, BMP and WebP, which the
// standard library does not read, and of the metafiles EMF, WMF and PICT:
// added to files of each format, written with their media type, and read
// back.
func TestPictureFormats(t *testing.T) {
	t.Parallel()

	var tiffData, bmpData bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 3, 2))
	check(t, tiff.Encode(&tiffData, img, nil))
	check(t, bmp.Encode(&bmpData, img))
	// A picture of 3 by 2 pixels cwebp encoded, lossless.
	webpData := []byte("RIFF&\x00\x00\x00WEBPVP8L\x19\x00\x00\x00/\x02@\x00\x00\x1f0P\xf3/ (\xf2\x7f\xb4\xf9\x0fn\"09\x11\xfd\x8f\x00\x00")
	pictures := map[string][]byte{"tiff": tiffData.Bytes(), "bmp": bmpData.Bytes(), "webp": webpData}
	maps.Copy(pictures, testMetafiles())
	mediaTypes := map[string]string{"emf": "image/x-emf", "wmf": "image/x-wmf", "pict": "image/pict"}
	for ext, data := range pictures {
		size := Rect{Width: 3 * 9525, Height: 2 * 9525}
		if mediaTypes[ext] != "" {
			size = Rect{Width: 96 * 9525, Height: 48 * 9525}
		}
		mediaType := cmp.Or(mediaTypes[ext], "image/"+ext)
		for _, format := range []Format{Pptx, Odp, Docx, Odt, Xlsx, Ods} {
			var b bytes.Buffer
			switch format {
			case Pptx, Odp:
				pres, _ := NewPresentation(format)
				sh, err := pres.AddSlide().AddPicture(Rect{}, data)
				check(t, err)
				if sh.Frame() != size {
					t.Errorf("%s in %v: frame %+v", ext, format, sh.Frame())
				}
				check(t, pres.Write(&b))
			case Docx, Odt:
				doc, _ := NewDocument(format)
				_, err := doc.AddParagraph("").AddPicture(Rect{}, data)
				check(t, err)
				check(t, doc.Write(&b))
			default:
				book, _ := NewWorkbook(format)
				sheet, _ := book.AddSheet("Pictures")
				_, err := sheet.AddPicture("B2", data)
				check(t, err)
				check(t, book.Write(&b))
			}
			parts, names := readZip(t, b.Bytes())
			var part string
			for _, n := range names {
				if strings.HasSuffix(n, "."+ext) {
					part = n
				}
			}
			index := parts["[Content_Types].xml"]
			if format == Odp || format == Odt || format == Ods {
				index = parts["META-INF/manifest.xml"]
			}
			if part == "" || !bytes.Equal(parts[part], data) || !strings.Contains(string(index), `"`+mediaType+`"`) {
				t.Errorf("%s in %v: part %q, media type in\n%s", ext, format, part, index)
			}

			var shapes []*Shape
			switch format {
			case Pptx, Odp:
				pres, err := ReadPresentation(bytes.NewReader(b.Bytes()), int64(b.Len()))
				check(t, err)
				shapes = pres.Slides()[0].Shapes()
			case Docx, Odt:
				doc, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
				check(t, err)
				shapes = doc.Paragraphs()[0].Shapes()
			default:
				book, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
				check(t, err)
				shapes = book.Sheets()[0].Shapes()
			}
			if len(shapes) != 1 {
				t.Fatalf("%s in %v read back: %d shapes", ext, format, len(shapes))
			}
			if got, ok := shapes[0].Picture(); !ok || !bytes.Equal(got, data) {
				t.Errorf("%s in %v read back without its picture", ext, format)
			}
		}
	}
}
