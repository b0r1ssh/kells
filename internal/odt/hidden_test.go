package odt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// shown lists what the paragraphs of d hold, those of its shapes in
// parentheses, the hidden text and drawings in brackets, with "|" for a mark
// that ends one hidden.
func shown(d *model.Document) string {
	var b strings.Builder
	var paragraph func(p *model.Paragraph)
	var shape func(sh *model.Shape)
	shape = func(sh *model.Shape) {
		if sh.Hidden {
			b.WriteString("[")
			defer b.WriteString("]")
		}
		fmt.Fprintf(&b, "<%s", sh.Alt)
		for _, m := range sh.Shapes {
			shape(m)
		}
		for _, p := range sh.Paragraphs {
			b.WriteString("(")
			paragraph(p)
			b.WriteString(")")
		}
		b.WriteString(">")
	}
	paragraph = func(p *model.Paragraph) {
		for _, r := range p.Runs {
			switch {
			case r.Shape != nil:
				shape(r.Shape)
			case r.Format.Hidden.Value:
				b.WriteString("[" + r.Text + "]")
			default:
				b.WriteString(r.Text)
			}
		}
		if p.HiddenMark.Value {
			b.WriteString("|")
		}
	}
	for _, p := range model.FlatParagraphs(d.Body) {
		paragraph(p)
		b.WriteString("\n")
	}
	return b.String()
}

// TestHidden checks what hides text, the marks of paragraphs and drawings:
// the text hides those of its line, and pictures, which LibreOffice hides
// nowhere else; the others hide themselves, their text too, which it would
// show.
func TestHidden(t *testing.T) {
	t.Parallel()

	on := model.Some(true)
	frame := model.Rect{X: 360000, Y: 720000, Width: 360000, Height: 180000}
	drawn := func(alt string, kind model.ShapeKind, wrap model.Wrap, hidden bool) *model.Shape {
		sh := &model.Shape{Kind: kind, Alt: alt, Hidden: hidden, Wrap: wrap, Frame: frame}
		if kind == model.PictureShape {
			sh.Picture = seedPicture()
		} else if kind != model.LineShape {
			sh.Paragraphs = []*model.Paragraph{{Runs: []*model.Run{{Text: "held"}}}}
		}
		return sh
	}
	run := func(sh *model.Shape) *model.Run { return &model.Run{Shape: sh} }
	group := func(alt string, hidden bool, members ...*model.Shape) *model.Run {
		return run(&model.Shape{Kind: model.GroupShape, Alt: alt, Hidden: hidden, Wrap: model.WrapInFront, Frame: frame, Shapes: members})
	}
	d := &model.Document{Body: []model.Block{
		&model.Paragraph{Runs: []*model.Run{{Text: "text "}, {Text: "hidden", Format: model.RunFormat{Hidden: on}}}},
		&model.Paragraph{HiddenMark: on, Runs: []*model.Run{{Text: "mark"}}},
		&model.Paragraph{Runs: []*model.Run{run(drawn("inline", model.PictureShape, model.WrapInline, true)), run(drawn("box", model.TextBoxShape, model.WrapInline, true))}},
		&model.Paragraph{Runs: []*model.Run{run(drawn("picture", model.PictureShape, model.WrapInFront, true)), run(drawn("floating", model.TextBoxShape, model.WrapInFront, true)),
			run(drawn("shape", model.DrawnShape, model.WrapInFront, true)), run(drawn("line", model.LineShape, model.WrapInFront, true)), run(drawn("shown", model.TextBoxShape, model.WrapInFront, false))}},
		&model.Paragraph{Runs: []*model.Run{
			group("whole", true, drawn("a", model.DrawnShape, 0, false), drawn("b", model.PictureShape, 0, false)),
			group("part", false, drawn("c", model.TextBoxShape, 0, true), drawn("d", model.DrawnShape, 0, false))}},
	}}
	parts := partsOf(t, d)
	const itself = ` xmlns:drawooo="http://openoffice.org/2010/draw" drawooo:display="none"`
	holds(t, parts, "content.xml",
		`<style:style style:name="T1" style:family="text"><style:text-properties text:display="none"/></style:style>`,
		`<text:p>text<text:s/><text:span text:style-name="T1">hidden</text:span></text:p>`,
		`<text:p loext:marker-style-name="T1">mark</text:p>`,
		`<text:p><text:span text:style-name="T1"><draw:frame draw:style-name="fr1" draw:name="Picture 1" text:anchor-type="as-char"`, `</draw:frame></text:span>`,
		`<text:span text:style-name="T1"><draw:frame draw:style-name="gr1" text:anchor-type="as-char"`, `</draw:frame></text:span></text:p>`,
		`<text:span text:style-name="T1"><draw:frame draw:style-name="fr2" draw:name="Picture 3" text:anchor-type="as-char"`, `</draw:frame></text:span>`,
		`<draw:custom-shape draw:style-name="gr`, itself+` text:anchor-type="paragraph"`, `loext:marker-style-name="T1"><text:span text:style-name="T1">held</text:span></text:p>`,
		`<draw:custom-shape draw:style-name="gr`, itself, `loext:marker-style-name="T1"><text:span text:style-name="T1">`, `held</text:span></text:span></text:p>`, `</draw:custom-shape>`,
		`<draw:line draw:style-name="gr`, itself,
		`<draw:frame draw:style-name="gr`, `<text:p text:style-name="Standard">held</text:p>`,
		`<draw:g draw:style-name="gr`, itself, `<text:span text:style-name="T1">`, `held</text:span>`, `</draw:g>`,
		`<draw:g draw:style-name="gr`, ` text:anchor-type="paragraph"`, `<draw:custom-shape`, itself, `<draw:custom-shape`, `</draw:g>`)

	const want = "text [hidden]\nmark|\n[<inline>][<box(held)>]\n" +
		"[<picture>][<floating(held)>][<shape(held)>][<line>]<shown(held)>\n" +
		"[<whole<a(held)><b>>]<part[<c(held)>]<d(held)>>\n"
	read := documentOf(t, parts)
	if got := shown(read); got != want {
		t.Errorf("read as\n%s\nwant\n%s", got, want)
	}
	runs := read.Body[3].(*model.Paragraph).Runs
	for i, wrap := range []model.Wrap{model.WrapInline, model.WrapInFront, model.WrapInFront, model.WrapInFront} {
		if sh := runs[i].Shape; sh.Wrap != wrap || wrap != model.WrapInline && sh.Frame != frame {
			t.Errorf("%s: wrap %d at %+v", sh.Alt, sh.Wrap, sh.Frame)
		}
	}
	if kind := runs[1].Shape.Kind; kind != model.TextBoxShape {
		t.Errorf("the hidden text box reads as a shape of kind %d", kind)
	}
}

