package kells

import (
	"bytes"
	"testing"
)

// TestDrawingPositions writes and reads where floating drawings of a
// document are placed, across and down, and the wraps along their outline.
func TestDrawingPositions(t *testing.T) {
	t.Parallel()

	positions := [][2]Position{
		{{FromPage, PositionCenter}, {FromPage, PositionStart}},
		{{FromMargin, PositionEnd}, {FromMargin, PositionEnd}},
		{{FromCharacter, AtOffset}, {FromCharacter, AtOffset}},
		{{FromStartMargin, PositionCenter}, {FromText, AtOffset}},
		{{FromEndMargin, AtOffset}, {FromEndMargin, PositionCenter}},
		{{FromText, PositionInside}, {FromPage, PositionEnd}},
	}
	wraps := []Wrap{WrapSquare, WrapTight, WrapThrough, WrapTopBottom, WrapInFront, WrapBehind}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("drawings")
		for i, pos := range positions {
			sh, err := p.AddShape(Rectangle, Rect{X: Cm(float64(i)), Y: Cm(1), Width: Cm(2), Height: Cm(1)})
			check(t, err)
			check(t, sh.SetPosition(pos[0], pos[1]))
			check(t, sh.SetWrap(wraps[i]))
		}
		page, err := p.AddPicture(Rect{X: Cm(2), Y: Cm(3), Width: Cm(2), Height: Cm(1)}, testPNG(t, 2, 1))
		check(t, err)
		check(t, page.SetWrap(WrapTight))
		check(t, page.SetAnchor(AnchorPage))

		var b bytes.Buffer
		check(t, doc.Write(&b))
		read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		got := read.Paragraphs()[0].Shapes()
		if len(got) != len(positions)+1 {
			t.Fatalf("%v: %d drawings", format, len(got))
		}
		for i, pos := range positions {
			across, down := got[i].Position()
			want := pos
			if format == Odt && want[1].Align == PositionInside {
				want[1].Align = PositionStart // ODF has no inside from top to bottom
			}
			if across != want[0] || down != want[1] || got[i].Wrap() != wraps[i] {
				t.Errorf("%v: drawing %d placed %+v %+v, %v; want %+v %+v, %v", format, i, across, down, got[i].Wrap(), want[0], want[1], wraps[i])
			}
			if f := got[i].Frame(); pos[0].Align == AtOffset && !nearLength(f.X, Cm(float64(i))) || pos[1].Align == AtOffset && !nearLength(f.Y, Cm(1)) {
				t.Errorf("%v: drawing %d at %+v", format, i, f)
			}
		}
		if pic := got[len(positions)]; pic.Anchor() != AnchorPage || pic.Wrap() != WrapTight || !nearLength(pic.Frame().X, Cm(2)) {
			t.Errorf("%v: picture on the page %v, %v, at %v", format, pic.Anchor(), pic.Wrap(), pic.Frame())
		}
	}
}

func TestPositionErrors(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	sh := pres.AddSlide().AddShape(Rectangle, Rect{})
	if err := sh.SetPosition(Position{}, Position{}); err == nil {
		t.Error("a position for the shape of a slide")
	}
	doc, _ := NewDocument(Docx)
	d, err := doc.AddParagraph("").AddShape(Rectangle, Rect{})
	check(t, err)
	if err := d.SetPosition(Position{From: PositionFrom(9)}, Position{}); err == nil {
		t.Error("an unknown position")
	}
	if err := d.SetPosition(Position{}, Position{Align: PositionAlignment(9)}); err == nil {
		t.Error("an unknown alignment")
	}
	if err := d.SetWrap(Wrap(9)); err == nil || WrapThrough.String() != "WrapThrough" {
		t.Error("an unknown wrap set, or WrapThrough misnamed")
	}
}
