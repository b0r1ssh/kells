package kells

import (
	"bytes"
	"math"
	"testing"
)

// connectShapes adds to the shapes of a slide or a sheet, with add, two
// shapes side by side, A and B, and C under A, then with connect an elbow
// connector from A to B, a curved one from A to C, which leaves A down,
// and a straight line from B to C.
func connectShapes(t *testing.T, add func(kind ShapeKind, frame Rect, text string) *Shape, connect func(kind ShapeKind, from, to *Shape) (*Shape, error)) {
	t.Helper()
	a := add(Rectangle, Rect{X: Cm(1), Y: Cm(1), Width: Cm(3), Height: Cm(2)}, "A")
	b := add(Ellipse, Rect{X: Cm(9), Y: Cm(3), Width: Cm(3), Height: Cm(2)}, "B")
	c := add(Rectangle, Rect{X: Cm(1), Y: Cm(7), Width: Cm(3), Height: Cm(2)}, "C")
	for _, k := range []struct {
		kind     ShapeKind
		from, to *Shape
	}{{ElbowConnector, a, b}, {CurvedConnector, a, c}, {Line, b, c}} {
		_, err := connect(k.kind, k.from, k.to)
		check(t, err)
	}
}

// checkConnectors checks the connectors of connectShapes, read back when
// read: what they join, and where they run.
func checkConnectors(t *testing.T, format Format, shapes []*Shape, read bool) {
	t.Helper()
	if len(shapes) != 6 {
		t.Fatalf("%v: %d shapes", format, len(shapes))
	}
	for i, want := range []struct {
		kind       ShapeKind
		start, end string
		from, to   Point
		turned     bool
	}{
		{ElbowConnector, "A", "B", Point{X: Cm(4), Y: Cm(2)}, Point{X: Cm(9), Y: Cm(4)}, false},
		{CurvedConnector, "A", "C", Point{X: Cm(2.5), Y: Cm(3)}, Point{X: Cm(2.5), Y: Cm(7)}, true},
		// From the site of the ellipse at its lower left, which is the
		// nearest the right of C.
		{Line, "B", "C", Point{X: Cm(10.5 - 1.5*math.Sqrt2/2), Y: Cm(4 + math.Sqrt2/2)}, Point{X: Cm(4), Y: Cm(8)}, false},
	} {
		sh := shapes[3+i]
		start, end := sh.Connections()
		if sh.Kind() != want.kind || start == nil || end == nil || start.Text() != want.start || end.Text() != want.end {
			t.Errorf("%v: connector %d, %v, joins %v and %v", format, i, sh.Kind(), start, end)
			continue
		}
		// ODF draws a connector by its ends, unturned.
		if turned := sh.Rotation() != 0; turned != (want.turned && (!read || format != Odp && format != Ods)) {
			t.Errorf("%v: connector %d turned %v°", format, i, sh.Rotation())
		}
		from, to := ends(sh)
		if !nearPoint(from, want.from) || !nearPoint(to, want.to) {
			t.Errorf("%v: connector %d from %v to %v, want %v to %v", format, i, from, to, want.from, want.to)
		}
	}
}

func nearPoint(a, b Point) bool { return nearLength(a.X, b.X) && nearLength(a.Y, b.Y) }

// ends returns where the line sh starts and ends, turned as it is about
// the center of its frame.
func ends(sh *Shape) (from, to Point) {
	a, b := sh.Endpoints()
	f := sh.Frame()
	cx, cy := float64(f.X)+float64(f.Width)/2, float64(f.Y)+float64(f.Height)/2
	sin, cos := math.Sincos(sh.Rotation() * math.Pi / 180)
	turn := func(p Point) Point {
		dx, dy := float64(p.X)-cx, float64(p.Y)-cy
		return Point{X: Length(math.Round(cx + dx*cos - dy*sin)), Y: Length(math.Round(cy + dx*sin + dy*cos))}
	}
	return turn(a), turn(b)
}

// TestConnectors writes and reads connectors that join shapes.
func TestConnectors(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		connectShapes(t, func(kind ShapeKind, frame Rect, text string) *Shape {
			sh := s.AddShape(kind, frame)
			addParagraph(t, sh, text)
			return sh
		}, s.AddConnector)
		checkConnectors(t, format, s.Shapes(), false)
		checkConnectors(t, format, rereadPresentation(t, pres).Slides()[0].Shapes(), true)
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shapes")
		connectShapes(t, func(kind ShapeKind, frame Rect, text string) *Shape {
			sh, err := sheet.AddShape(kind, "A1")
			check(t, err)
			sh.SetFrame(frame)
			addParagraph(t, sh, text)
			return sh
		}, sheet.AddConnector)
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkConnectors(t, format, read.Sheets()[0].Shapes(), true)
	}
}

func TestConnectorErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	a := s.AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	b := s.AddShape(Rectangle, Rect{X: Cm(4), Width: Cm(2), Height: Cm(1)})
	line := s.AddLine(Point{}, Point{X: Cm(1), Y: Cm(1)})
	if _, err := s.AddConnector(Rectangle, a, b); err == nil {
		t.Error("a connector of a rectangle")
	}
	if _, err := s.AddConnector(Line, a, line); err == nil {
		t.Error("a connector to a line")
	}
	other := pres.AddSlide().AddShape(Rectangle, Rect{Width: Cm(1), Height: Cm(1)})
	if _, err := s.AddConnector(Line, a, other); err == nil {
		t.Error("a connector to a shape of another slide")
	}
	if err := a.SetConnections(b, nil); err == nil {
		t.Error("a rectangle joined shapes")
	}
	// An end left free stays where it is; the other joins the site
	// nearest it.
	check(t, line.SetConnections(nil, b))
	if start, end := line.Connections(); start != nil || end == nil || end.model != b.model {
		t.Errorf("joins %v and %v", start, end)
	}
	if from, _ := line.Endpoints(); from != (Point{}) {
		t.Errorf("the free end moved to %v", from)
	}
	// A shape removed leaves its connector free.
	check(t, s.RemoveShape(b))
	if _, end := line.Connections(); end != nil {
		t.Error("a connector joins a removed shape")
	}
	if ElbowConnector.String() != "elbow connector" || CurvedConnector.String() != "curved connector" {
		t.Errorf("%q %q", ElbowConnector, CurvedConnector)
	}
	// A slide duplicated joins its own shapes.
	c := s.AddShape(Rectangle, Rect{X: Cm(8), Width: Cm(1), Height: Cm(1)})
	_, err := s.AddConnector(Line, a, c)
	check(t, err)
	dup, err := pres.DuplicateSlide(1)
	check(t, err)
	shapes := dup.Shapes()
	start, _ := shapes[len(shapes)-1].Connections()
	if start == nil || start.model == a.model || start.model != shapes[0].model {
		t.Error("the duplicate joins the shapes of the slide it copies")
	}
}
