package kells

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

// near tells whether two lengths are within a hundredth of a millimetre,
// what ODF keeps of them.
func nearLength(a, b Length) bool { return a-b < 360 && b-a < 360 }

func nearFrame(a, b Rect) bool {
	return nearLength(a.X, b.X) && nearLength(a.Y, b.Y) && nearLength(a.Width, b.Width) && nearLength(a.Height, b.Height)
}

// TestSlideGroups writes and reads a turned shape, a group of a group, and
// shapes stacked again.
func TestSlideGroups(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		turned := s.AddShape(Rectangle, Rect{X: Cm(1), Y: Cm(1), Width: Cm(4), Height: Cm(2)})
		addParagraph(t, turned, "turned")
		check(t, turned.SetRotation(30))
		oval := s.AddShape(Ellipse, Rect{X: Cm(8), Y: Cm(2), Width: Cm(2), Height: Cm(2)})
		line := s.AddLine(Point{X: Cm(12), Y: Cm(4)}, Point{X: Cm(10), Y: Cm(2)})
		pic, err := s.AddPicture(Rect{X: Cm(8), Y: Cm(6), Width: Cm(2), Height: Cm(1)}, testPNG(t, 20, 10))
		check(t, err)
		inner, err := s.GroupShapes(line, oval)
		check(t, err)
		outer, err := s.GroupShapes(pic, inner)
		check(t, err)
		outer.SetAltText("both")
		front := s.AddTextBox(Rect{X: Cm(1), Y: Cm(8), Width: Cm(3), Height: Cm(1)}, "front")
		front.SendToBack()
		turned.BringToFront()

		if f := outer.Frame(); f != (Rect{X: Cm(8), Y: Cm(2), Width: Cm(4), Height: Cm(5)}) {
			t.Errorf("%v: group over %+v", format, f)
		}
		var b bytes.Buffer
		check(t, pres.Write(&b))
		read, err := ReadPresentation(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		got := read.Slides()[0].Shapes()
		if len(got) != 3 || got[0].Text() != "front" || got[1].Kind() != Group || got[2].Text() != "turned" {
			t.Fatalf("%v: %d shapes, %v %v", format, len(got), got[0].Kind(), got[len(got)-1].Kind())
		}
		if r := got[2].Rotation(); math.Abs(r-30) > 0.01 || !nearFrame(got[2].Frame(), turned.Frame()) {
			t.Errorf("%v: turned %v° over %+v, want 30° over %+v", format, r, got[2].Frame(), turned.Frame())
		}
		g := got[1]
		if !nearFrame(g.Frame(), outer.Frame()) || g.AltText() != "both" && format == Pptx {
			t.Errorf("%v: group over %+v, %q", format, g.Frame(), g.AltText())
		}
		members := g.Shapes()
		// In their order on the slide: the nested group behind the picture.
		if len(members) != 2 || members[0].Kind() != Group || members[1].Kind() != Picture {
			t.Fatalf("%v: %d shapes in the group", format, len(members))
		}
		if f := members[1].Frame(); !nearFrame(f, Rect{Y: Cm(4), Width: Cm(2), Height: Cm(1)}) {
			t.Errorf("%v: picture at %+v in the group", format, f)
		}
		nested := members[0].Shapes()
		if len(nested) != 2 || nested[0].Kind() != Ellipse || nested[1].Kind() != Line {
			t.Fatalf("%v: %d shapes in the nested group", format, len(nested))
		}
		start, end := nested[1].Endpoints()
		nf := members[0].Frame()
		if !nearLength(start.X+nf.X, Cm(4)) || !nearLength(start.Y+nf.Y, Cm(2)) || !nearLength(end.X+nf.X, Cm(2)) || !nearLength(end.Y+nf.Y, 0) {
			t.Errorf("%v: line from %v to %v in a group at %v", format, start, end, nf)
		}
	}
}

func TestShapeRotation(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	sh := pres.AddSlide().AddShape(Rectangle, Rect{Width: Cm(2), Height: Cm(1)})
	for _, c := range []struct{ set, want float64 }{{30, 30}, {-90, 270}, {720.5, 0.5}, {360, 0}, {45, 45}} {
		check(t, sh.SetRotation(c.set))
		if got := sh.Rotation(); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("SetRotation(%v): %v, want %v", c.set, got, c.want)
		}
	}
	for _, angle := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if err := sh.SetRotation(angle); err == nil || sh.Rotation() != 45 {
			t.Errorf("SetRotation(%v): %v, turned %v", angle, err, sh.Rotation())
		}
	}
}

func TestGroupErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	a := s.AddShape(Rectangle, Rect{Width: Cm(1), Height: Cm(1)})
	other := pres.AddSlide().AddShape(Rectangle, Rect{})
	if _, err := s.GroupShapes(a); err == nil {
		t.Error("a group of one shape")
	}
	if _, err := s.GroupShapes(a, other); err == nil {
		t.Error("a group of the shape of another slide")
	}
	if _, err := a.Ungroup(); err == nil {
		t.Error("a rectangle ungrouped")
	}
	b := s.AddShape(Ellipse, Rect{X: Cm(2), Width: Cm(1), Height: Cm(1)})
	g, err := s.GroupShapes(a, b, a)
	check(t, err)
	if _, err := s.GroupShapes(g.Shapes()[0], g); err == nil {
		t.Error("a shape of a group grouped with its group")
	}
	shapes, err := g.Ungroup()
	check(t, err)
	if len(shapes) != 2 || shapes[1].Frame().X != Cm(2) || len(s.Shapes()) != 2 {
		t.Errorf("ungrouped into %d shapes, %d on the slide", len(shapes), len(s.Shapes()))
	}
	if _, err := g.Ungroup(); err == nil {
		t.Error("a group ungrouped twice")
	}
}

// TestDocumentGroups writes and reads a group of floating drawings, a
// group in it, a turned picture, and drawings stacked again.
func TestDocumentGroups(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("drawings")
		rect, err := p.AddShape(Rectangle, Rect{X: Cm(1), Y: Cm(1), Width: Cm(3), Height: Cm(2)})
		check(t, err)
		addParagraph(t, rect, "in the group")
		oval, err := p.AddShape(Ellipse, Rect{X: Cm(5), Y: Cm(1), Width: Cm(2), Height: Cm(2)})
		check(t, err)
		line, err := p.AddLine(Point{X: Cm(5), Y: Cm(4)}, Point{X: Cm(8), Y: Cm(3)})
		check(t, err)
		pic, err := p.AddPicture(Rect{X: Cm(10), Y: Cm(1), Width: Cm(2), Height: Cm(1)}, testPNG(t, 20, 10))
		check(t, err)
		check(t, pic.SetWrap(WrapInFront))
		check(t, pic.SetRotation(45))
		inner, err := p.GroupShapes(oval, line)
		check(t, err)
		g, err := p.GroupShapes(rect, inner)
		check(t, err)
		g.SetAltText("group")
		box, err := doc.AddParagraph("").AddTextBox(Rect{X: Cm(2), Y: Cm(5), Width: Cm(3), Height: Cm(1)}, "box")
		check(t, err)
		box.SendToBack()
		pic.SendBackward()

		var b bytes.Buffer
		check(t, doc.Write(&b))
		read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		stack := read.FloatingShapes()
		if len(stack) != 3 || stack[0].Text() != "box" || stack[1].Kind() != Picture || stack[2].Kind() != Group {
			t.Fatalf("%v: %d floating drawings", format, len(stack))
		}
		if r := stack[1].Rotation(); math.Abs(r-45) > 0.01 || !nearFrame(stack[1].Frame(), pic.Frame()) {
			t.Errorf("%v: picture turned %v° over %+v", format, r, stack[1].Frame())
		}
		rg := stack[2]
		if !nearFrame(rg.Frame(), Rect{X: Cm(1), Y: Cm(1), Width: Cm(7), Height: Cm(3)}) || rg.Wrap() != WrapInFront || rg.AltText() != "group" {
			t.Errorf("%v: group over %+v, %v, %q", format, rg.Frame(), rg.Wrap(), rg.AltText())
		}
		members := rg.Shapes()
		if len(members) != 2 || members[0].Text() != "in the group" || members[1].Kind() != Group {
			t.Fatalf("%v: %d shapes in the group", format, len(members))
		}
		if f := members[0].Frame(); !nearFrame(f, Rect{Width: Cm(3), Height: Cm(2)}) {
			t.Errorf("%v: rectangle at %+v in the group", format, f)
		}
		nested := members[1].Shapes()
		if len(nested) != 2 || nested[0].Kind() != Ellipse || nested[1].Kind() != Line {
			t.Fatalf("%v: %d shapes in the nested group", format, len(nested))
		}
		nf := members[1].Frame()
		start, end := nested[1].Endpoints()
		if !nearFrame(nf, Rect{X: Cm(4), Width: Cm(3), Height: Cm(3)}) || !nearLength(start.Y+nf.Y, Cm(3)) || !nearLength(end.X+nf.X, Cm(7)) {
			t.Errorf("%v: nested group at %+v, line from %v to %v", format, nf, start, end)
		}
		if err := members[0].SetWrap(WrapSquare); err == nil {
			t.Errorf("%v: a wrap for the shape of a group", format)
		}
		shapes, err := rg.Ungroup()
		check(t, err)
		if len(shapes) != 2 || len(read.Paragraphs()[0].Shapes()) != 3 || !nearFrame(shapes[0].Frame(), Rect{X: Cm(1), Y: Cm(1), Width: Cm(3), Height: Cm(2)}) {
			t.Errorf("%v: ungrouped into %d, the paragraph holds %d", format, len(shapes), len(read.Paragraphs()[0].Shapes()))
		}
	}
}

