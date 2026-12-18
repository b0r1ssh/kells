package kells

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// readablePresentation returns a presentation of what P1 and P2 write:
// slides of 4:3, text boxes of formatted text, shapes with fills, outlines
// and arrowheads, alternative text.
func readablePresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres := formattedPresentation(t, format)
	check(t, pres.SetSlideSize(Cm(25.4), Cm(19.05)))
	check(t, pres.SetProperties(Properties{Title: "Slides"}))
	shapes := shapesPresentation(t, format)
	pres.model.Slides = append(pres.model.Slides, shapes.model.Slides...)
	s := pres.AddSlide()
	r := s.AddShape(Rectangle, Rect{X: Cm(2), Y: Cm(2), Width: Cm(6), Height: Cm(3)})
	r.SetAltText("A red box")
	r.SetFillColor(RGB(0xC0, 0, 0))
	check(t, r.SetOutline(RGB(0, 0, 0x80), Pt(1)))
	r.AddParagraph("first")
	r.AddParagraph("second\tline").Runs()[0].SetBold(true)
	l := s.AddLine(Point{Cm(10), Cm(2)}, Point{Cm(12), Cm(8)})
	check(t, l.SetArrowheads(ArrowStealth, ArrowDiamond))
	check(t, l.SetOutline(RGB(0, 0x80, 0), Pt(2)))
	s.AddLine(Point{Cm(20), Cm(8)}, Point{Cm(14), Cm(2)}) // flipped both ways
	s.AddTextBox(Rect{X: Cm(2), Y: Cm(10), Width: Cm(10), Height: Cm(3)}, "one\ntwo")
	return pres
}

// normalizeSlides returns the slides of p as a format writes, then reads
// them: lengths in ODF to the 36 EMU of its hundredths of a millimetre,
// capitals and small capitals in DrawingML as one, the paragraphs of
// rectangles and ellipses centered and their runs white in ODF, as the
// writer writes them for LibreOffice.
func normalizeSlides(p *model.Presentation, format Format) []*model.Slide {
	q := func(v int64) int64 { return int64(math.Round(float64(v)/36)) * 36 }
	qo := func(o *model.Opt[int64]) {
		if o.Set {
			o.Value = q(o.Value)
		}
	}
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			if !sh.HasFill {
				sh.Fill = 0
			}
			if !sh.HasLine {
				sh.Line, sh.LineWidth = 0, 0
			}
			if format == Odp {
				sh.Frame = model.Rect{X: q(sh.Frame.X), Y: q(sh.Frame.Y), Width: q(sh.Frame.Width), Height: q(sh.Frame.Height)}
				sh.LineWidth = q(sh.LineWidth)
			}
			for _, para := range sh.Paragraphs {
				f := &para.Format
				if format == Odp {
					for _, o := range []*model.Opt[int64]{&f.IndentLeft, &f.IndentRight, &f.FirstLine, &f.SpaceBefore, &f.SpaceAfter} {
						qo(o)
					}
					f.LineSpacing.Value.Height = q(f.LineSpacing.Value.Height)
					if (sh.Kind == model.RectangleShape || sh.Kind == model.EllipseShape) && !f.Align.Set {
						f.Align = model.Some(model.AlignCenter)
					}
				}
				for i := range para.Runs {
					rf := &para.Runs[i].Format
					if format == Odp && (sh.Kind == model.RectangleShape || sh.Kind == model.EllipseShape) && !rf.Color.Set {
						rf.Color = model.Some[model.Color](0xFFFFFF)
					}
					if format == Pptx && rf.SmallCaps.Set && rf.SmallCaps.Value && rf.Caps.Set && rf.Caps.Value {
						rf.SmallCaps = model.Opt[bool]{}
					}
					if format == Odp {
						qo(&rf.LetterSpacing)
					}
				}
			}
		}
	}
	return p.Slides
}

func TestReadPresentationRoundTrip(t *testing.T) {
	t.Parallel()

	parts := map[Format][]string{
		Pptx: {"ppt/presentation.xml", "ppt/slides/slide1.xml", "ppt/slides/slide2.xml", "ppt/slides/slide3.xml", "ppt/slides/_rels/slide1.xml.rels"},
		Odp:  {"content.xml", "styles.xml"},
	}
	for format, names := range parts {
		written := readablePresentation(t, format)
		var first bytes.Buffer
		check(t, written.Write(&first))
		read, err := ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
		check(t, err)
		if read.Format() != format {
			t.Errorf("%v: read as %v", format, read.Format())
		}
		if w, h := read.SlideSize(); w != Cm(25.4) || h != Cm(19.05) {
			t.Errorf("%v: slide size %v by %v", format, w, h)
		}
		if read.Properties().Title != "Slides" {
			t.Errorf("%v: title %q", format, read.Properties().Title)
		}
		want, got := normalizeSlides(&written.model, format), read.model.Slides
		if len(got) != len(want) {
			t.Fatalf("%v: %d slides, want %d", format, len(got), len(want))
		}
		for i := range want {
			for j := range max(len(want[i].Shapes), len(got[i].Shapes)) {
				var w, g *model.Shape
				if j < len(want[i].Shapes) {
					w = want[i].Shapes[j]
				}
				if j < len(got[i].Shapes) {
					g = got[i].Shapes[j]
				}
				if !reflect.DeepEqual(w, g) {
					t.Errorf("%v: slide %d, shape %d read differs:\n got %s\nwant %s", format, i+1, j+1, dumpShape(g), dumpShape(w))
				}
			}
		}

		// Written again, what is read writes the same parts; in ODF, once
		// its lengths are those it writes, in hundredths of a millimetre,
		// which a width three times a line rounds otherwise.
		var again bytes.Buffer
		check(t, read.Write(&again))
		if format == Odp {
			first = again
			read, err = ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
			check(t, err)
			again = bytes.Buffer{}
			check(t, read.Write(&again))
		}
		wantParts, _ := readZip(t, first.Bytes())
		gotParts, _ := readZip(t, again.Bytes())
		for _, n := range names {
			if len(wantParts[n]) == 0 {
				t.Errorf("%v: no %s written", format, n)
			}
			if !bytes.Equal(wantParts[n], gotParts[n]) {
				t.Errorf("%v: %s written again differs:\n got %s\nwant %s", format, n, gotParts[n], wantParts[n])
			}
		}
	}
}

