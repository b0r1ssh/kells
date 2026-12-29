package dml

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TestStyleFills fills shapes with the fills of the format scheme their
// style picks, of its color: a gradient, which takes the line of an
// a:gradFill of no stops, a color changed, and none.
func TestStyleFills(t *testing.T) {
	t.Parallel()

	const ns = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	const theme = `<a:theme ` + ns + `><a:themeElements>` +
		`<a:clrScheme name="C"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:accent1><a:srgbClr val="4472C4"/></a:accent1></a:clrScheme>` +
		`<a:fmtScheme name="F"><a:fillStyleLst>` +
		`<a:solidFill><a:schemeClr val="phClr"><a:lumMod val="50000"/></a:schemeClr></a:solidFill>` +
		`<a:gradFill><a:gsLst><a:gs pos="0"><a:schemeClr val="phClr"><a:tint val="50000"/></a:schemeClr></a:gs>` +
		`<a:gs pos="100000"><a:schemeClr val="phClr"/></a:gs></a:gsLst><a:lin ang="5400000"/></a:gradFill>` +
		`<a:noFill/></a:fillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	th := NewTheme()
	x := xmlx.NewReader(strings.NewReader(theme))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := th.Read(x, DefaultColorMap); err != nil {
		t.Fatal(err)
	}
	read := func(props, style string) *model.Shape {
		t.Helper()
		sh := &model.Shape{Kind: model.DrawnShape}
		var look Look
		for _, part := range []string{props, style} {
			x := xmlx.NewReader(strings.NewReader(part))
			if _, err := x.Root(); err != nil {
				t.Fatal(err)
			}
			var err error
			if part == props {
				err = ReadShapeProperties(x, sh, &look, th)
			} else {
				err = ReadStyle(x, &look, th)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		look.Apply(sh, th)
		return sh
	}
	style := func(idx string) string {
		return `<p:style ` + ns + `><a:lnRef idx="0"><a:schemeClr val="accent1"/></a:lnRef><a:fillRef idx="` + idx +
			`"><a:schemeClr val="accent1"/></a:fillRef></p:style>`
	}
	const none = `<p:spPr ` + ns + `/>`
	accent := th.own.At(model.Accent1)
	light := accent.Changed(model.Tinted, 50000)
	gradient := &model.Gradient{Angle: model.FullTurn / 4, Stops: []model.GradientStop{{Position: 0, Color: light}, {Position: 1, Color: accent}}}
	if sh := read(none, style("2")); !sh.HasFill || !reflect.DeepEqual(sh.Gradient, gradient) || sh.Fill != light || light.RGB() != 0xC0C9E4 {
		t.Errorf("style gradient %+v, fill %06X", sh.Gradient, sh.Fill)
	}
	bare := `<p:spPr ` + ns + `><a:gradFill><a:lin ang="2700000"/></a:gradFill></p:spPr>`
	if sh := read(bare, style("2")); sh.Gradient == nil || sh.Gradient.Angle != 45*60000 || len(sh.Gradient.Stops) != 2 {
		t.Errorf("bare gradient %+v", sh.Gradient)
	}
	if sh := read(none, style("1")); !sh.HasFill || sh.Gradient != nil || sh.Fill != accent.Vary(-0.5) || sh.Fill.RGB() != 0x203864 {
		t.Errorf("style color %06X, gradient %+v", sh.Fill, sh.Gradient)
	}
	if sh := read(none, style("3")); sh.HasFill {
		t.Error("a fill of none fills")
	}
	if sh := read(none, style("9")); !sh.HasFill || sh.Fill != accent {
		t.Errorf("a style past the theme fills with %06X", sh.Fill)
	}
	if sh := read(bare, style("0")); sh.HasFill {
		t.Error("a bare gradient of no style fills")
	}
}