// TestGroupsBetweenRuns groups and ungroups drawings before a run taken
// before, which stays its text; the runs of the drawings are of the
// paragraph no longer.
func TestGroupsBetweenRuns(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("")
	shapes := make([]*Shape, 3)
	for i := range shapes {
		sh, err := p.AddShape(Rectangle, Rect{X: Cm(3 * float64(i)), Width: Cm(2), Height: Cm(2)})
		check(t, err)
		shapes[i] = sh
	}
	drawings, text := p.Runs(), p.AddText("text")
	g, err := p.GroupShapes(shapes...)
	check(t, err)
	text.SetText("after a group")
	if len(p.Runs()) != 2 || p.Text() != "after a group" {
		t.Errorf("grouped: %d runs of the text %q", len(p.Runs()), p.Text())
	}
	_, err = g.Ungroup()
	check(t, err)
	text.SetText("after shapes")
	if len(p.Runs()) != 4 || p.Text() != "after shapes" || len(p.Shapes()) != 3 {
		t.Errorf("ungrouped: %d runs of the text %q", len(p.Runs()), p.Text())
	}
	for i, r := range drawings {
		if err := p.RemoveRun(r); err == nil {
			t.Errorf("run %d of a drawing grouped then ungrouped is still of the paragraph", i)
		}
	}
}

// TestSheetGroups writes and reads a group of drawings of a sheet, a group
// in it, and a turned picture.
func TestSheetGroups(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sh, _ := book.AddSheet("Groups")
		rect, err := sh.AddShape(Rectangle, "C3:D5")
		check(t, err)
		addParagraph(t, rect, "rectangle")
		oval, err := sh.AddShape(Ellipse, "F3:G5")
		check(t, err)
		line, err := sh.AddLine("H10", "C8")
		check(t, err)
		inner, err := sh.GroupShapes(oval, line)
		check(t, err)
		g, err := sh.GroupShapes(rect, inner)
		check(t, err)
		if from, to := g.Cells(); from != "C3" || to != "H10" {
			t.Errorf("%v: group over %s-%s", format, from, to)
		}
		pic, err := sh.AddPicture("J3", testPNG(t, 120, 60))
		check(t, err)
		check(t, pic.SetRotation(30))
		pic.SendToBack()

		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		got := read.Sheets()[0].Shapes()
		if len(got) != 2 || got[0].Kind() != Picture || got[1].Kind() != Group {
			t.Fatalf("%v: %d drawings", format, len(got))
		}
		if r := got[0].Rotation(); math.Abs(r-30) > 0.01 {
			t.Errorf("%v: picture turned %v°", format, r)
		}
		if from, to := got[1].Cells(); from != "C3" || to != "H10" {
			t.Errorf("%v: group read over %s-%s", format, from, to)
		}
		members := got[1].Shapes()
		if len(members) != 2 || members[0].Text() != "rectangle" || members[1].Kind() != Group || len(members[1].Shapes()) != 2 {
			t.Fatalf("%v: %d shapes in the group", format, len(members))
		}
		col, row := Length(64*9525), Length(15*12700)
		// The oval of F3:G5 and the line from C8 to H10: the nested group
		// spans C3 to H10 too.
		if f := members[1].Frame(); !nearFrame(f, Rect{Width: 5 * col, Height: 7 * row}) {
			t.Errorf("%v: nested group at %+v", format, f)
		}
		if from, _ := members[0].Cells(); from != "" {
			t.Errorf("%v: cells %q for the shape of a group", format, from)
		}
		if err := members[0].SetCells("A1"); err == nil {
			t.Errorf("%v: cells set for the shape of a group", format)
		}
		shapes, err := got[1].Ungroup()
		check(t, err)
		if from, to := shapes[0].Cells(); len(shapes) != 2 || from != "C3" || to != "E6" {
			t.Errorf("%v: ungrouped rectangle over %s-%s", format, from, to)
		}
	}
}

