package kells

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDocumentPictures(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("before ")
	png := testPNG(t, 200, 100)
	pic, err := p.AddPicture(Rect{}, png)
	check(t, err)
	if pic.Kind() != Picture || pic.Wrap() != WrapInline || pic.Frame() != (Rect{Width: 200 * 9525, Height: 100 * 9525}) {
		t.Errorf("picture %v %v %+v", pic.Kind(), pic.Wrap(), pic.Frame())
	}
	if data, ok := pic.Picture(); !ok || !bytes.Equal(data, png) {
		t.Error("Picture() lost the picture")
	}
	half, err := p.AddPicture(Rect{Width: Cm(4)}, png)
	check(t, err)
	if half.Frame().Height != Cm(2) {
		t.Errorf("height %v, want in proportion", half.Frame().Height)
	}
	p.AddText(" after")
	if p.Text() != "before  after" || len(p.Shapes()) != 2 {
		t.Errorf("Text() = %q, %d shapes", p.Text(), len(p.Shapes()))
	}

	check(t, half.SetWrap(WrapSquare))
	if again := p.Shapes()[1]; again.Wrap() != WrapSquare || again.Wrap().String() != "WrapSquare" {
		t.Errorf("Wrap() = %v", again.Wrap())
	}
	half.SetAltText("half")
	if p.Shapes()[1].AltText() != "half" {
		t.Error("the alt text was lost")
	}

	link, err := doc.AddParagraph("").AddLinkedPicture(Rect{Width: Cm(2), Height: Cm(1)}, "photo.jpg")
	check(t, err)
	if target, ok := link.PictureLink(); !ok || target != "photo.jpg" {
		t.Errorf("PictureLink() = %q, %v", target, ok)
	}

	pres, _ := NewPresentation(Pptx)
	box := pres.AddSlide().AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "box")
	for name, err := range map[string]error{
		"slide paragraph":     func() error { _, err := box.Paragraphs()[0].AddPicture(Rect{}, png); return err }(),
		"not a picture":       func() error { _, err := p.AddPicture(Rect{}, []byte("no")); return err }(),
		"empty link":          func() error { _, err := p.AddLinkedPicture(Rect{Width: 1, Height: 1}, ""); return err }(),
		"link without height": func() error { _, err := p.AddLinkedPicture(Rect{Width: Cm(1)}, "a.png"); return err }(),
		"wrap on a slide":     box.SetWrap(WrapSquare),
		"unknown wrap":        pic.SetWrap(Wrap(9)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if Wrap(9).String() != "Wrap(9)" {
		t.Error("String of an unknown wrap")
	}
}

// picturesDocument returns a document of every picture D5 writes: one in
// the line of the text with alt text, the same floating with an outline,
// and a linked one.
func picturesDocument(t *testing.T, format Format) *Document {
	t.Helper()

	doc, _ := NewDocument(format)
	p := doc.AddParagraph("a ")
	pic, err := p.AddPicture(Rect{}, testPNG(t, 20, 10))
	check(t, err)
	pic.SetAltText("alt")
	fl, err := p.AddPicture(Rect{X: Cm(1), Y: Cm(2), Width: Cm(3), Height: Cm(1)}, testPNG(t, 20, 10))
	check(t, err)
	check(t, fl.SetWrap(WrapSquare))
	check(t, fl.SetOutline(RGB(0, 0, 0), Pt(1)))
	_, err = doc.AddParagraph("").AddLinkedPicture(Rect{Width: Cm(2), Height: Cm(1)}, "linked.png")
	check(t, err)
	return doc
}

func TestDocumentPicturesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Docx: {
			"word/document.xml": {
				`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`,
				`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="190500" cy="95250"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:docPr id="1" name="Picture 1" descr="alt"/>` +
					`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>` +
					`<pic:nvPicPr><pic:cNvPr id="0" name="Picture 1"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="rIdPicture1"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`,
				`<wp:anchor distT="0" distB="0" distL="114300" distR="114300" simplePos="0" relativeHeight="251659264" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1"><wp:simplePos x="0" y="0"/>` +
					`<wp:positionH relativeFrom="column"><wp:posOffset>360000</wp:posOffset></wp:positionH><wp:positionV relativeFrom="paragraph"><wp:posOffset>720000</wp:posOffset></wp:positionV>` +
					`<wp:extent cx="1080000" cy="360000"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:wrapSquare wrapText="bothSides"/><wp:docPr id="2" name="Picture 2"/>`,
				`<a:ln w="12700"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln></pic:spPr>`,
				`<a:blip r:link="rIdPicture2"/>`,
			},
			"word/_rels/document.xml.rels": {
				`<Relationship Id="rIdPicture1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/picture1.png"/>`,
				`<Relationship Id="rIdPicture2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="linked.png" TargetMode="External"/>`,
			},
			"[Content_Types].xml": {`<Override PartName="/word/media/picture1.png" ContentType="image/png"/>`},
		},
		Odt: {
			"content.xml": {
				`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"`,
				`<style:style style:name="fr1" style:family="graphic" style:parent-style-name="Graphics"><style:graphic-properties style:vertical-pos="top" style:vertical-rel="baseline" fo:border="none"/></style:style>` +
					`<style:style style:name="fr2" style:family="graphic" style:parent-style-name="Graphics"><style:graphic-properties style:wrap="parallel" style:number-wrapped-paragraphs="no-limit" fo:margin-left="0.3175cm" fo:margin-right="0.3175cm" ` +
					`style:horizontal-pos="from-left" style:horizontal-rel="paragraph" style:vertical-pos="from-top" style:vertical-rel="paragraph" fo:border="1pt solid #000000"/></style:style>`,
				`<text:p>a<text:s/><draw:frame draw:style-name="fr1" draw:name="Picture 1" text:anchor-type="as-char" draw:z-index="0" svg:width="0.5292cm" svg:height="0.2646cm">` +
					`<draw:image xlink:href="Pictures/picture1.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/><svg:desc>alt</svg:desc></draw:frame>` +
					`<draw:frame draw:style-name="fr2" draw:name="Picture 2" text:anchor-type="paragraph" draw:z-index="0" svg:x="1cm" svg:y="2cm" svg:width="3cm" svg:height="1cm">`,
				`<draw:image xlink:href="../linked.png"`,
			},
			"META-INF/manifest.xml": {`<manifest:file-entry manifest:full-path="Pictures/picture1.png" manifest:media-type="image/png"/>`},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := picturesDocument(t, format).Write(&b); err != nil {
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

// TestWrapsWritten checks how each wrap is written.
func TestWrapsWritten(t *testing.T) {
	t.Parallel()

	wants := map[Wrap][2]string{
		WrapTopBottom: {`<wp:wrapTopAndBottom/>`, `style:wrap="none"`},
		WrapInFront:   {`behindDoc="0"`, `style:wrap="run-through" style:run-through="foreground"`},
		WrapBehind:    {`behindDoc="1"`, `style:wrap="run-through" style:run-through="background"`},
	}
	for w, want := range wants {
		for i, format := range []Format{Docx, Odt} {
			doc, _ := NewDocument(format)
			pic, err := doc.AddParagraph("").AddPicture(Rect{Width: Cm(1), Height: Cm(1)}, testPNG(t, 2, 2))
			check(t, err)
			check(t, pic.SetWrap(w))
			var b bytes.Buffer
			check(t, doc.Write(&b))
			got, _ := readZip(t, b.Bytes())
			all := string(got["word/document.xml"]) + string(got["content.xml"])
			if !strings.Contains(all, want[i]) || w != WrapTopBottom && i == 0 && !strings.Contains(all, `<wp:wrapNone/>`) {
				t.Errorf("%v %v: no %s", format, w, want[i])
			}
		}
	}
}

// TestLinksSaved checks that Save links the pictures of docx, pptx and xlsx
// files by a file URL from the folder of the file, which Word and PowerPoint
// need, and those of odt, odp and ods files by a relative path, while Write
// keeps the link as it is.
func TestLinksSaved(t *testing.T) {
	t.Parallel()

	const target = "sub dir/linked.png"
	doc, _ := NewDocument(Docx)
	_, err := doc.AddParagraph("").AddLinkedPicture(Rect{Width: Cm(1), Height: Cm(1)}, target)
	check(t, err)
	pres, _ := NewPresentation(Pptx)
	_, err = pres.AddSlide().AddLinkedPicture(Rect{Width: Cm(1), Height: Cm(1)}, target)
	check(t, err)
	book, _ := NewWorkbook(Xlsx)
	sheet, _ := book.AddSheet("Pictures")
	_, err = sheet.AddLinkedPicture("B2:C5", target)
	check(t, err)

	dir := t.TempDir()
	for _, c := range []struct {
		save  func(string, ...Option) error
		write func(io.Writer, ...Option) error
		name  string
		part  string
	}{
		{doc.Save, doc.Write, "a.docx", "word/_rels/document.xml.rels"},
		{pres.Save, pres.Write, "a.pptx", "ppt/slides/_rels/slide1.xml.rels"},
		{book.Save, book.Write, "a.xlsx", "xl/drawings/_rels/drawing1.xml.rels"},
		{doc.Save, nil, "a.odt", "content.xml"},
		{pres.Save, nil, "a.odp", "content.xml"},
		{book.Save, nil, "a.ods", "content.xml"},
	} {
		path := filepath.Join(dir, c.name)
		check(t, c.save(path))
		data, err := os.ReadFile(path)
		check(t, err)
		parts, _ := readZip(t, data)
		got := string(parts[c.part])
		want := `Target="file:///`
		if c.write == nil {
			want = `xlink:href="../sub dir/linked.png"`
		}
		if !strings.Contains(got, want) || c.write != nil && !strings.Contains(got, `/sub dir/linked.png" TargetMode="External"`) {
			t.Errorf("%s: no link from the folder of the file in\n%s", c.name, got)
		}
		if c.write == nil {
			continue
		}
		var b bytes.Buffer
		check(t, c.write(&b))
		parts, _ = readZip(t, b.Bytes())
		if !strings.Contains(string(parts[c.part]), `Target="sub dir/linked.png" TargetMode="External"`) {
			t.Errorf("%s: Write changed the link\n%s", c.name, parts[c.part])
		}
	}
	if link, _ := doc.Paragraphs()[0].Shapes()[0].PictureLink(); link != target {
		t.Errorf("Save changed the link of the document to %q", link)
	}
}

// TestDocumentShapes writes shapes in each format of documents, of each
// kind, wrap and anchor, and reads them back.
func TestDocumentShapes(t *testing.T) {
	t.Parallel()

	near := func(a, b Length) bool { return a-b < 360 && b-a < 360 } // a hundredth of a millimetre
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("text")
		rect, err := p.AddShape(Rectangle, Rect{X: Cm(1), Y: Cm(2), Width: Cm(4), Height: Cm(2)})
		check(t, err)
		addParagraph(t, rect, "rectangle")
		check(t, rect.SetWrap(WrapSquare))
		oval, err := p.AddShape(Ellipse, Rect{X: Cm(6), Y: Cm(2), Width: Cm(3), Height: Cm(2)})
		check(t, err)
		check(t, oval.SetAnchor(AnchorPage))
		check(t, oval.SetWrap(WrapBehind))
		check(t, oval.SetFillColor(RGB(0xC0, 0x50, 0x4D)))
		box, err := p.AddTextBox(Rect{X: Cm(10), Y: Cm(2), Width: Cm(4), Height: Cm(2)}, "one\ntwo")
		check(t, err)
		check(t, box.SetWrap(WrapTopBottom))
		line, err := p.AddLine(Point{X: Cm(15), Y: Cm(5)}, Point{X: Cm(1), Y: Cm(4)})
		check(t, err)
		check(t, line.SetArrowheads(ArrowOval, ArrowTriangle))
		inline, err := doc.AddParagraph("").AddShape(Ellipse, Rect{Width: Cm(1), Height: Cm(1)})
		check(t, err)
		check(t, inline.SetWrap(WrapInline))

		var b bytes.Buffer
		check(t, doc.Write(&b))
		read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		var got []*Shape
		for _, p := range read.Paragraphs() {
			got = append(got, p.Shapes()...)
		}
		want := []*Shape{rect, oval, box, line, inline}
		if len(got) != len(want) {
			t.Fatalf("%v: %d shapes, want %d", format, len(got), len(want))
		}
		for i, w := range want {
			g := got[i]
			wf, gf := w.Frame(), g.Frame()
			if w.Wrap() == WrapInline {
				wf.X, wf.Y = 0, 0
			}
			if g.Kind() != w.Kind() || g.Wrap() != w.Wrap() || g.Anchor() != w.Anchor() || g.Text() != w.Text() ||
				!near(gf.X, wf.X) || !near(gf.Y, wf.Y) || !near(gf.Width, wf.Width) || !near(gf.Height, wf.Height) {
				t.Errorf("%v shape %d: %v %v %v %v %q, want %v %v %v %v %q", format, i,
					g.Kind(), gf, g.Wrap(), g.Anchor(), g.Text(), w.Kind(), wf, w.Wrap(), w.Anchor(), w.Text())
			}
			wc, wFill := w.FillColor()
			gc, gFill := g.FillColor()
			wl, ww, wLine := w.Outline()
			gl, gw, gLine := g.Outline()
			if gFill != wFill || wFill && gc != wc || gLine != wLine || gl != wl || !near(gw, ww) {
				t.Errorf("%v shape %d: fill %v %v, outline %v %v %v; want %v %v, %v %v %v", format, i, gc, gFill, gl, gw, gLine, wc, wFill, wl, ww, wLine)
			}
			if gs, ge := g.Arrowheads(); gs != ArrowNone && i != 3 || i == 3 && (gs != ArrowOval || ge != ArrowTriangle) {
				t.Errorf("%v shape %d: arrowheads %v %v", format, i, gs, ge)
			}
		}
		if s, e := got[3].Endpoints(); !near(s.X, Cm(15)) || !near(s.Y, Cm(5)) || !near(e.X, Cm(1)) || !near(e.Y, Cm(4)) {
			t.Errorf("%v: line from %v to %v", format, s, e)
		}
	}
}

func TestDocumentShapeErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	box := pres.AddSlide().AddTextBox(Rect{Width: Cm(2), Height: Cm(1)}, "slide")
	if _, err := box.Paragraphs()[0].AddShape(Rectangle, Rect{}); err == nil {
		t.Error("a shape in the paragraph of a slide")
	}
	if err := box.SetAnchor(AnchorPage); err == nil {
		t.Error("an anchor for the shape of a slide")
	}
	doc, _ := NewDocument(Docx)
	sh, err := doc.AddParagraph("").AddTextBox(Rect{}, "box")
	check(t, err)
	if err := sh.SetAnchor(Anchor(7)); err == nil {
		t.Error("an unknown anchor")
	}
	if _, err := sh.Paragraphs()[0].AddShape(Line, Rect{}); err == nil {
		t.Error("a shape in the paragraph of a text box")
	}
	if AnchorPage.String() != "AnchorPage" || Anchor(7).String() != "Anchor(7)" {
		t.Errorf("anchors named %s, %s", AnchorPage, Anchor(7))
	}
}

// TestDrawingsOfTextBoxes takes the drawings that the text of a text box holds, a
// picture and a group: they are drawings of the document, as those of its text,
// in the line in docx files, as Word has no others there.
func TestDrawingsOfTextBoxes(t *testing.T) {
	t.Parallel()

	for format, wrap := range map[Format]Wrap{Docx: WrapInline, Odt: WrapSquare} {
		doc, _ := NewDocument(format)
		box, err := doc.AddParagraph("").AddTextBox(Rect{Width: Cm(9), Height: Cm(6)}, "")
		check(t, err)
		// A paragraph of a text box takes no drawing: those of another one go to it.
		p := doc.AddParagraph("")
		_, err = p.AddPicture(Rect{}, testPNG(t, 4, 4))
		check(t, err)
		rect, err := p.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
		check(t, err)
		oval, err := p.AddShape(Ellipse, Rect{X: Cm(3), Width: Cm(2), Height: Cm(1)})
		check(t, err)
		in, err := box.InsertParagraphAfter(box.Paragraphs()[0], "")
		check(t, err)
		in.model.Runs, p.model.Runs = p.model.Runs, nil

		group, err := in.GroupShapes(rect, oval)
		check(t, err)
		check(t, group.SetWrap(WrapSquare))
		in = reread(t, doc).Paragraphs()[0].Shapes()[0].Paragraphs()[1]
		shapes := in.Shapes()
		if len(shapes) != 2 || shapes[0].Kind() != Picture || shapes[1].Kind() != Group || shapes[1].Wrap() != wrap {
			t.Fatalf("%v: the text box holds %v", format, shapes)
		}
		shapes[1].BringToFront()
		if _, err := shapes[1].Ungroup(); err != nil || len(in.Shapes()) != 3 {
			t.Errorf("%v: %d drawings once ungrouped, %v", format, len(in.Shapes()), err)
		}
	}
}

// TestWordShapes reads a shape as Word writes it: in a choice of
// mc:AlternateContent, its fill and outline those of the theme its style
// names.
func TestWordShapes(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	sh, err := doc.AddParagraph("").AddShape(Rectangle, Rect{X: Cm(1), Y: Cm(1), Width: Cm(3), Height: Cm(2)})
	check(t, err)
	addParagraph(t, sh, "styled")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "word/document.xml", "<w:document ", `<w:document xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" `)
	edit(t, parts, "word/document.xml", "<w:r><w:drawing>", `<w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing>`)
	edit(t, parts, "word/document.xml", "</w:drawing></w:r>", `</w:drawing></mc:Choice><mc:Fallback><w:pict/></mc:Fallback></mc:AlternateContent></w:r>`)
	parts["word/document.xml"] = regexp.MustCompile(`<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln .*?</a:ln></wps:spPr>`).ReplaceAll(parts["word/document.xml"],
		[]byte(`</wps:spPr><wps:style><a:lnRef idx="2"><a:schemeClr val="accent1"><a:shade val="50000"/></a:schemeClr></a:lnRef>`+
			`<a:fillRef idx="1"><a:schemeClr val="accent1"/></a:fillRef><a:effectRef idx="0"><a:schemeClr val="accent1"/></a:effectRef>`+
			`<a:fontRef idx="minor"><a:schemeClr val="lt1"/></a:fontRef></wps:style>`))
	parts["word/theme/theme1.xml"] = []byte(`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="T"><a:themeElements>` +
		`<a:clrScheme name="C"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:accent1><a:srgbClr val="C00000"/></a:accent1></a:clrScheme>` +
		`<a:fontScheme name="F"><a:majorFont><a:latin typeface="Aptos Display"/></a:majorFont><a:minorFont><a:latin typeface="Aptos"/></a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="S"><a:fillStyleLst/><a:lnStyleLst><a:ln w="6350"/><a:ln w="12700"/><a:ln w="19050"/></a:lnStyleLst></a:fmtScheme></a:themeElements></a:theme>`)
	src := rebuild(t, parts, names)

	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	shapes := read.Paragraphs()[0].Shapes()
	if len(shapes) != 1 || shapes[0].Kind() != Rectangle || shapes[0].Text() != "styled" {
		t.Fatalf("shapes %v", shapes)
	}
	fill, _ := shapes[0].FillColor()
	line, width, _ := shapes[0].Outline()
	if to, linked := line.Theme(); fill != read.ThemeColor(Accent1) || fill.Hex() != "C00000" || !linked || to != Accent1 || line.Hex() != "8C0000" || width != Pt(1) {
		t.Errorf("fill %v, outline %v %v; want the accent of the theme, and shaded by half in 1 pt, as Office draws it", fill, line, width)
	}
}
