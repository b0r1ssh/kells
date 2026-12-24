package kells

import (
	"bytes"
	"testing"
)

// testPath is a triangle and a curve closed, then an open line.
func testPath() Path {
	var p Path
	p.MoveTo(Point{X: 0, Y: Cm(2)})
	p.LineTo(Point{X: Cm(1), Y: 0})
	p.CurveTo(Point{X: Cm(2), Y: 0}, Point{X: Cm(3), Y: Cm(1)}, Point{X: Cm(3), Y: Cm(2)})
	p.Close()
	p.MoveTo(Point{X: Cm(1), Y: Cm(1)})
	p.LineTo(Point{X: Cm(2), Y: Cm(1)})
	return p
}

// samePath reports whether a and b are the same steps, within what ODF
// keeps of their points.
func samePath(a, b Path) bool {
	if len(a) != len(b) {
		return false
	}
	near := func(p, q Point) bool { return nearLength(p.X, q.X) && nearLength(p.Y, q.Y) }
	for i := range a {
		if a[i].Op != b[i].Op || !near(a[i].To, b[i].To) || !near(a[i].Control1, b[i].Control1) || !near(a[i].Control2, b[i].Control2) {
			return false
		}
	}
	return true
}

// TestFreeforms writes and reads freeform shapes, holding text, in the
// three families.
func TestFreeforms(t *testing.T) {
	t.Parallel()

	want := testPath()
	verify := func(format Format, shapes []*Shape) {
		t.Helper()
		if len(shapes) != 1 {
			t.Fatalf("%v: %d shapes", format, len(shapes))
		}
		sh := shapes[0]
		if sh.Kind() != Freeform || sh.Text() != "free" || !samePath(sh.Path(), want) {
			t.Errorf("%v: %v %q of path\n%v, want\n%v", format, sh.Kind(), sh.Text(), sh.Path(), want)
		}
		if c, ok := sh.FillColor(); !ok || c != RGB(0x44, 0x72, 0xC4) {
			t.Errorf("%v: fill %v %v", format, c, ok)
		}
	}
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		sh, err := pres.AddSlide().AddFreeform(Rect{X: Cm(1), Y: Cm(1)}, want)
		check(t, err)
		if f := sh.Frame(); f.Width != Cm(3) || f.Height != Cm(2) {
			t.Errorf("%v: a frame of no size took %+v", format, f)
		}
		sh.AddParagraph("free")
		verify(format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		sh, err := doc.AddParagraph("shapes").AddFreeform(Rect{Width: Cm(3), Height: Cm(2)}, want)
		check(t, err)
		sh.AddParagraph("free")
		verify(format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shapes")
		sh, err := sheet.AddFreeform("B2:D6", want)
		check(t, err)
		sh.AddParagraph("free")
		if !samePath(sh.Path(), want) {
			t.Errorf("%v: path on the cells %v", format, sh.Path())
		}
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		verify(format, read.Sheets()[0].Shapes())
		// Its points are from the top left corner of its cells, the path
		// stretched as they change their size.
		check(t, sheet.SetColumnWidth("B:D", 2*sh.Frame().Width/3))
		if got := sh.Path(); len(got) != len(want) || !nearLength(got[1].To.X, 2*want[1].To.X) {
			t.Errorf("%v: path on wider cells %v", format, got)
		}
	}
}

func TestFreeformErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	if _, err := s.AddFreeform(Rect{}, nil); err == nil {
		t.Error("a freeform of no path")
	}
	if _, err := s.AddFreeform(Rect{}, Path{{Op: PathOp(9)}}); err == nil {
		t.Error("a path of an unknown step")
	}
	var closed Path
	closed.Close()
	if _, err := s.AddFreeform(Rect{}, closed); err == nil {
		t.Error("a path of nothing but a close")
	}
	// A figure that does not start with MoveTo starts where the path is.
	var p Path
	p.LineTo(Point{X: Cm(1), Y: Cm(1)})
	p.Close()
	p.LineTo(Point{X: Cm(2), Y: 0})
	sh, err := s.AddFreeform(Rect{}, p)
	check(t, err)
	if got := sh.Path(); len(got) != 5 || got[0].Op != MoveTo || got[3].Op != MoveTo || got[3].To != (Point{}) {
		t.Errorf("path %+v", got)
	}
	var open Path
	open.MoveTo(Point{})
	open.LineTo(Point{X: Cm(1), Y: Cm(1)})
	line, err := s.AddFreeform(Rect{}, open)
	check(t, err)
	if _, filled := line.FillColor(); filled {
		t.Error("a path of no closed figure filled")
	}
	box := s.AddTextBox(Rect{}, "box")
	if err := box.SetPath(p); err == nil || box.Path() != nil {
		t.Error("a path for a text box")
	}
	star := s.AddShape(Star5, Rect{Width: Cm(2), Height: Cm(2)})
	check(t, star.SetAdjustments(10000))
	check(t, star.SetPath(testPath()))
	if star.Kind() != Freeform || star.Adjustments() != nil {
		t.Errorf("a star given a path: %v %v", star.Kind(), star.Adjustments())
	}
	if Freeform.String() != "freeform" {
		t.Errorf("%q", Freeform)
	}
}