// TestGroupSizes sizes a group of two shapes side by side, which it sizes with
// it in every format, before and after it is saved.
func TestGroupSizes(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt, Pptx, Odp, Xlsx, Ods} {
		var f File
		var shapes [2]*Shape
		var group func(shapes ...*Shape) (*Shape, error)
		var drawings func(f File) []*Shape
		at := func(i int) Rect { return Rect{X: Cm(1 + 2*float64(i)), Y: Cm(1), Width: Cm(2), Height: Cm(1)} }
		switch format {
		case Docx, Odt:
			doc, _ := NewDocument(format)
			p := doc.AddParagraph("")
			for i := range shapes {
				sh, err := p.AddShape(Rectangle, at(i))
				check(t, err)
				shapes[i] = sh
			}
			f, group, drawings = doc, p.GroupShapes, func(f File) []*Shape { return f.(*Document).FloatingShapes() }
		case Pptx, Odp:
			pres, _ := NewPresentation(format)
			s := pres.AddSlide()
			for i := range shapes {
				shapes[i] = s.AddShape(Rectangle, at(i))
			}
			f, group, drawings = pres, s.GroupShapes, func(f File) []*Shape { return f.(*Presentation).Slides()[0].Shapes() }
		default:
			book, _ := NewWorkbook(format)
			s, err := book.AddSheet("A")
			check(t, err)
			for i := range shapes {
				sh, err := s.AddShape(Rectangle, "A1")
				check(t, err)
				sh.SetFrame(at(i))
				shapes[i] = sh
			}
			f, group, drawings = book, s.GroupShapes, func(f File) []*Shape { return f.(*Workbook).Sheets()[0].Shapes() }
		}
		g, err := group(shapes[0], shapes[1])
		check(t, err)
		frame := Rect{X: Cm(2), Y: Cm(3), Width: Cm(8), Height: Cm(3)}
		g.SetFrame(frame)
		path := filepath.Join(t.TempDir(), "a."+format.String())
		check(t, f.Save(path))
		read, err := Open(path)
		check(t, err)
		for when, drawn := range map[string][]*Shape{"set": {g}, "read": drawings(read)} {
			if len(drawn) != 1 || len(drawn[0].Shapes()) != 2 {
				t.Fatalf("%v, %s: %d drawings", format, when, len(drawn))
			}
			in := drawn[0].Shapes()
			if !nearFrame(drawn[0].Frame(), frame) || !nearFrame(in[0].Frame(), Rect{Width: Cm(4), Height: Cm(3)}) || !nearFrame(in[1].Frame(), Rect{X: Cm(4), Width: Cm(4), Height: Cm(3)}) {
				t.Errorf("%v, %s: a group over %+v of shapes over %+v and %+v", format, when, drawn[0].Frame(), in[0].Frame(), in[1].Frame())
			}
		}
	}
}

// TestGroupsOverCells changes the cells a group lies over, and their widths,
// which size it and its shapes with it.
func TestGroupsOverCells(t *testing.T) {
	t.Parallel()

	const column, row = Length(64 * 9525), Length(20 * 9525)
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		s, err := book.AddSheet("A")
		check(t, err)
		left, err := s.AddShape(Rectangle, "B2")
		check(t, err)
		right, err := s.AddShape(Rectangle, "C2")
		check(t, err)
		g, err := s.GroupShapes(left, right)
		check(t, err)
		check(t, s.SetColumnWidth("B", 3*column)) // of 4 columns now
		var b bytes.Buffer
		check(t, book.Write(&b))
		for when, g := range map[string]*Shape{"set": g, "read": openBook(t, b.Bytes()).Sheets()[0].Shapes()[0]} {
			in := g.Shapes()
			if len(in) != 2 || !nearFrame(in[0].Frame(), Rect{Width: 2 * column, Height: row}) || !nearFrame(in[1].Frame(), Rect{X: 2 * column, Width: 2 * column, Height: row}) {
				t.Errorf("%v, %s: a group over %+v of shapes over %+v and %+v", format, when, g.Frame(), in[0].Frame(), in[1].Frame())
			}
		}
		// Over A1:D4, 6 columns wide: ungrouped, its shapes are 3 wide each.
		check(t, g.SetCells("A1:D4"))
		shapes, err := g.Ungroup()
		check(t, err)
		if !nearFrame(shapes[0].Frame(), Rect{Width: 3 * column, Height: 4 * row}) || !nearFrame(shapes[1].Frame(), Rect{X: 3 * column, Width: 3 * column, Height: 4 * row}) {
			t.Errorf("%v: ungrouped over %+v and %+v", format, shapes[0].Frame(), shapes[1].Frame())
		}
		if from, to := shapes[1].Cells(); from != "B1" || to != "D4" && to != "E5" {
			t.Errorf("%v: the second shape is over %s to %s", format, from, to)
		}
	}
}

