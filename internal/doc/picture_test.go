package doc

import (
	"bytes"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadShapes reads the drawings of testdata/shapes.doc, where
// LibreOffice writes the text of a shape in a text box of its own on it.
func TestReadShapes(t *testing.T) {
	t.Parallel()

	d := readTestdata(t, "shapes.doc")
	var shapes []*model.Shape
	model.Drawings(d.Body, func(sh *model.Shape) { shapes = append(shapes, sh) })
	kinds := map[model.ShapeKind]int{}
	var texts []string
	for _, sh := range shapes {
		kinds[sh.Kind]++
		if len(sh.Paragraphs) > 0 {
			var lines []string
			for _, p := range sh.Paragraphs {
				lines = append(lines, p.Text())
			}
			texts = append(texts, strings.Join(lines, "|"))
		}
	}
	if kinds[model.DrawnShape] < 3 || kinds[model.TextBoxShape] < 3 || kinds[model.LineShape] != 1 {
		t.Errorf("kinds %v", kinds)
	}
	if got := strings.Join(texts, " / "); !strings.Contains(got, "Rectangle") || !strings.Contains(got, "Zone de texte|sur deux lignes") || !strings.Contains(got, "Page") {
		t.Errorf("texts %s", got)
	}
	var line, page *model.Shape
	for _, sh := range shapes {
		switch {
		case sh.Kind == model.LineShape:
			line = sh
		case sh.Kind == model.DrawnShape && model.OnPage(sh):
			page = sh
		}
	}
	if line == nil || line.TailEnd != model.TriangleArrowhead || line.HeadEnd != model.NoArrowhead || !line.HasLine || line.Line != 0x4472C4 {
		t.Errorf("line %+v", line)
	}
	if page == nil || !page.HasFill || page.Fill != 0xC0504D || page.Wrap != model.WrapInFront {
		t.Errorf("rectangle of the page %+v", page)
	}
	for _, sh := range shapes {
		if sh.Kind == model.DrawnShape && sh.Across.From == model.FromText && sh.Frame.X > 300000 && sh.Frame.X < 420000 &&
			(!sh.HasFill || sh.Fill != 0x4472C4 || !sh.HasLine || sh.Line != 0x2F528F) {
			t.Errorf("rectangle %+v", sh)
		}
	}
}

// TestReadShapeText checks that the text of a shape that sets no alignment
// nor color reads left and black, the automatic color on its white fill:
// that of testdata/shapes.doc, its text boxes made rectangles.
func TestReadShapeText(t *testing.T) {
	t.Parallel()

	b, err := os.ReadFile("testdata/shapes.doc")
	if err != nil {
		t.Fatal(err)
	}
	// The header of an OfficeArtFSP: its type, then that of the record.
	d, err := readBytes(bytes.ReplaceAll(b, []byte{0xA2, 0x0C, 0x0A, 0xF0}, []byte{0x12, 0x00, 0x0A, 0xF0}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]any{}
	model.Drawings(d.Body, func(sh *model.Shape) {
		for _, p := range sh.Paragraphs {
			if sh.Kind == model.DrawnShape {
				got[p.Text()] = [2]any{p.Format.Align, p.Runs[0].Format.Color}
			}
		}
	})
	set := [2]any{model.Some(model.AlignCenter), model.Some(model.Color(0xFFFFFF))}
	unset := [2]any{model.Some(model.AlignLeft), model.Some(model.Color(0))}
	want := map[string][2]any{"Rectangle": set, "Ellipse": set, "Page": set, "Zone de texte": unset, "sur deux lignes": unset}
	if !maps.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
}

// TestReadLinkedPicture checks a picture linked to as LibreOffice writes it,
// of its name alone, in a hyperlink: the field names it, and the hyperlink is
// what a click on it opens.
func TestReadLinkedPicture(t *testing.T) {
	t.Parallel()

	picf := make([]byte, 68, 72)
	picf = append(picf, "\x05a.png"...)
	le.PutUint32(picf, uint32(len(picf)))
	le.PutUint16(picf[4:], 68)
	le.PutUint16(picf[6:], mmLinked)
	le.PutUint16(picf[28:], 1000)
	le.PutUint16(picf[30:], 500)
	const chars = "\x13HYPERLINK \"https://example.com\"\x14\x13INCLUDEPICTURE \"file:///a.png\" \\d\x14\x01\x15\x15\x01"
	rd := &reader{d: &model.Document{}, text: textOf(chars), data: picf}
	p := &model.Paragraph{}
	x := newCharState()
	x.spec, x.picLoc = true, 0
	(&story{rd: rd}).chars(p, 0, len(chars), model.Run{}, &x)
	if len(p.Runs) != 1 || p.Runs[0].Shape == nil { // the character out of the fields names no picture
		t.Fatalf("%d runs", len(p.Runs))
	}
	sh := p.Runs[0].Shape
	want := model.Shape{
		Kind: model.PictureShape, Frame: model.Rect{Width: 1000 * model.Twip, Height: 500 * model.Twip}, PictureLink: "file:///a.png",
		Action: model.Action{Kind: model.LinkAction, Target: "https://example.com"},
	}
	if sh.Kind != want.Kind || sh.Frame != want.Frame || sh.PictureLink != want.PictureLink || sh.Action != want.Action {
		t.Errorf("picture\n%+v\nwant\n%+v", *sh, want)
	}
}
