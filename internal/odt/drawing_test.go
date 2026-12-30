package odt

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// TestReadWriterFrames checks the frames of LibreOffice Writer, whose style has
// a parent: their lines wrap whatever it says, unless they state the least
// width they take, and their text goes to their edges unless it says otherwise.
func TestReadWriterFrames(t *testing.T) {
	t.Parallel()

	millimeter := model.Insets{Left: model.Millimeter, Top: model.Millimeter, Right: model.Millimeter, Bottom: model.Millimeter}
	const styles = `<style:style style:name="Frame" style:family="graphic"/>`
	for _, tt := range []struct {
		style, box string
		insets     model.Opt[model.Insets]
		noWrap     bool
	}{
		{` style:parent-style-name="Frame"><style:graphic-properties fo:wrap-option="no-wrap" draw:auto-grow-width="true"/>`, "", model.Some(model.Insets{}), false},
		{` style:parent-style-name="Frame"><style:graphic-properties fo:padding="1mm"/>`, ` fo:min-width="2cm"`, model.Some(millimeter), true},
		{`><style:graphic-properties draw:auto-grow-width="true"/>`, "", model.Opt[model.Insets]{}, true},
		{`><style:graphic-properties fo:wrap-option="no-wrap"/>`, "", model.Opt[model.Insets]{}, false},
	} {
		auto := `<style:style style:name="fr1" style:family="graphic"` + tt.style + `</style:style>`
		d := fileOf(t, styles, "", auto, `<text:p><draw:frame draw:style-name="fr1" svg:width="3cm" svg:height="1cm"><draw:text-box`+tt.box+`><text:p>text</text:p></draw:text-box></draw:frame></text:p>`)
		sh := d.Body[0].(*model.Paragraph).Runs[0].Shape
		if sh.Text.Insets != tt.insets || sh.Text.NoWrap != tt.noWrap || sh.Frame.Width != 30*model.Millimeter {
			t.Errorf("a frame of the style%s, of a box%s: %+v, %d wide", tt.style, tt.box, sh.Text, sh.Frame.Width)
		}
	}
}

// TestTextOfDrawings checks the text of drawings, in the text, in a group and
// in a header: its lists and its pictures are written as those of the text,
// and its paragraphs name their styles, Standard at least, since LibreOffice
// gives one of its own to those that name none; those of the text do not.
func TestTextOfDrawings(t *testing.T) {
	t.Parallel()

	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: 1, Indent: 457200, Hanging: 228600}
	}
	shape := func(kind model.ShapeKind) *model.Shape {
		return &model.Shape{Kind: kind, Frame: model.Rect{Width: 1080000, Height: 720000}, Wrap: model.WrapSquare, Paragraphs: []*model.Paragraph{
			{Runs: []*model.Run{{Text: "plain"}}},
			{List: l, Runs: []*model.Run{{Text: "one"}}},
			{List: l, ListLevel: 1, Runs: []*model.Run{{Text: "two"}}},
			{Style: model.HeadingStyle(1), Runs: []*model.Run{{Text: "title"}, {Shape: &model.Shape{Kind: model.PictureShape, Alt: "held", Frame: model.Rect{Width: 190500, Height: 95250}, Picture: seedPicture()}}}},
		}}
	}
	holding := func(sh *model.Shape) []model.Block {
		return []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "holds"}, {Shape: sh}}}}
	}
	group := &model.Shape{Kind: model.GroupShape, Frame: model.Rect{Width: 1080000, Height: 720000}, Shapes: []*model.Shape{shape(model.TextBoxShape)}}
	const want = "plain\n- 0 one\n- - 0 two\n[held]title\n"
	for name, tt := range map[string]struct {
		sh             *model.Shape
		inHeader       bool
		plain, heading string // the styles named
	}{
		"a text box":             {shape(model.TextBoxShape), false, "Standard", "Heading_20_1"},
		"a shape":                {shape(model.DrawnShape), false, "P1", "P2"}, // whose text is white and centered
		"a text box of a group":  {group, false, "Standard", "Heading_20_1"},
		"a text box of a header": {shape(model.TextBoxShape), true, "Standard", "Heading_20_1"},
	} {
		d := &model.Document{Styles: model.BuiltinStyles(), Body: holding(tt.sh)}
		part, holder := "content.xml", `<text:p>holds`
		if tt.inHeader {
			d.Body, d.Headers[model.AllPages] = nil, &model.HeaderFooter{Body: d.Body}
			part, holder = "styles.xml", `<text:p text:style-name="Standard">holds`
		}
		parts := partsOf(t, d)
		holds(t, parts, "styles.xml", `<style:style style:name="Frame" style:family="graphic"/>`)
		holds(t, parts, part, ` style:parent-style-name="Frame">`, holder, `<text:p text:style-name="`+tt.plain+`">`, `<text:list xml:id="list1" text:style-name="`,
			`<text:p text:style-name="`+tt.plain+`">`, `<text:list><text:list-item><text:p text:style-name="`+tt.plain+`">`, `<text:h text:outline-level="1" text:style-name="`+tt.heading+`">`, `<draw:frame `)

		read := documentOf(t, parts)
		blocks := read.Body
		if tt.inHeader {
			blocks = read.Headers[model.AllPages].Body
		}
		sh := blocks[0].(*model.Paragraph).Runs[1].Shape
		if sh.Kind == model.GroupShape {
			sh = sh.Shapes[0]
		}
		got := &model.Document{}
		for _, p := range sh.Paragraphs {
			got.Body = append(got.Body, p)
		}
		if s := outline(got); sh.Kind != tt.sh.Kind && tt.sh != group || s != want {
			t.Fatalf("%s, of kind %d, reads as\n%s\nwant\n%s", name, sh.Kind, s, want)
		}
		if lv := sh.Paragraphs[1].List.Levels[0]; lv != l.Levels[0] || sh.Paragraphs[3].Style != model.HeadingStyle(1) {
			t.Errorf("%s has items of %+v and a heading of the style %q", name, lv, sh.Paragraphs[3].Style)
		}
	}

	// The style of frames is that of the text of any document.
	if parts := partsOf(t, &model.Document{}); !strings.Contains(parts["styles.xml"], `style:name="`+odf.FrameStyle+`"`) {
		t.Errorf("a document has no style of frames:\n%s", parts["styles.xml"])
	}
}

