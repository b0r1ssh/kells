package kells

import (
	"bytes"
	"slices"
	"testing"
)

// TestVMLShapes reads the shapes of VML that older Word writes: a floating
// rectangle of a text box centered on the page, an ellipse in the line of
// the text, an arrow, a text box behind the text, and a group.
func TestVMLShapes(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	doc.AddParagraph("x")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "word/document.xml", "<w:document ", `<w:document xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" `+
		`xmlns:w10="urn:schemas-microsoft-com:office:word" `)
	pict := func(s string) string { return `<w:r><w:pict>` + s + `</w:pict></w:r>` }
	edit(t, parts, "word/document.xml", "<w:t>x</w:t></w:r>", `<w:t>x</w:t></w:r>`+
		pict(`<v:rect style="position:absolute;margin-left:36pt;margin-top:18pt;width:72pt;height:36pt;z-index:2;`+
			`mso-position-horizontal:center;mso-position-horizontal-relative:page;v-text-anchor:bottom" fillcolor="#FF0000" strokecolor="blue" strokeweight="2pt" alt="red">`+
			`<v:textbox inset="0,0,0,0"><w:txbxContent><w:p><w:r><w:t>vml text</w:t></w:r></w:p></w:txbxContent></v:textbox><w10:wrap type="square"/></v:rect>`)+
		pict(`<v:oval style="width:20pt;height:10pt" filled="f"/>`)+
		pict(`<v:line from="10pt,20pt" to="82pt,56pt" style="position:absolute;z-index:3"><v:stroke endarrow="block" endarrowwidth="wide" endarrowlength="short" dashstyle="longdashdot" joinstyle="bevel" endcap="round"/></v:line>`)+
		pict(`<v:shape type="#_x0000_t202" style="position:absolute;margin-left:0;margin-top:72pt;width:100pt;height:20pt;z-index:-1" stroked="f">`+
			`<v:textbox><w:txbxContent><w:p><w:r><w:t>behind</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape>`)+
		pict(`<v:group style="position:absolute;margin-left:0;margin-top:100pt;width:100pt;height:50pt;z-index:4" coordsize="1000,500" coordorigin="0,0">`+
			`<v:rect style="position:absolute;left:0;top:0;width:500;height:500"/><v:oval style="position:absolute;left:500;top:0;width:500;height:250"/></v:group>`)+
		pict(`<v:shape type="#_x0000_t13" adj="10800,5400" style="width:64pt;height:40pt"/>`)+
		pict(`<v:shapetype id="_x0000_t5" o:spt="5"/><v:shape o:spt="5" adj="0" style="width:40pt;height:40pt"/>`)+
		pict(`<v:roundrect arcsize="25%" style="width:40pt;height:20pt"/>`)+
		pict(`<v:roundrect arcsize="16384f" style="width:40pt;height:20pt"/>`)+
		pict(`<v:polyline points="0,0 20pt,10pt 40pt,0" filled="f"/>`)+
		pict(`<v:curve from="0,0" control1="10pt,20pt" control2="30pt,20pt" to="40pt,0"/>`)+
		pict(`<v:arc startangle="90" endangle="180" style="width:40pt;height:40pt"/>`)+
		pict(`<v:shape type="#_x0000_t100" coordsize="100,100" path="m0,0l100,0r-50,100xe" style="width:40pt;height:40pt"/>`))
	src := rebuild(t, parts, names)

	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	shapes := read.Paragraphs()[0].Shapes()
	if len(shapes) != 13 {
		t.Fatalf("%d shapes", len(shapes))
	}
	rect := shapes[0]
	across, _ := rect.Position()
	fill, _ := rect.FillColor()
	line, width, _ := rect.Outline()
	v, _ := rect.VerticalAlignment()
	l, _, _, _, set := rect.TextInsets()
	if rect.Kind() != Rectangle || rect.Text() != "vml text" || rect.Wrap() != WrapSquare || across != (Position{FromPage, PositionCenter}) ||
		fill != RGB(255, 0, 0) || line != RGB(0, 0, 255) || width != Pt(2) || v != AlignBottom || !set || l != 0 || rect.AltText() != "red" ||
		!nearFrame(rect.Frame(), Rect{X: Pt(36), Y: Pt(18), Width: Pt(72), Height: Pt(36)}) {
		t.Errorf("rectangle %v %q %v %+v, fill %v, outline %v %v, %v, insets %v %v, %q, %+v", rect.Kind(), rect.Text(), rect.Wrap(), across, fill, line, width, v, l, set, rect.AltText(), rect.Frame())
	}
	if oval := shapes[1]; oval.Kind() != Ellipse || oval.Wrap() != WrapInline || !nearLength(oval.Frame().Width, Pt(20)) {
		t.Errorf("ellipse %v %v %+v", oval.Kind(), oval.Wrap(), oval.Frame())
	}
	arrow := shapes[2]
	start, end := arrow.Endpoints()
	if _, head := arrow.Arrowheads(); arrow.Kind() != Line || head != ArrowTriangle || !nearLength(start.X, Pt(10)) || !nearLength(end.Y, Pt(56)) {
		t.Errorf("arrow %v %v from %v to %v", arrow.Kind(), head, start, end)
	}
	join, _ := arrow.LineJoin()
	lineCap, _ := arrow.LineCap()
	if _, size := arrow.ArrowheadSizes(); arrow.LineDash() != LongDashDotLine || join != BevelJoin || lineCap != RoundCap || size != (ArrowheadSize{Width: LargeArrow, Length: SmallArrow}) {
		t.Errorf("arrow of %v, %v, %v, %+v", arrow.LineDash(), join, lineCap, size)
	}
	if box := shapes[3]; box.Kind() != TextBox || box.Wrap() != WrapBehind || box.Text() != "behind" {
		t.Errorf("text box %v %v %q", box.Kind(), box.Wrap(), box.Text())
	}
	g := shapes[4]
	if g.Kind() != Group || len(g.Shapes()) != 2 || !nearFrame(g.Shapes()[1].Frame(), Rect{X: Pt(50), Width: Pt(50), Height: Pt(25)}) {
		t.Errorf("group %v of %d shapes", g.Kind(), len(g.Shapes()))
	}
	// Shapes of the types of the binary formats, with their adjust values:
	// a right arrow whose head starts halfway, on a frame 1.6 times wider
	// than high, a triangle of its top at the left, rounded rectangles of
	// corners a quarter of their height.
	for i, want := range []struct {
		kind ShapeKind
		adj  []int
	}{{RightArrow, []int{50000, 80000}}, {Triangle, []int{0}}, {RoundRectangle, []int{25000}}, {RoundRectangle, []int{25000}}} {
		if sh := shapes[5+i]; sh.Kind() != want.kind || !slices.Equal(sh.Adjustments(), want.adj) {
			t.Errorf("shape %d: %v adjusted %v, want %v %v", 5+i, sh.Kind(), sh.Adjustments(), want.kind, want.adj)
		}
	}
	// A polyline and a curve framed by their points, an arc from the right
	// to the bottom, and a triangle drawn by its path.
	poly, curve, arc, free := shapes[9], shapes[10], shapes[11], shapes[12]
	if p := poly.Path(); poly.Kind() != Freeform || len(p) != 3 || !nearFrame(poly.Frame(), Rect{Width: Pt(40), Height: Pt(10)}) || p[1].To != (Point{X: Pt(20), Y: Pt(10)}) {
		t.Errorf("polyline %v %+v of path %v", poly.Kind(), poly.Frame(), p)
	}
	if p := curve.Path(); curve.Kind() != Freeform || len(p) != 2 || p[1].Op != CurveTo || !nearFrame(curve.Frame(), Rect{Width: Pt(40), Height: Pt(20)}) {
		t.Errorf("curve %v %+v of path %v", curve.Kind(), curve.Frame(), p)
	}
	if arc.Kind() != Arc || !slices.Equal(arc.Adjustments(), []int{0, 5400000}) {
		t.Errorf("arc %v %v", arc.Kind(), arc.Adjustments())
	}
	if p := free.Path(); free.Kind() != Freeform || len(p) != 4 || !nearLength(p[2].To.X, Pt(20)) || !nearLength(p[2].To.Y, Pt(40)) {
		t.Errorf("freeform %v of path %v", free.Kind(), p)
	}
}
