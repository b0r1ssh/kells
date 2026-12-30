package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestShapes(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	frame := Rect{X: Cm(1), Y: Cm(2), Width: Cm(8), Height: Cm(4)}
	rect := s.AddShape(Rectangle, frame)
	ellipse := s.AddShape(Ellipse, frame)
	box := s.AddShape(TextBox, frame)
	line := s.AddShape(Line, frame)
	odd := s.AddShape(ShapeKind(999), frame)

	kinds := make([]string, 0, len(s.Shapes()))
	for _, sh := range s.Shapes() {
		kinds = append(kinds, sh.Kind().String())
	}
	if got := strings.Join(kinds, "|"); got != "rectangle|ellipse|text box|line|rectangle" {
		t.Errorf("kinds %s", got)
	}
	if odd.Kind() != Rectangle || ShapeKind(999).String() != "ShapeKind(999)" {
		t.Error("an unknown kind is no rectangle")
	}
	for _, sh := range []*Shape{rect, ellipse} {
		if c, ok := sh.FillColor(); !ok || c != accent {
			t.Errorf("%v fill %v, %v", sh.Kind(), c, ok)
		}
		c, w, ok := sh.Outline()
		if to, linked := c.Theme(); !ok || c.Hex() != "2F528F" || !linked || to != Accent1 || w != Pt(1) {
			t.Errorf("%v outline %v %v %v", sh.Kind(), c, w, ok)
		}
	}
	if _, ok := box.FillColor(); ok {
		t.Error("a text box has a fill")
	}
	if _, _, ok := box.Outline(); ok {
		t.Error("a text box has an outline")
	}
	if _, ok := line.FillColor(); ok {
		t.Error("a line has a fill")
	}
	if c, w, ok := line.Outline(); !ok || c != accent || w != Pt(0.75) {
		t.Errorf("line outline %v %v %v", c, w, ok)
	}
	if start, end := line.Endpoints(); start != (Point{Cm(1), Cm(2)}) || end != (Point{Cm(9), Cm(6)}) {
		t.Errorf("line across its frame from %v to %v", start, end)
	}

	check(t, rect.SetFillColor(RGB(1, 2, 3)))
	if c, _ := rect.FillColor(); c != RGB(1, 2, 3) {
		t.Errorf("fill %v", c)
	}
	rect.RemoveFill()
	if _, ok := rect.FillColor(); ok {
		t.Error("RemoveFill kept the fill")
	}
	check(t, rect.SetOutline(RGB(9, 8, 7), Pt(3)))
	if c, w, _ := rect.Outline(); c != RGB(9, 8, 7) || w != Pt(3) {
		t.Errorf("outline %v %v", c, w)
	}
	for _, w := range []Length{0, -Pt(1), Pt(1585)} {
		if err := rect.SetOutline(RGB(0, 0, 0), w); err == nil {
			t.Errorf("SetOutline width %v accepted", w)
		}
	}
	rect.RemoveOutline()
	if _, _, ok := rect.Outline(); ok {
		t.Error("RemoveOutline kept the outline")
	}
	rect.SetFrame(Rect{X: Cm(3), Width: -Cm(1), Height: Cm(2)})
	if f := rect.Frame(); f != (Rect{X: Cm(3), Height: Cm(2)}) {
		t.Errorf("frame %v", f)
	}

	addParagraph(t, ellipse, "one")
	addParagraph(t, ellipse, "two\nlines")
	if got := ellipse.Text(); got != "one\ntwo\nlines" || len(ellipse.Paragraphs()) != 2 {
		t.Errorf("text %q", got)
	}
	if len(box.Paragraphs()) != 0 {
		t.Error("an empty text box has paragraphs")
	}
}

