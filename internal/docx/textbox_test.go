package docx

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestTextOfDrawings checks the text of drawings, in the text, in a group and
// in a header: it keeps its lists, their restarts with them, which number with
// those of the text, and its drawings, all in the line, where alone Word has
// drawings in a text box.
func TestTextOfDrawings(t *testing.T) {
	t.Parallel()

	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: 1, Indent: 457200, Hanging: 228600}
	}
	item := func(text string, level, restart int) *model.Paragraph {
		return &model.Paragraph{List: l, ListLevel: level, Restart: restart, Runs: []*model.Run{{Text: text}}}
	}
	shape := func(kind model.ShapeKind) *model.Shape {
		held := &model.Paragraph{}
		for _, wrap := range []model.Wrap{model.WrapInline, model.WrapSquare, model.WrapTight, model.WrapBehind} {
			held.Runs = append(held.Runs, &model.Run{Shape: &model.Shape{Kind: model.PictureShape, Wrap: wrap, Frame: model.Rect{X: 90000, Y: 90000, Width: 190500, Height: 95250}, Picture: seedPicture()}})
		}
		return &model.Shape{Kind: kind, Frame: model.Rect{Width: 1080000, Height: 720000}, Wrap: model.WrapSquare,
			Paragraphs: []*model.Paragraph{paragraph("plain"), item("one", 0, 0), item("two", 1, 0), item("five", 0, 5), held}}
	}
	group := &model.Shape{Kind: model.GroupShape, Frame: model.Rect{Width: 1080000, Height: 720000}, Wrap: model.WrapSquare, Shapes: []*model.Shape{shape(model.TextBoxShape)}}
	for name, tt := range map[string]struct {
		sh       *model.Shape
		inHeader bool
	}{
		"a text box": {shape(model.TextBoxShape), false}, "a shape": {shape(model.DrawnShape), false},
		"a text box of a group": {group, false}, "a text box of a header": {shape(model.TextBoxShape), true},
	} {
		d := &model.Document{Styles: model.BuiltinStyles(), Body: []model.Block{item("first", 0, 0), &model.Paragraph{Runs: []*model.Run{{Shape: tt.sh}}}, item("last", 0, 0)}}
		part := documentName
		if tt.inHeader {
			d.Body, d.Headers[model.AllPages], part = nil, &model.HeaderFooter{Body: d.Body}, "word/header1.xml"
		}
		parts := partsOf(t, d)
		_, content, _ := strings.Cut(parts[part], "<w:txbxContent>")
		content, _, _ = strings.Cut(content, "</w:txbxContent>")
		if strings.Count(content, "<w:numPr>") != 3 || strings.Count(content, "<wp:inline ") != 4 || strings.Contains(content, "<wp:anchor ") ||
			strings.Count(parts[part], "<wp:anchor ") != 1 {
			t.Errorf("%s is written as\n%s", name, parts[part])
		}

		read := documentOf(t, parts)
		blocks := read.Body
		if tt.inHeader {
			blocks = read.Headers[model.AllPages].Body
		}
		first, last := blocks[0].(*model.Paragraph), blocks[2].(*model.Paragraph)
		sh := blocks[1].(*model.Paragraph).Runs[0].Shape
		if sh.Kind == model.GroupShape {
			sh = sh.Shapes[0]
		}
		type place struct {
			inList         bool
			level, restart int
		}
		var got []place
		for _, p := range sh.Paragraphs {
			got = append(got, place{p.List != nil && p.List == first.List, p.ListLevel, p.Restart})
		}
		if want := []place{{}, {inList: true}, {true, 1, 0}, {true, 0, 5}, {}}; !reflect.DeepEqual(got, want) || last.List != first.List || len(sh.Paragraphs[4].Runs) != 4 {
			t.Errorf("%s reads as of the items %+v, want %+v", name, got, want)
		}
	}
}