// flips are how the shapes of flipShapes are mirrored.
var flips = [][2]bool{{true, false}, {false, true}, {true, true}, {false, true}}

// flipShapes adds, with add, the shapes TestFlips writes: a picture
// mirrored across, a rectangle mirrored down, an ellipse both ways, a
// picture mirrored down, and, with group, two rectangles grouped then
// mirrored across, which swap sides.
func flipShapes(t *testing.T, add func(kind ShapeKind, i int) (*Shape, error), group func(shapes ...*Shape) (*Shape, error)) {
	t.Helper()
	for i, f := range flips {
		sh, err := add([]ShapeKind{Picture, Rectangle, Ellipse, Picture}[i], i)
		check(t, err)
		check(t, sh.SetFlipped(f[0], f[1]))
	}
	left, err := add(Rectangle, 4)
	check(t, err)
	right, err := add(Rectangle, 6)
	check(t, err)
	addParagraph(t, left, "left")
	g, err := group(left, right)
	check(t, err)
	check(t, g.SetFlipped(true, false))
	if h, v := g.Flipped(); h || v {
		t.Errorf("a group mirrored itself: %v %v", h, v)
	}
}

// checkFlips checks the shapes of flipShapes read back.
func checkFlips(t *testing.T, format Format, got []*Shape) {
	t.Helper()
	if len(got) != 5 {
		t.Fatalf("%v: %d shapes", format, len(got))
	}
	for i, want := range flips {
		if h, v := got[i].Flipped(); h != want[0] || v != want[1] || got[i].Rotation() != 0 {
			t.Errorf("%v: %v mirrored %v %v, turned %v°, want %v", format, got[i].Kind(), h, v, got[i].Rotation(), want)
		}
	}
	members := got[4].Shapes()
	if len(members) != 2 || members[0].Text() != "left" {
		t.Fatalf("%v: %d shapes in the group", format, len(members))
	}
	if h, _ := members[0].Flipped(); !h || members[0].Frame().X <= members[1].Frame().X {
		t.Errorf("%v: the group did not mirror its shapes: %v at %v, the other at %v", format, h, members[0].Frame().X, members[1].Frame().X)
	}
}

// TestFlips writes and reads shapes mirrored, in the three families.
func TestFlips(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		flipShapes(t, func(kind ShapeKind, i int) (*Shape, error) {
			frame := Rect{X: Cm(float64(3 * i)), Width: Cm(2), Height: Cm(1)}
			if kind == Picture {
				return s.AddPicture(frame, testPNG(t, 20, 10))
			}
			return s.AddShape(kind, frame), nil
		}, s.GroupShapes)
		checkFlips(t, format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("shapes")
		flipShapes(t, func(kind ShapeKind, i int) (*Shape, error) {
			frame := Rect{X: Cm(float64(3 * i)), Width: Cm(2), Height: Cm(1)}
			if kind == Picture {
				return p.AddPicture(frame, testPNG(t, 20, 10))
			}
			return p.AddShape(kind, frame)
		}, p.GroupShapes)
		checkFlips(t, format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shapes")
		flipShapes(t, func(kind ShapeKind, i int) (*Shape, error) {
			if kind == Picture {
				return sheet.AddPicture(cellRef(1, 3*i), testPNG(t, 20, 10))
			}
			return sheet.AddShape(kind, cellRef(1, 3*i)+":"+cellRef(2, 3*i+1))
		}, sheet.GroupShapes)
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		checkFlips(t, format, read.Sheets()[0].Shapes())
	}
}
