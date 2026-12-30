package kells

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// allPresetKinds returns every kind of a preset geometry, Rectangle and
// Ellipse first.
func allPresetKinds() []ShapeKind {
	kinds := make([]ShapeKind, 0, 2+len(presets))
	kinds = append(kinds, Rectangle, Ellipse)
	for i := range presets {
		kinds = append(kinds, AccentBorderCallout1+ShapeKind(i))
	}
	return kinds
}

// presetAdjustments are adjust values TestDrawnShapes sets, other than
// the defaults.
var presetAdjustments = map[ShapeKind][]int{
	RoundRectangle: {30000},
	RightArrow:     {30000, 70000},
	Star5:          {30000},
	Arc:            {10800000, 5400000},
	Can:            {40000},
}

// TestDrawnShapes writes and reads a shape of each preset geometry, some
// adjusted, in the three families.
func TestDrawnShapes(t *testing.T) {
	t.Parallel()

	kinds := allPresetKinds()
	if len(kinds) != 176 {
		t.Fatalf("%d kinds of a preset geometry", len(kinds))
	}
	verify := func(format Format, got []*Shape) {
		t.Helper()
		if len(got) != len(kinds) {
			t.Fatalf("%v: %d shapes", format, len(got))
		}
		for i, sh := range got {
			if sh.Kind() != kinds[i] {
				t.Errorf("%v: %v read back as %v", format, kinds[i], sh.Kind())
				continue
			}
			want := presetAdjustments[kinds[i]]
			if adj := sh.Adjustments(); want != nil && !slices.Equal(adj[:len(want)], want) {
				t.Errorf("%v: %v adjusted %v, want %v", format, kinds[i], adj, want)
			}
		}
	}
	add := func(sh *Shape, kind ShapeKind) {
		t.Helper()
		addParagraph(t, sh, kind.String())
		check(t, sh.SetAdjustments(presetAdjustments[kind]...))
	}
	frame := func(i int) Rect {
		return Rect{X: Cm(float64(i%12) * 2), Y: Cm(float64(i/12) * 1.5), Width: Cm(1.8), Height: Cm(1.2)}
	}
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := pres.AddSlide()
		for i, k := range kinds {
			add(s.AddShape(k, frame(i)), k)
		}
		verify(format, rereadPresentation(t, pres).Slides()[0].Shapes())
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("shapes")
		for i, k := range kinds {
			sh, err := p.AddShape(k, frame(i))
			check(t, err)
			add(sh, k)
		}
		verify(format, reread(t, doc).Paragraphs()[0].Shapes())
	}
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sheet, _ := book.AddSheet("Shapes")
		for i, k := range kinds {
			sh, err := sheet.AddShape(k, cellRef(2*(i/12), 2*(i%12))+":"+cellRef(2*(i/12)+1, 2*(i%12)+1))
			check(t, err)
			add(sh, k)
		}
		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		verify(format, read.Sheets()[0].Shapes())
	}
}

func TestAdjustmentErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	arrow := s.AddShape(RightArrow, Rect{Width: Cm(4), Height: Cm(2)})
	if got := arrow.Adjustments(); !slices.Equal(got, []int{50000, 50000}) {
		t.Errorf("default adjust values %v", got)
	}
	check(t, arrow.SetAdjustments(20000))
	if got := arrow.Adjustments(); !slices.Equal(got, []int{20000, 50000}) {
		t.Errorf("adjust values %v", got)
	}
	check(t, arrow.SetAdjustments())
	if got := arrow.Adjustments(); !slices.Equal(got, []int{50000, 50000}) {
		t.Errorf("adjust values set back %v", got)
	}
	if err := arrow.SetAdjustments(1, 2, 3); err == nil {
		t.Error("three adjust values for a right arrow")
	}
	if err := s.AddShape(Rectangle, Rect{}).SetAdjustments(1); err == nil {
		t.Error("an adjust value for a rectangle")
	}
	box := s.AddTextBox(Rect{}, "box")
	if err := box.SetAdjustments(); err == nil || box.Adjustments() != nil {
		t.Error("adjust values for a text box")
	}
	if RightArrow.String() != "right arrow" || RoundRectangle.String() != "round rectangle" || FlowChartProcess.String() != "flow chart process" {
		t.Errorf("names %q %q %q", RightArrow, RoundRectangle, FlowChartProcess)
	}
}

// TestAdjustmentsWritten checks that a shape that sets one of its adjust
// values writes them all, as PowerPoint does: it takes a star5 without its
// hf and its vf for a damaged file.
func TestAdjustmentsWritten(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	check(t, s.AddShape(Star5, Rect{Width: Cm(4), Height: Cm(4)}).SetAdjustments(10000))
	s.AddShape(Heart, Rect{Width: Cm(4), Height: Cm(4)})
	var b bytes.Buffer
	check(t, pres.Write(&b))
	parts, _ := readZip(t, b.Bytes())
	slide := string(parts["ppt/slides/slide1.xml"])
	for _, want := range []string{
		`<a:prstGeom prst="star5"><a:avLst><a:gd name="adj" fmla="val 10000"/><a:gd name="hf" fmla="val 105146"/><a:gd name="vf" fmla="val 110557"/></a:avLst></a:prstGeom>`,
		`<a:prstGeom prst="heart"><a:avLst/></a:prstGeom>`,
	} {
		if !strings.Contains(slide, want) {
			t.Errorf("no %s in\n%s", want, slide)
		}
	}
}
