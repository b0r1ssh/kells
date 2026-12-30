package docx

import (
	"fmt"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// shown lists what the paragraphs of d hold, the hidden text and drawings in
// brackets, after "|" for a mark that ends one hidden, "page: " before those
// that start a page.
func shown(d *model.Document) string {
	var b strings.Builder
	for _, block := range d.Body {
		p := block.(*model.Paragraph)
		if p.Format.BreakBefore.Value == model.PageBreak {
			b.WriteString("page: ")
		}
		for _, r := range p.Runs {
			text, hidden := r.Text, r.Format.Hidden.Value
			if sh := r.Shape; sh != nil {
				text, hidden = fmt.Sprintf("<%s>", sh.Alt), sh.Hidden
				for _, m := range sh.Shapes {
					text += fmt.Sprintf("<%s %v>", m.Alt, m.Hidden)
				}
			}
			if hidden {
				text = "[" + text + "]"
			}
			b.WriteString(text)
		}
		if p.HiddenMark.Value {
			b.WriteString("|")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// TestHidden checks what hides text, the marks of paragraphs and drawings: a
// drawing of the line of the text is hidden as it is, others by themselves.
func TestHidden(t *testing.T) {
	t.Parallel()

	on := model.Some(true)
	picture := func(alt string, wrap model.Wrap) *model.Run {
		return &model.Run{Shape: &model.Shape{Kind: model.PictureShape, Alt: alt, Hidden: true, Wrap: wrap, Frame: model.Rect{Width: 9525, Height: 9525}, Picture: seedPicture()}}
	}
	member := func(alt string, kind model.ShapeKind, hidden bool) *model.Shape {
		return &model.Shape{Kind: kind, Alt: alt, Hidden: hidden, Frame: model.Rect{Width: 9525, Height: 9525}, Picture: seedPicture()}
	}
	group := &model.Shape{Kind: model.GroupShape, Alt: "group", Wrap: model.WrapSquare, Frame: model.Rect{Width: 9525, Height: 9525}, Shapes: []*model.Shape{
		member("a", model.DrawnShape, true), member("b", model.PictureShape, true), member("c", model.TextBoxShape, false)}}
	d := &model.Document{Body: []model.Block{
		&model.Paragraph{Runs: []*model.Run{{Text: "text "}, {Text: "hidden", Format: model.RunFormat{Hidden: on}}}},
		&model.Paragraph{HiddenMark: on, Runs: []*model.Run{{Text: "mark"}}},
		&model.Paragraph{HiddenMark: on},
		&model.Paragraph{Runs: []*model.Run{picture("in the line", model.WrapInline), picture("floating", model.WrapSquare)}},
		&model.Paragraph{Runs: []*model.Run{{Shape: group}}},
	}}
	parts := partsOf(t, d)
	holds(t, parts, "word/document.xml",
		`<w:r><w:rPr><w:vanish/></w:rPr><w:t>hidden</w:t></w:r>`,
		`<w:p><w:pPr><w:rPr><w:vanish/></w:rPr></w:pPr><w:r><w:t>mark</w:t></w:r></w:p>`,
		`<w:p><w:pPr><w:rPr><w:vanish/></w:rPr></w:pPr></w:p>`,
		`<w:r><w:rPr><w:vanish/></w:rPr><w:drawing><wp:inline`, `descr="in the line"/>`,
		`<w:r><w:drawing><wp:anchor`, `descr="floating" hidden="1"/>`,
		`descr="group"/>`, `descr="a" hidden="1"/>`, `descr="b" hidden="1"/>`, `descr="c"/>`)
	const want = "text [hidden]\nmark|\n|\n[<in the line>][<floating>]\n<group><a true><b true><c false>\n"
	if got := shown(documentOf(t, parts)); got != want {
		t.Errorf("read as\n%s\nwant\n%s", got, want)
	}

	// The text a style hides hides its drawings, but not the text it shows.
	change(t, parts, "word/document.xml", `<w:r><w:rPr><w:vanish/></w:rPr><w:t>hidden</w:t></w:r>`,
		`<w:r><w:rPr><w:vanish w:val="0"/></w:rPr><w:t>shown</w:t></w:r>`,
		`<w:r><w:rPr><w:vanish/></w:rPr><w:drawing>`, `<w:r><w:rPr><w:rStyle w:val="Whisper"/></w:rPr><w:drawing>`)
	change(t, parts, "word/styles.xml", `</w:styles>`, `<w:style w:type="character" w:styleId="Whisper"><w:name w:val="Whisper"/><w:rPr><w:vanish/></w:rPr></w:style></w:styles>`)
	if got := shown(documentOf(t, parts)); got != strings.Replace(want, "[hidden]", "shown", 1) {
		t.Errorf("read as\n%s", got)
	}
}

// TestHiddenBreaks checks that a break of hidden text breaks nothing, as in
// Word.
func TestHiddenBreaks(t *testing.T) {
	t.Parallel()

	for format, want := range map[string]string{"": "one\npage: two\n", "<w:rPr><w:vanish/></w:rPr>": "onetwo\n"} {
		parts := partsOf(t, &model.Document{Body: []model.Block{paragraph("one")}})
		change(t, parts, "word/document.xml", `<w:t>one</w:t></w:r>`, `<w:t>one</w:t></w:r><w:r>`+format+`<w:br w:type="page"/></w:r><w:r><w:t>two</w:t></w:r>`)
		if got := shown(documentOf(t, parts)); got != want {
			t.Errorf("a break of the format %s:\n%s\nwant\n%s", format, got, want)
		}
	}
}

// TestHiddenVML checks the shapes and the groups that VML hides.
func TestHiddenVML(t *testing.T) {
	t.Parallel()

	const (
		vml = `<w:r><w:pict xmlns:v="urn:schemas-microsoft-com:vml">%s</w:pict></w:r>`
		box = `<v:rect alt="box" style="position:absolute;width:10pt;height:10pt%s"/>`
	)
	for _, tt := range []struct{ shape, want string }{
		{fmt.Sprintf(box, ""), "<box>\n"},
		{fmt.Sprintf(box, ";visibility:visible"), "<box>\n"},
		{fmt.Sprintf(box, ";visibility:hidden"), "[<box>]\n"},
		{`<v:group alt="group" style="position:absolute;width:10pt;height:10pt;visibility:hidden" coordsize="10,10">` + `<v:rect alt="box" style="position:absolute;width:10;height:10"/></v:group>`,
			"[<group><box false>]\n"},
	} {
		parts := partsOf(t, &model.Document{Body: []model.Block{paragraph("here")}})
		change(t, parts, "word/document.xml", "<w:r><w:t>here</w:t></w:r>", fmt.Sprintf(vml, tt.shape))
		if got := shown(documentOf(t, parts)); got != tt.want {
			t.Errorf("%s:\n%s\nwant\n%s", tt.shape, got, tt.want)
		}
	}
}
