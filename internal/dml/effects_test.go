package dml

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TestEffects reads the shadows of shapes: of their own, turned with them
// unless rotWithShape is off, in perspective, inner, and of the style of
// the theme, in its color.
func TestEffects(t *testing.T) {
	t.Parallel()

	const ns = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	const theme = `<a:theme ` + ns + `><a:themeElements>` +
		`<a:clrScheme name="C"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:accent1><a:srgbClr val="4472C4"/></a:accent1></a:clrScheme>` +
		`<a:fmtScheme name="F"><a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle>` +
		`<a:effectStyle><a:effectLst><a:outerShdw blurRad="40000" dist="23000" dir="5400000" rotWithShape="0">` +
		`<a:schemeClr val="phClr"><a:alpha val="35000"/></a:schemeClr></a:outerShdw></a:effectLst></a:effectStyle>` +
		`</a:effectStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	th := NewTheme()
	x := xmlx.NewReader(strings.NewReader(theme))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := th.Read(x, DefaultColorMap); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, xml string
		want      model.Shadow
	}{
		{"turned with the shape", `<p:spPr ` + ns + `><a:xfrm rot="5400000"/><a:effectLst><a:outerShdw blurRad="50800" dist="38100" dir="2700000">` +
			`<a:prstClr val="black"><a:alpha val="40000"/></a:prstClr></a:outerShdw></a:effectLst></p:spPr>`,
			model.Shadow{Kind: model.OuterShadow, Transparency: 0.6, Blur: 50800, Distance: 38100, Angle: 135 * 60000, ScaleX: 1, ScaleY: 1}},
		{"in perspective", `<p:spPr ` + ns + `><a:xfrm rot="5400000"/><a:effectLst><a:outerShdw blurRad="76200" dist="12700" dir="8100000" ` +
			`sy="23000" kx="-1200000" algn="br" rotWithShape="0"><a:srgbClr val="1F4E79"/></a:outerShdw></a:effectLst></p:spPr>`,
			model.Shadow{Kind: model.OuterShadow, Color: 0x1F4E79, Blur: 76200, Distance: 12700, Angle: 135 * 60000,
				ScaleX: 1, ScaleY: 0.23, SkewX: -1200000, Align: model.BottomRightPoint}},
		{"inner", `<p:spPr ` + ns + `><a:effectLst><a:innerShdw blurRad="63500" dist="50800" dir="13500000">` +
			`<a:schemeClr val="accent1"/></a:innerShdw></a:effectLst></p:spPr>`,
			model.Shadow{Kind: model.InnerShadow, Color: th.own.At(model.Accent1), Blur: 63500, Distance: 50800, Angle: 225 * 60000, ScaleX: 1, ScaleY: 1}},
		{"of the style", `<p:sp ` + ns + `><p:spPr/><p:style><a:effectRef idx="2"><a:schemeClr val="accent1"/></a:effectRef></p:style></p:sp>`,
			model.Shadow{Kind: model.OuterShadow, Color: th.own.At(model.Accent1), Transparency: 0.65, Blur: 40000, Distance: 23000, Angle: 90 * 60000, ScaleX: 1, ScaleY: 1}},
		{"none of the style", `<p:sp ` + ns + `><p:spPr/><p:style><a:effectRef idx="1"><a:schemeClr val="accent1"/></a:effectRef></p:style></p:sp>`,
			model.Shadow{}},
	} {
		x := xmlx.NewReader(strings.NewReader(tt.xml))
		root, err := x.Root()
		if err != nil {
			t.Fatal(err)
		}
		sh := &model.Shape{Kind: model.DrawnShape}
		var look Look
		if root.Name.Local == "sp" {
			err = x.Children(func(se xml.StartElement) error {
				if se.Name.Local == "style" {
					return ReadStyle(x, &look, th)
				}
				return ReadShapeProperties(x, sh, &look, th)
			})
		} else {
			err = ReadShapeProperties(x, sh, &look, th)
		}
		if err != nil {
			t.Fatal(err)
		}
		look.Apply(sh, th)
		if sh.Shadow != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, sh.Shadow, tt.want)
		}
	}
}

// TestGlowAndReflection reads a glow, a reflection as PowerPoint writes
// those of its menu, and soft edges.
func TestGlowAndReflection(t *testing.T) {
	t.Parallel()

	const spPr = `<p:spPr xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:effectLst><a:glow rad="139700"><a:srgbClr val="FFC000"><a:alpha val="40000"/></a:srgbClr></a:glow>` +
		`<a:reflection blurRad="6350" stA="52000" endA="300" endPos="35000" dir="5400000" sy="-100000" algn="bl" rotWithShape="0"/>` +
		`<a:softEdge rad="31750"/></a:effectLst></p:spPr>`
	x := xmlx.NewReader(strings.NewReader(spPr))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	sh := &model.Shape{Kind: model.DrawnShape}
	var look Look
	if err := ReadShapeProperties(x, sh, &look, NewTheme()); err != nil {
		t.Fatal(err)
	}
	look.Apply(sh, NewTheme())
	want := model.Effects{Glow: model.Glow{Radius: 139700, Color: 0xFFC000, Transparency: 0.6}, SoftEdges: 31750,
		Reflection: model.Reflection{Size: 0.35, Transparency: 0.48, Blur: 6350}}
	if sh.Effects != want {
		t.Errorf("%+v, want %+v", sh.Effects, want)
	}
}

// TestStyleThreeD gives a shape the 3D look of the effect style of its
// theme, its contour of the color of the style, even when the shape has
// effects of its own, but not when it has a 3D look of its own.
func TestStyleThreeD(t *testing.T) {
	t.Parallel()

	const ns = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	const theme = `<a:theme ` + ns + `><a:themeElements>` +
		`<a:clrScheme name="C"><a:dk1><a:srgbClr val="000000"/></a:dk1><a:accent1><a:srgbClr val="4472C4"/></a:accent1></a:clrScheme>` +
		`<a:fmtScheme name="F"><a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/>` +
		`<a:scene3d><a:camera prst="orthographicFront"/><a:lightRig rig="twoPt" dir="t"><a:rot lat="0" lon="0" rev="7800000"/></a:lightRig></a:scene3d>` +
		`<a:sp3d contourW="6350"><a:bevelT w="50800" h="16510"/><a:contourClr><a:schemeClr val="phClr"><a:shade val="50000"/></a:schemeClr></a:contourClr></a:sp3d>` +
		`</a:effectStyle></a:effectStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	th := NewTheme()
	x := xmlx.NewReader(strings.NewReader(theme))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := th.Read(x, DefaultColorMap); err != nil {
		t.Fatal(err)
	}
	styled := model.ThreeD{LightRig: "twoPt", LightRotation: model.Some(model.Rotation3D{Revolution: 7800000}), Contour: 6350,
		ContourColor: model.Some(th.own.At(model.Accent1).Changed(model.Shaded, 50000)), BevelTop: model.Bevel{Kind: "circle", Width: 50800, Height: 16510}}
	style := `<p:style><a:effectRef idx="2"><a:schemeClr val="accent1"/></a:effectRef></p:style>`
	for _, tt := range []struct {
		name, spPr string
		want       model.ThreeD
	}{
		{"of the style", `<p:spPr/>`, styled},
		{"effects of its own", `<p:spPr><a:effectLst><a:softEdge rad="12700"/></a:effectLst></p:spPr>`, styled},
		{"of its own", `<p:spPr><a:sp3d prstMaterial="metal"/></p:spPr>`, model.ThreeD{Material: "metal"}},
	} {
		x := xmlx.NewReader(strings.NewReader(`<p:sp ` + ns + `>` + tt.spPr + style + `</p:sp>`))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		sh := &model.Shape{Kind: model.DrawnShape}
		var look Look
		err := x.Children(func(se xml.StartElement) error {
			if se.Name.Local == "style" {
				return ReadStyle(x, &look, th)
			}
			return ReadShapeProperties(x, sh, &look, th)
		})
		if err != nil {
			t.Fatal(err)
		}
		look.Apply(sh, th)
		if sh.ThreeD != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, sh.ThreeD, tt.want)
		}
	}
}