// TestHiddenInTextBoxes checks a hidden picture in the text of a text box that
// shows, the only thing hidden of its document, in the body and in a header.
func TestHiddenInTextBoxes(t *testing.T) {
	t.Parallel()

	picture := &model.Shape{Kind: model.PictureShape, Alt: "picture", Hidden: true, Frame: model.Rect{Width: 9525, Height: 9525}, Picture: seedPicture()}
	box := &model.Shape{Kind: model.TextBoxShape, Alt: "box", Wrap: model.WrapInFront, Frame: model.Rect{Width: 360000, Height: 360000}, Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Shape: picture}}}}}
	blocks := []model.Block{&model.Paragraph{Runs: []*model.Run{{Shape: box}}}}
	d := &model.Document{Body: blocks}
	d.Headers[model.AllPages] = &model.HeaderFooter{Body: blocks}
	read := documentOf(t, partsOf(t, d))
	for name, body := range map[string][]model.Block{"body": read.Body, "header": read.Headers[model.AllPages].Body} {
		if got := shown(&model.Document{Body: body}); got != "<box([<picture>])>\n" {
			t.Errorf("the %s reads as %s", name, got)
		}
	}
}

// TestReadHidden checks what hides text in files kells does not write: a style,
// a section, the condition of a field, the format of all the text of a
// paragraph.
func TestReadHidden(t *testing.T) {
	t.Parallel()

	const (
		styles = `<style:style style:name="Secret" style:family="paragraph"><style:text-properties text:display="none"/></style:style>`
		auto   = `<style:style style:name="H" style:family="text"><style:text-properties text:display="none"/></style:style>` +
			`<style:style style:name="S" style:family="text"><style:text-properties text:display="true"/></style:style>` +
			`<style:style style:name="C" style:family="text"><style:text-properties text:display="condition"/></style:style>`
		rect  = `<draw:rect text:anchor-type="as-char" svg:width="1cm" svg:height="1cm"/>`
		table = `<table:table><table:table-column/><table:table-row><table:table-cell><text:p>cell</text:p></table:table-cell></table:table-row></table:table>`
	)
	for _, tt := range []struct{ name, body, want string }{
		{"a part of a paragraph", `<text:p>a<text:span text:style-name="H">b</text:span></text:p>`, "a[b]\n"},
		{"a condition LibreOffice does not have", `<text:p>a<text:span text:style-name="C">b</text:span></text:p>`, "ab\n"},
		{"a drawing in hidden text", `<text:p>a<text:span text:style-name="H">` + rect + `</text:span></text:p>`, "a[<>]\n"},
		{"all of a paragraph", `<text:p><text:span text:style-name="H">a</text:span><text:span text:style-name="H">b</text:span></text:p>`, "[ab]|\n"},
		{"all of a paragraph but a drawing", `<text:p><text:span text:style-name="H">a</text:span>` + rect + `</text:p>`, "[a][<>]|\n"},
		{"a paragraph of a hidden style", `<text:p text:style-name="Secret">a</text:p><text:p text:style-name="Secret"/>`, "[a]|\n|\n"},
		{"shown over a hidden style", `<text:p text:style-name="Secret">a<text:span text:style-name="S">b</text:span></text:p>`, "ab\n"},
		{"a section", `<text:section text:name="s" text:display="none"><text:p>a</text:p>` + table + `</text:section><text:p>b</text:p>`, "[a]|\n[cell]|\nb\n"},
		{"a section its condition hides", `<text:section text:name="s" text:display="condition" text:is-hidden="true"><text:p>a</text:p></text:section>`, "[a]|\n"},
		{"a section its condition shows", `<text:section text:name="s" text:display="condition"><text:p>a</text:p></text:section>`, "a\n"},
		{"a field", `<text:p>a<text:hidden-paragraph text:condition="ooow:1" text:is-hidden="true"/></text:p>`, "[a]|\n"},
		{"a field that shows", `<text:p>a<text:hidden-paragraph text:condition="ooow:0" text:is-hidden="false"/></text:p>`, "a\n"},
		{"a mark of an unknown style", `<text:p loext:marker-style-name="None" xmlns:loext="` + odf.NSLoext + `">a</text:p>`, "a\n"},
	} {
		if got := shown(fileOf(t, styles, "", auto, tt.body)); got != tt.want {
			t.Errorf("%s:\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
}

// TestTextOfHiddenShapes checks that the text of a hidden shape stays hidden
// when a part of it shows, or only a part of it is: the shape does not say it.
func TestTextOfHiddenShapes(t *testing.T) {
	t.Parallel()

	const auto = `<style:style style:name="H" style:family="text"><style:text-properties text:display="none"/></style:style>`
	for _, tt := range []struct{ text, want string }{
		{`<text:p><text:span text:style-name="H">a</text:span></text:p>`, "[<(a)>]\n"},
		{`<text:p><text:span text:style-name="H">a<draw:rect text:anchor-type="as-char" svg:width="1cm" svg:height="1cm"/></text:span></text:p>`, "[<(a<>)>]\n"},
		{`<text:p>a<text:span text:style-name="H">b</text:span></text:p>`, "[<(a[b])>]\n"},
		{`<text:p><text:span text:style-name="H">a</text:span></text:p><text:p>b</text:p>`, "[<([a]|)(b)>]\n"},
	} {
		body := `<text:p><draw:rect xmlns:drawooo="` + odf.NSDrawOOo + `" drawooo:display="none" svg:width="1cm" svg:height="1cm">` + tt.text + `</draw:rect></text:p>`
		if got := shown(fileOf(t, "", "", auto, body)); got != tt.want {
			t.Errorf("%s:\n%s\nwant\n%s", tt.text, got, tt.want)
		}
	}
}
