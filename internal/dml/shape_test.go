package dml

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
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

// inside calls fn with a reader in the element s, whose prefixes are those of OOXML, and its
// start tag.
func inside(t *testing.T, s string, fn func(x *xmlx.Reader, se xml.StartElement) error) {
	t.Helper()
	x := xmlx.NewReader(strings.NewReader(`<root xmlns:a="` + opc.NSDrawing + `" xmlns:r="` + opc.NSRelationship + `">` + s + `</root>`))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := x.Children(func(se xml.StartElement) error { return fn(x, se) }); err != nil {
		t.Fatal(err)
	}
}

// The shapes of a group that take its fill have it, also from the group around theirs.
func TestGroupFill(t *testing.T) {
	t.Parallel()

	th, around := NewTheme(), model.Filling{HasFill: true, Fill: 0x00FF00}
	for _, c := range []struct {
		group string
		want  model.Color
	}{{`<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>`, 0xFF0000}, {`<a:grpFill/>`, 0x00FF00}} {
		var gs GroupSpace
		inside(t, `<a:grpSpPr><a:xfrm/>`+c.group+`</a:grpSpPr>`, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
			gs, err = ReadGroupProperties(x, th, Look{GroupFill: around})
			return err
		})
		sh, look := &model.Shape{}, &Look{GroupFill: gs.Fill}
		inside(t, `<a:spPr><a:grpFill/></a:spPr>`, func(x *xmlx.Reader, _ xml.StartElement) error {
			return ReadShapeProperties(x, sh, look, th)
		})
		if !sh.HasFill || sh.Fill != c.want {
			t.Errorf("in a group of %s, the shape is filled with %+v", c.group, sh.Filling)
		}
	}
}
