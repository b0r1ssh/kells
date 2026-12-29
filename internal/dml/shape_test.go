package dml

import (
	"encoding/xml"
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

// A placeholder clears the parts of its look that it sets to none; another shape has none.
func TestClears(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		properties string
		want       model.Clears
	}{
		{``, 0}, {`<a:noFill/>`, model.ClearsFill}, {`<a:ln><a:noFill/></a:ln>`, model.ClearsLine}, {`<a:effectLst/>`, model.ClearsEffects},
		{`<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill><a:ln w="5"/><a:effectLst><a:glow rad="5"><a:srgbClr val="FF0000"/></a:glow></a:effectLst>`, 0},
		{`<a:noFill/><a:ln><a:noFill/></a:ln><a:effectLst/>`, model.ClearsFill | model.ClearsLine | model.ClearsEffects},
	} {
		for _, role := range []model.Placeholder{model.ContentPlaceholder, model.NoPlaceholder} {
			sh, look, th := &model.Shape{Placeholder: role}, &Look{}, NewTheme()
			inside(t, `<a:spPr>`+c.properties+`</a:spPr>`, func(x *xmlx.Reader, _ xml.StartElement) error {
				return ReadShapeProperties(x, sh, look, th)
			})
			look.Apply(sh, th)
			want := c.want
			if role == model.NoPlaceholder {
				want = 0
			}
			if sh.Clears != want {
				t.Errorf("%s: placeholder %d clears %b", c.properties, role, sh.Clears)
			}
		}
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

// The text of a shape takes the default text style of the theme under what its list style sets,
// and the color of the text of the theme.
func TestShapeTextLevels(t *testing.T) {
	t.Parallel()

	th, right, blue := NewTheme(), model.Some(model.AlignRight), model.Some[model.Color](0x0000FF)
	th.Text = model.TextLevels{{Paragraph: model.ParagraphFormat{Align: right}, Run: model.RunFormat{Color: blue}}}
	sh, look := &model.Shape{Kind: model.DrawnShape}, &Look{}
	inside(t, `<a:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr><a:defRPr b="1"/></a:lvl1pPr></a:lstStyle>`+
		`<a:p><a:r><a:t>x</a:t></a:r></a:p><a:p><a:pPr lvl="1"/><a:r><a:t>y</a:t></a:r></a:p></a:txBody>`, func(x *xmlx.Reader, _ xml.StartElement) error {
		return TextReader{Theme: th}.ReadTextBody(x, sh, look)
	})
	look.Apply(sh, th)
	if p := sh.Paragraphs[0]; p.Format.Align != right || p.Runs[0].Format.Color != blue {
		t.Errorf("the first paragraph is %+v", p)
	}
	if p := sh.Paragraphs[1]; p.Format.Align != model.Some(model.AlignLeft) || p.Runs[0].Format.Color != model.Some(model.DefaultTheme.At(model.Text1)) {
		t.Errorf("the second paragraph is %+v", p)
	}
}

// The shapes are written with what they need to show as they are: an outline of none for those
// that have one by themselves.
func TestWriteShapeProperties(t *testing.T) {
	t.Parallel()

	red := model.Filling{HasFill: true, Fill: 0xFF0000}
	const fill, line = `<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>`, `<a:ln><a:noFill/></a:ln>`
	for _, c := range []struct {
		name  string
		sh    model.Shape
		holds string
	}{
		{"a text box", model.Shape{Kind: model.TextBoxShape}, `</a:prstGeom><a:noFill/></p:spPr>`},
		{"a picture", model.Shape{Kind: model.PictureShape}, `</a:prstGeom></p:spPr>`},
		{"a shape", model.Shape{Kind: model.DrawnShape, Filling: red}, `</a:prstGeom>` + fill + line + `</p:spPr>`},
		{"a line", model.Shape{Kind: model.LineShape, Filling: red, HasLine: true, Line: 0xFF0000, LineWidth: 9}, `</a:prstGeom><a:ln w="9">` + fill},
		{"WordArt", model.Shape{Kind: model.TextBoxShape, Text: model.TextFrame{Warp: model.TextWarp{Preset: "textWave1"}}, Effects: model.Effects{ThreeD: model.ThreeD{Depth: 5}}},
			`</a:prstGeom><a:noFill/></p:spPr>`},
	} {
		if got := outOf(t, func(x *xmlx.Writer) { WriteShapeProperties(x, "p:spPr", &c.sh, "") }); !strings.HasPrefix(got, `<p:spPr><a:xfrm>`) || !strings.Contains(got, c.holds) {
			t.Errorf("%s is written %s, without %s", c.name, got, c.holds)
		}
	}
}