// TestTurnedInTheLine checks drawings in the line of the text: turned, by
// themselves or by the camera that shows them, they are written where they
// turn, and read as they were; the others say no position.
func TestTurnedInTheLine(t *testing.T) {
	t.Parallel()

	const angle = 30 * 60000
	inLine := func(kind model.ShapeKind, rotation int32) *model.Shape {
		sh := &model.Shape{Kind: kind, Rotation: rotation, Frame: model.Rect{Width: 1440000, Height: 720000}}
		if kind == model.PictureShape {
			sh.Picture = seedPicture()
		} else {
			sh.Paragraphs = []*model.Paragraph{{Runs: []*model.Run{{Text: "text"}}}}
		}
		return sh
	}
	tilted := inLine(model.DrawnShape, 0)
	tilted.ThreeD = model.ThreeD{Depth: 127000, Rotation: model.Some(model.Rotation3D{Latitude: angle, Longitude: angle, Revolution: angle})}
	for _, tt := range []struct {
		name   string
		sh     *model.Shape
		turned bool
	}{
		{"picture", inLine(model.PictureShape, angle), true},
		{"text box", inLine(model.TextBoxShape, angle), true},
		{"shape", inLine(model.DrawnShape, angle), true},
		{"shape its camera turns", tilted, true},
		{"straight picture", inLine(model.PictureShape, 0), false},
		{"straight text box", inLine(model.TextBoxShape, 0), false},
		{"straight shape", inLine(model.DrawnShape, 0), false},
	} {
		parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Shape: tt.sh}}}}})
		content := parts["content.xml"]
		if turned := strings.Contains(content, ` draw:transform="rotate (`); turned != tt.turned || strings.Contains(content, " svg:x=") {
			t.Errorf("%s written as\n%s", tt.name, content)
		}
		got := documentOf(t, parts).Body[0].(*model.Paragraph).Runs[0].Shape
		if turned := got.Rotation != 0; turned != tt.turned || got.Wrap != model.WrapInline || got.Frame != tt.sh.Frame {
			t.Errorf("%s read turned by %d, of wrap %d, at %+v", tt.name, got.Rotation, got.Wrap, got.Frame)
		}
	}
}