// dumpShape returns sh as text, with its paragraphs.
func dumpShape(sh *model.Shape) string {
	if sh == nil {
		return "none"
	}
	var b strings.Builder
	c := *sh
	c.Paragraphs = nil
	b.WriteString(dumpOne(c))
	for _, p := range sh.Paragraphs {
		b.WriteString("\n    " + strings.ReplaceAll(dumpOne(*p), "\t", "\\t"))
	}
	return b.String()
}

// minimalPptx returns a pptx file of one slide whose shape tree holds
// tree.
func minimalPptx(t *testing.T, tree string) []byte {
	t.Helper()

	const (
		rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
		ct  = "application/vnd.openxmlformats-officedocument.presentationml."
		ns  = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
			`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
	)
	return buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/ppt/presentation.xml" ContentType="`+ct+`presentation.main+xml"/>`+
			`<Override PartName="/ppt/slides/slide1.xml" ContentType="`+ct+`slide+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="r" Type="`+rel+`officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml", `<p:presentation `+ns+`><p:sldIdLst><p:sldId id="256" r:id="s1"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="s1" Type="`+rel+`slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml", `<p:sld `+ns+`><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`+
			tree+`</p:spTree></p:cSld></p:sld>`)
}

// TestReadGroups checks that the shapes of groups, nested or not, read
// as shapes of the slide, at their place on it, and those of alternate
// content by its fallback.
func TestReadGroups(t *testing.T) {
	t.Parallel()

	sp := func(name string, x, y, w, h int) string {
		return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="2" name="%s"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`+
			`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rightArrow"><a:avLst/></a:prstGeom>`+
			`<a:solidFill><a:srgbClr val="00B050"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`, name, x, y, w, h, name)
	}
	group := func(x, y, w, h, cx, cy, cw, ch int, inner string) string {
		return fmt.Sprintf(`<p:grpSp><p:nvGrpSpPr><p:cNvPr id="3" name="g"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>`+
			`<p:grpSpPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/><a:chOff x="%d" y="%d"/><a:chExt cx="%d" cy="%d"/></a:xfrm></p:grpSpPr>%s</p:grpSp>`,
			x, y, w, h, cx, cy, cw, ch, inner)
	}
	tree := sp("alone", 100, 200, 300, 400) +
		// Twice as large as its own space, which starts at 1000, 1000.
		group(10000, 20000, 2000, 2000, 1000, 1000, 1000, 1000,
			sp("in group", 1100, 1200, 100, 100)+
				group(1500, 1500, 400, 400, 0, 0, 200, 200, sp("nested", 100, 0, 100, 50))) +
		`<mc:AlternateContent><mc:Choice Requires="p14">` + sp("choice", 0, 0, 1, 1) + `</mc:Choice><mc:Fallback>` + sp("fallback", 5, 5, 5, 5) + `</mc:Fallback></mc:AlternateContent>`
	src := minimalPptx(t, tree)
	pres, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	want := map[string]Rect{
		"alone":    {X: 100, Y: 200, Width: 300, Height: 400},
		"in group": {X: 10200, Y: 20400, Width: 200, Height: 200},
		// The nested group: at 1500, 1500 of the group, 10000 + 500*2 on
		// the slide, twice its own scale of 2.
		"nested":   {X: 11400, Y: 21000, Width: 400, Height: 200},
		"fallback": {X: 5, Y: 5, Width: 5, Height: 5},
	}
	shapes := pres.Slides()[0].Shapes()
	if len(shapes) != len(want) {
		t.Fatalf("%d shapes, want %d", len(shapes), len(want))
	}
	for _, sh := range shapes {
		w, ok := want[sh.Text()]
		if !ok || sh.Frame() != w {
			t.Errorf("%q: frame %+v, want %+v", sh.Text(), sh.Frame(), w)
		}
		if c, ok := sh.FillColor(); !ok || c != RGB(0, 0xB0, 0x50) || sh.Kind() != Rectangle {
			t.Errorf("%q: kind %v, fill %v", sh.Text(), sh.Kind(), c)
		}
	}
}