// TestODFGeometries reads the drawn elements of ODF: a path, a polygon and
// a polyline in their view box, a regular star, a rectangle of rounded
// corners, a pie, a callout, and a custom shape of its own geometry,
// computed by its equations.
func TestODFGeometries(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Odp)
	pres.AddSlide().AddTextBox(Rect{Width: Cm(2), Height: Cm(1)}, "x")
	var b bytes.Buffer
	check(t, pres.Write(&b))
	parts, names := readZip(t, b.Bytes())
	at := `svg:x="1cm" svg:y="1cm" svg:width="4cm" svg:height="2cm"`
	edit(t, parts, "content.xml", "</draw:page>",
		`<draw:path `+at+` svg:viewBox="0 0 100 100" svg:d="M0 100 L50 0 L100 100 Z"/>`+
			`<draw:polygon `+at+` svg:viewBox="0 0 10 10" draw:points="0,0 10,0 5,10" svg:points="0,0 10,0 5,10"/>`+
			`<draw:polyline `+at+` svg:points="0,0 10,10 20,0"/>`+
			`<draw:regular-polygon `+at+` draw:corners="5" draw:concave="true" draw:sharpness="50%"/>`+
			`<draw:rect `+at+` draw:corner-radius="0.5cm"/>`+
			`<draw:ellipse `+at+` draw:kind="section" draw:start-angle="0" draw:end-angle="90"/>`+
			`<draw:caption `+at+` draw:caption-point-x="0cm" draw:caption-point-y="3cm"/>`+
			`<draw:custom-shape `+at+`><draw:enhanced-geometry svg:viewBox="0 0 21600 21600" draw:type="non-primitive" draw:modifiers="5400" `+
			`draw:enhanced-path="M ?f0 0 L 21600 0 21600 21600 0 21600 Z N">`+
			`<draw:equation draw:name="f0" draw:formula="$0 *2"/></draw:enhanced-geometry></draw:custom-shape>`+
			`</draw:page>`)
	src := rebuild(t, parts, names)
	read, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	shapes := read.Slides()[0].Shapes()[1:]
	if len(shapes) != 8 {
		t.Fatalf("%d shapes", len(shapes))
	}
	kinds := []ShapeKind{Freeform, Freeform, Freeform, Freeform, RoundRectangle, Pie, WedgeRectangleCallout, Freeform}
	for i, want := range kinds {
		if shapes[i].Kind() != want {
			t.Errorf("shape %d: %v, want %v", i, shapes[i].Kind(), want)
		}
	}
	if p := shapes[0].Path(); len(p) != 4 || p[1].To != (Point{X: Cm(2), Y: 0}) {
		t.Errorf("path %v", p)
	}
	if p := shapes[2].Path(); len(p) != 3 || p[2].To != (Point{X: Cm(4), Y: 0}) {
		t.Errorf("polyline %v", p)
	}
	if p := shapes[3].Path(); len(p) != 11 {
		t.Errorf("star of %d steps", len(p))
	}
	// Rounded corners of a quarter of the shorter side; the pie from the
	// right counterclockwise to the top, clockwise from the top to the
	// right in DrawingML.
	if adj := shapes[4].Adjustments(); adj[0] != 25000 {
		t.Errorf("corners %v", adj)
	}
	if adj := shapes[5].Adjustments(); adj[0] != 16200000 || adj[1] != 0 {
		t.Errorf("pie %v", adj)
	}
	if p := shapes[7].Path(); len(p) != 5 || !nearLength(p[0].To.X, Cm(2)) {
		t.Errorf("custom path %v", p)
	}
}
