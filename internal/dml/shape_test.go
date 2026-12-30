package dml

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TestStyleFontColor gives the text of a shape the color of the font of
// its style, where neither its runs nor the styles of a document set one.
func TestStyleFontColor(t *testing.T) {
	t.Parallel()

	const style = `<p:style xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:lnRef idx="2"><a:schemeClr val="accent1"/></a:lnRef><a:fillRef idx="1"><a:schemeClr val="accent1"/></a:fillRef>` +
		`<a:effectRef idx="0"><a:schemeClr val="accent1"/></a:effectRef><a:fontRef idx="minor"><a:schemeClr val="dk1"/></a:fontRef></p:style>`
	const theme = `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements>` +
		`<a:clrScheme name="C"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:accent1><a:srgbClr val="4472C4"/></a:accent1></a:clrScheme>` +
		`</a:themeElements></a:theme>`
	th := NewTheme()
	x := xmlx.NewReader(strings.NewReader(theme))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := th.Read(x, DefaultColorMap); err != nil {
		t.Fatal(err)
	}
	x = xmlx.NewReader(strings.NewReader(style))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	var look Look
	if err := ReadStyle(x, &look, th); err != nil {
		t.Fatal(err)
	}
	red := model.Some[model.Color](0xFF0000)
	sh := &model.Shape{Kind: model.DrawnShape, Paragraphs: []*model.Paragraph{
		{Runs: []*model.Run{{Text: "plain"}, {Text: "red", Format: model.RunFormat{Color: red}}, {Text: "styled", Style: "Strong"}}},
		{Style: "Heading1", Runs: []*model.Run{{Text: "heading"}}},
	}}
	look.Apply(sh, th)
	runs := sh.Paragraphs[0].Runs
	if runs[0].Format.Color != model.Some(th.own.At(model.Text1)) || runs[1].Format.Color != red || runs[2].Format.Color.Set {
		t.Errorf("colors %v %v %v", runs[0].Format.Color, runs[1].Format.Color, runs[2].Format.Color)
	}
	if c := sh.Paragraphs[1].Runs[0].Format.Color; c.Set {
		t.Errorf("color of a paragraph of a style %v", c)
	}
	if !sh.HasFill || sh.Fill != th.own.At(model.Accent1) {
		t.Errorf("fill %v %06X", sh.HasFill, uint32(sh.Fill))
	}
}

// TestNonVisual checks the alternative text of a shape and whether it is
// hidden, the values of a boolean of the schema included.
func TestNonVisual(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		attrs string
		want  model.Shape
		back  string
	}{
		{"", model.Shape{}, ""},
		{` descr="a &amp; b"`, model.Shape{Alt: "a & b"}, ` descr="a &amp; b"`},
		{` descr="a" hidden="1"`, model.Shape{Alt: "a", Hidden: true}, ` descr="a" hidden="1"`},
		{` hidden="true"`, model.Shape{Hidden: true}, ` hidden="1"`},
		{` hidden="0"`, model.Shape{}, ""},
		{` hidden="false"`, model.Shape{}, ""},
	} {
		x := xmlx.NewReader(strings.NewReader("<cNvPr" + tt.attrs + "/>"))
		se, err := x.Root()
		if err != nil {
			t.Fatal(err)
		}
		var sh model.Shape
		ReadNonVisual(se, &sh)
		if sh.Alt != tt.want.Alt || sh.Hidden != tt.want.Hidden {
			t.Errorf("%s: %q, hidden %v", tt.attrs, sh.Alt, sh.Hidden)
		}
		var b strings.Builder
		w := xmlx.NewWriter(&b)
		w.Start("cNvPr")
		WriteNonVisual(w, &sh)
		w.End()
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if got := b.String(); got != "<cNvPr"+tt.back+"/>" {
			t.Errorf("%s: written as %s", tt.attrs, got)
		}
	}
}