func TestLines(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Odp)
	s := pres.AddSlide()
	a, b := Point{Cm(2), Cm(3)}, Point{Cm(10), Cm(7)}
	for _, tt := range []struct{ start, end Point }{{a, b}, {b, a}, {Point{a.X, b.Y}, Point{b.X, a.Y}}, {Point{b.X, a.Y}, Point{a.X, b.Y}}} {
		line := s.AddLine(tt.start, tt.end)
		if f := line.Frame(); f != (Rect{X: Cm(2), Y: Cm(3), Width: Cm(8), Height: Cm(4)}) {
			t.Errorf("line from %v to %v: frame %v", tt.start, tt.end, f)
		}
		if start, end := line.Endpoints(); start != tt.start || end != tt.end {
			t.Errorf("line from %v to %v: endpoints %v %v", tt.start, tt.end, start, end)
		}
	}
	line := s.AddLine(a, a)
	if f := line.Frame(); f.Width != 0 || f.Height != 0 {
		t.Errorf("a line to its start has frame %v", f)
	}
	check(t, line.SetEndpoints(b, a))
	if start, end := line.Endpoints(); start != b || end != a {
		t.Errorf("SetEndpoints: %v %v", start, end)
	}
	if start, end := line.Arrowheads(); start != ArrowNone || end != ArrowNone {
		t.Error("a new line has arrowheads")
	}
	for h := ArrowNone; h <= ArrowOpen; h++ {
		check(t, line.SetArrowheads(h, ArrowOpen-h))
		if start, end := line.Arrowheads(); start != h || end != ArrowOpen-h {
			t.Errorf("Arrowheads() = %v %v", start, end)
		}
	}
	if err := line.SetArrowheads(Arrowhead(-1), ArrowNone); err == nil {
		t.Error("unknown arrowhead accepted")
	}
}

// shapesPresentation returns a presentation with a slide of each kind of
// shape.
func shapesPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()
	pres, _ := NewPresentation(format)
	s := pres.AddSlide()
	addParagraph(t, s.AddShape(Rectangle, Rect{X: Cm(1), Y: Cm(1), Width: Cm(8), Height: Cm(4)}), "Rectangle")
	e := s.AddShape(Ellipse, Rect{X: Cm(10), Y: Cm(1), Width: Cm(8), Height: Cm(4)})
	check(t, e.SetFillColor(RGB(0xED, 0x7D, 0x31)))
	check(t, e.SetOutline(RGB(0, 0, 0), Pt(3)))
	p := addParagraph(t, e, "Left")
	check(t, p.SetAlignment(AlignLeft))
	n := s.AddShape(Rectangle, Rect{X: Cm(19), Y: Cm(1), Width: Cm(4), Height: Cm(4)})
	n.RemoveFill()
	n.RemoveOutline()
	l := s.AddLine(Point{Cm(14), Cm(9)}, Point{Cm(2), Cm(7)})
	check(t, l.SetArrowheads(ArrowOval, ArrowTriangle))
	s.AddTextBox(Rect{X: Cm(1), Y: Cm(12), Width: Cm(10), Height: Cm(2)}, "Box")
	return pres
}

func TestShapesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Pptx: {"ppt/slides/slide1.xml": {
			`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Rectangle 1"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="360000" y="360000"/><a:ext cx="2880000" cy="1440000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="12700"><a:solidFill><a:schemeClr val="accent1"><a:shade val="50000"/></a:schemeClr></a:solidFill></a:ln></p:spPr>`,
			`<a:bodyPr wrap="square" rtlCol="0" anchor="ctr"><a:noAutofit/></a:bodyPr><a:lstStyle><a:lvl1pPr algn="ctr"><a:defRPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:defRPr></a:lvl1pPr></a:lstStyle><a:p><a:r><a:t>Rectangle</a:t></a:r></a:p>`,
			`name="Oval 2"/>`, `<a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="ED7D31"/></a:solidFill><a:ln w="38100"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln>`,
			`<a:pPr algn="l"/><a:r><a:t>Left</a:t></a:r>`,
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln><a:noFill/></a:ln></p:spPr>`,
			`<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="5" name="Straight Connector 4"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr><p:spPr><a:xfrm flipH="1" flipV="1"><a:off x="720000" y="2520000"/><a:ext cx="4320000" cy="720000"/></a:xfrm><a:prstGeom prst="line"><a:avLst/></a:prstGeom><a:ln w="9525"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:headEnd type="oval"/><a:tailEnd type="triangle"/></a:ln></p:spPr></p:cxnSp>`,
			`<p:cNvPr id="6" name="TextBox 5"/><p:cNvSpPr txBox="1"/>`, `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr><p:txBody><a:bodyPr wrap="square" rtlCol="0" anchor="t"><a:noAutofit/></a:bodyPr><a:lstStyle/>`,
		}},
		Odp: {
			"content.xml": {
				`<style:style style:name="gr1" style:family="graphic"><style:graphic-properties draw:stroke="solid" svg:stroke-color="#2F528F" svg:stroke-width="0.0353cm" draw:fill="solid" draw:fill-color="#4472C4" draw:auto-grow-height="false" draw:textarea-vertical-align="middle" fo:padding-top="0.127cm" fo:padding-bottom="0.127cm" fo:padding-left="0.254cm" fo:padding-right="0.254cm">` +
					odfLink("stroke", "accent1", "shade", "5000") + odfLink("fill", "accent1") + `</style:graphic-properties></style:style>`,
				`<style:graphic-properties draw:stroke="none" draw:fill="none" draw:auto-grow-height="false" draw:textarea-vertical-align="middle" fo:padding-top="0.127cm" fo:padding-bottom="0.127cm" fo:padding-left="0.254cm" fo:padding-right="0.254cm"/>`,
				`<style:graphic-properties draw:stroke="solid" svg:stroke-color="#4472C4" svg:stroke-width="0.0265cm" draw:marker-start="msArrowOvalEnd_20_5" draw:marker-start-width="0.2117cm" draw:marker-end="msArrowEnd_20_5" draw:marker-end-width="0.2117cm">` + odfLink("stroke", "accent1") + `</style:graphic-properties>`,
				`<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:text-align="center"/></style:style>`,
				`<style:style style:name="T1" style:family="text"><style:text-properties fo:color="#FFFFFF"/></style:style>`,
				`<draw:custom-shape draw:style-name="gr1" svg:x="1cm" svg:y="1cm" svg:width="8cm" svg:height="4cm"><text:p text:style-name="P1"><text:span text:style-name="T1">Rectangle</text:span></text:p>` +
					`<draw:enhanced-geometry svg:viewBox="0 0 21600 21600" draw:type="rectangle" draw:enhanced-path="M 0 0 L 21600 0 21600 21600 0 21600 Z N"/></draw:custom-shape>`,
				`<draw:custom-shape draw:style-name="gr2" svg:x="10cm" svg:y="1cm" svg:width="8cm" svg:height="4cm"><text:p text:style-name="P2"><text:span text:style-name="T1">Left</text:span></text:p>` +
					`<draw:enhanced-geometry svg:viewBox="0 0 21600 21600" draw:type="ellipse" draw:text-areas="3163 3163 18437 18437" draw:enhanced-path="U 10800 10800 10800 10800 0 360 Z N"/></draw:custom-shape>`,
				`<draw:line draw:style-name="gr4" svg:x1="14cm" svg:y1="9cm" svg:x2="2cm" svg:y2="7cm"/>`,
				`<draw:frame draw:style-name="gr5" svg:x="1cm" svg:y="12cm" svg:width="10cm" svg:height="2cm"><draw:text-box><text:p>Box</text:p></draw:text-box></draw:frame>`,
			},
			"styles.xml": {
				`<office:styles><draw:marker draw:name="msArrowEnd_20_5" draw:display-name="msArrowEnd 5" svg:viewBox="0 0 20 30" svg:d="M10 0L0 30 20 30Z"/><draw:marker draw:name="msArrowOvalEnd_20_5" draw:display-name="msArrowOvalEnd 5" svg:viewBox="0 0 20 20"`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := shapesPresentation(t, format).Write(&b); err != nil {
			t.Fatal(err)
		}
		got, _ := readZip(t, b.Bytes())
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
}
