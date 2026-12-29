package dml

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The theme of the files kells makes has the colors of model.DefaultTheme, and
// that of a workbook its own.
func TestThemeXML(t *testing.T) {
	t.Parallel()

	own := model.Theme{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	for _, tt := range []struct{ th, want *model.Theme }{{nil, &model.DefaultTheme}, {&own, &own}} {
		x := xmlx.NewReader(strings.NewReader(ThemeXML(tt.th, "A&B", "Body")))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		th := NewTheme()
		if err := th.Read(x); err != nil {
			t.Fatal(err)
		}
		if got := th.Workbook(); *got != *tt.want {
			t.Errorf("colors %06X, want %06X", *got, *tt.want)
		}
		if th.Font("+mj-lt") != "A&B" || th.Font("+mn-lt") != "Body" {
			t.Errorf("fonts %q and %q", th.Font("+mj-lt"), th.Font("+mn-lt"))
		}
	}
}

func TestTheme(t *testing.T) {
	t.Parallel()

	const theme = `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements>` +
		`<a:clrScheme name="C"><a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window"/></a:lt1>` +
		`<a:accent1><a:srgbClr val="4472C4"/></a:accent1></a:clrScheme>` +
		`<a:fontScheme name="F"><a:majorFont><a:latin typeface="Head"/><a:ea typeface="HeadEA"/><a:cs typeface="HeadCS"/></a:majorFont>` +
		`<a:minorFont><a:latin typeface="Body"/></a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="S"><a:lnStyleLst><a:ln w="6350"/><a:ln w="12700"/></a:lnStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	x := xmlx.NewReader(strings.NewReader(theme))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	th := NewTheme()
	if err := th.Read(x); err != nil {
		t.Fatal(err)
	}
	th.MapColors(DefaultColorMap)
	if th.Font("+mj-lt") != "Head" || th.Font("+mj-ea") != "HeadEA" || th.Font("+mj-cs") != "HeadCS" || th.Font("+mn-lt") != "Body" || th.Font("Arial") != "Arial" {
		t.Errorf("fonts %q %q %q %q", th.Font("+mj-lt"), th.Font("+mj-ea"), th.Font("+mj-cs"), th.Font("+mn-lt"))
	}
	for _, c := range []struct {
		xml  string
		want model.Color
	}{
		{`<a:schemeClr val="accent1"/>`, 0x4472C4},
		{`<a:schemeClr val="tx1"/>`, 0x000000},
		{`<a:schemeClr val="bg1"/>`, 0xFFFFFF},
		{`<a:schemeClr val="accent1"><a:shade val="50000"/></a:schemeClr>`, 0x2F528F},
		{`<a:schemeClr val="accent1"><a:tint val="50000"/></a:schemeClr>`, 0xC0C9E4},
		{`<a:schemeClr val="bg1"><a:lumMod val="50000"/></a:schemeClr>`, 0x808080},
		{`<a:srgbClr val="4F81BD"><a:tint val="44500"/><a:satMod val="160000"/></a:srgbClr>`, 0xC2D1ED}, // LibreOffice, which rounds as it goes, C1D1EC
		{`<a:prstClr val="red"/>`, 0xFF0000},
		{`<a:scrgbClr r="100000" g="0" b="0"/>`, 0xFF0000},
	} {
		x := xmlx.NewReader(strings.NewReader(`<r xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` + c.xml + `</r>`))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		var got model.Color
		var ok bool
		_ = x.Children(func(se xml.StartElement) error {
			got, ok = th.Color(x, se)
			return nil
		})
		if !ok || got != c.want {
			t.Errorf("%s: %06X, %v; want %06X", c.xml, uint32(got), ok, uint32(c.want))
		}
	}
}

func TestLookKind(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		geometry           string
		connector, textBox bool
		want               model.ShapeKind
		preset             string
	}{
		{"rect", false, false, model.DrawnShape, ""},
		{"rect", false, true, model.TextBoxShape, ""},
		{"", false, true, model.TextBoxShape, ""},
		{"ellipse", false, true, model.DrawnShape, "ellipse"},
		{"line", false, false, model.LineShape, ""},
		{"rect", true, false, model.LineShape, ""},
		{"star5", false, false, model.DrawnShape, "star5"},
		{"custom", false, false, model.DrawnShape, ""},
		{"notAPreset", false, false, model.DrawnShape, ""},
	} {
		l := Look{geometry: c.geometry}
		var sh model.Shape
		if l.SetKind(&sh, c.connector, c.textBox); sh.Kind != c.want || sh.Geometry.Preset != c.preset {
			t.Errorf("%q %v %v: %v %q, want %v %q", c.geometry, c.connector, c.textBox, sh.Kind, sh.Geometry.Preset, c.want, c.preset)
		}
	}
}
