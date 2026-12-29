package dml

import (
	"encoding/xml"
	"maps"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// themeOf reads the theme part s, of colors named by colorMap.
func themeOf(t *testing.T, s string, colorMap ColorMap) *Theme {
	t.Helper()
	x := xmlx.NewReader(strings.NewReader(s))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	th := NewTheme()
	if err := th.Read(x, colorMap); err != nil {
		t.Fatal(err)
	}
	return th
}

// The theme part of a file has the colors and the fonts of its theme.
func TestThemeXML(t *testing.T) {
	t.Parallel()

	own := model.Theme{
		Colors: [...]model.Color{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
		Fonts:  [...]string{"A&B", "East", "", "Body", "", "Complex"},
	}
	none := own
	none.Fonts[model.HeadingFont], none.Fonts[model.BodyFont] = "", ""
	calibri := none
	calibri.Fonts[model.HeadingFont], calibri.Fonts[model.BodyFont] = "Calibri Light", "Calibri"
	for _, tt := range []struct{ th, want *model.Theme }{{nil, &model.DefaultTheme}, {&own, &own}, {&none, &calibri}} {
		if got := themeOf(t, ThemeXML(tt.th, DefaultColorMap), DefaultColorMap).Model(); got != *tt.want {
			t.Errorf("read %+v, want %+v", got, *tt.want)
		}
	}
	if !strings.Contains(ThemeXML(nil, DefaultColorMap), `<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1>`) {
		t.Error("the default theme has not the colors of windows")
	}
}

// testTheme is a theme of few colors.
const testTheme = `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements>` +
	`<a:clrScheme name="C"><a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window"/></a:lt1>` +
	`<a:accent1><a:srgbClr val="4472C4"/></a:accent1><a:accent2><a:srgbClr val="C00000"/></a:accent2></a:clrScheme>` +
	`<a:fontScheme name="F"><a:majorFont><a:latin typeface="Head"/><a:ea typeface="HeadEA"/><a:cs typeface="HeadCS"/></a:majorFont>` +
	`<a:minorFont><a:latin typeface="Body"/></a:minorFont></a:fontScheme>` +
	`<a:fmtScheme name="S"><a:lnStyleLst><a:ln w="6350"/><a:ln w="12700"/></a:lnStyleLst></a:fmtScheme></a:themeElements></a:theme>`

// colorOf returns the color of the element s with th.
func colorOf(t *testing.T, th *Theme, s string) (c model.Color, ok bool) {
	t.Helper()
	x := xmlx.NewReader(strings.NewReader(`<r xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` + s + `</r>`))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := x.Children(func(se xml.StartElement) error {
		c, ok = th.Color(x, se)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return c, ok
}

func TestTheme(t *testing.T) {
	t.Parallel()

	th := themeOf(t, testTheme, DefaultColorMap)
	want := model.DefaultTheme // where the part says nothing
	want.Colors[model.Accent2], want.Fonts = 0xC00000, [...]string{"Head", "HeadEA", "HeadCS", "Body", "", ""}
	if got := th.Model(); got != want {
		t.Errorf("read %+v, want %+v", got, want)
	}
	link := func(rgb model.Color, to model.ThemeColor, change model.ColorChange, amount int) model.Color {
		return rgb.Linked(model.ColorLink{To: to, Change: change, Amount: amount})
	}
	for _, c := range []struct {
		xml  string
		want model.Color
	}{
		{`<a:schemeClr val="accent1"/>`, link(0x4472C4, model.Accent1, 0, 0)},
		{`<a:schemeClr val="tx1"/>`, link(0x000000, model.Text1, 0, 0)},
		{`<a:schemeClr val="dk1"/>`, link(0x000000, model.Text1, 0, 0)},
		{`<a:schemeClr val="bg1"/>`, link(0xFFFFFF, model.Background1, 0, 0)},
		{`<a:schemeClr val="accent2"/>`, link(0xC00000, model.Accent2, 0, 0)},
		{`<a:schemeClr val="accent3"/>`, link(0xA5A5A5, model.Accent3, 0, 0)}, // which the part lacks
		{`<a:schemeClr val="accent1"><a:shade val="50000"/></a:schemeClr>`, link(0x2F528F, model.Accent1, model.Shaded, 50000)},
		{`<a:schemeClr val="accent1"><a:tint val="50000"/></a:schemeClr>`, link(0xC0C9E4, model.Accent1, model.Tinted, 50000)},
		{`<a:schemeClr val="bg1"><a:lumMod val="50000"/></a:schemeClr>`, link(0x808080, model.Background1, model.Darker, 50000)},
		{`<a:schemeClr val="accent1"><a:lumMod val="60000"/><a:lumOff val="40000"/></a:schemeClr>`, link(0x8FAADC, model.Accent1, model.Lighter, 40000)},
		{`<a:schemeClr val="accent1"><a:alpha val="50000"/><a:lumMod val="75000"/></a:schemeClr>`, link(0x2F5597, model.Accent1, model.Darker, 25000)},
		{`<a:schemeClr val="accent1"><a:lumMod val="100000"/></a:schemeClr>`, link(0x4472C4, model.Accent1, 0, 0)},
		{`<a:schemeClr val="accent1"><a:tint val="100000"/></a:schemeClr>`, link(0x4472C4, model.Accent1, 0, 0)},
		// What the model has no change for stays as it shows.
		{`<a:schemeClr val="accent1"><a:lumMod val="110000"/></a:schemeClr>`, 0x5881CA},
		{`<a:srgbClr val="FF8000"><a:hueMod val="200000"/></a:srgbClr>`, 0xFEFF00},
		{`<a:srgbClr val="0000FF"><a:hueMod val="200000"/></a:srgbClr>`, 0x00FF00},
		{`<a:srgbClr val="0000FF"><a:hueMod val="-50000"/></a:srgbClr>`, 0xFF0000},
		{`<a:schemeClr val="accent1"><a:lumMod val="60000"/><a:lumOff val="20000"/></a:schemeClr>`, 0x4170C3},
		{`<a:schemeClr val="accent1"><a:lumOff val="40000"/></a:schemeClr>`, 0xDFE7F5},
		{`<a:schemeClr val="accent1"><a:lumMod val="60000"/><a:lumOff val="40000"/><a:lumOff val="40000"/></a:schemeClr>`, 0xFFFFFF},
		{`<a:schemeClr val="accent1"><a:lumMod val="75000"/><a:lumMod val="75000"/></a:schemeClr>`, 0x243F71},
		{`<a:schemeClr val="accent1"><a:tint val="50000"/><a:satMod val="150000"/></a:schemeClr>`, 0xB7C4ED},
		{`<a:schemeClr val="accent1"><a:satMod val="50000"/></a:schemeClr>`, 0x647BA4},
		{`<a:srgbClr val="4F81BD"><a:tint val="44500"/><a:satMod val="160000"/></a:srgbClr>`, 0xC2D1ED}, // LibreOffice, which rounds as it goes, C1D1EC
		{`<a:srgbClr val="4472C4"><a:lumMod val="75000"/></a:srgbClr>`, 0x2F5597},
		{`<a:prstClr val="red"/>`, 0xFF0000},
		{`<a:scrgbClr r="100000" g="0" b="0"/>`, 0xFF0000},
	} {
		if got, ok := colorOf(t, th, c.xml); !ok || got != c.want {
			t.Errorf("%s: %s linked by %x, %v; want %s by %x", c.xml, got.Hex(), got>>24, ok, c.want.Hex(), c.want>>24)
		}
	}
	odd := themeOf(t, strings.Replace(testTheme, `<a:srgbClr val="4472C4"/>`, `<a:schemeClr val="accent2"/>`, 1), DefaultColorMap).Model()
	if c := odd.Colors[model.Accent1]; c != 0xED7D31 { // that of the default theme, and no link
		t.Errorf("a color of the scheme that names another is %x", c)
	}
	for _, s := range []string{`<a:schemeClr val="accent7"/>`, `<a:schemeClr val="phClr"/>`, `<a:srgbClr val="1000000"/>`, `<a:sysClr val="menu"/>`, `<a:prstClr val="?"/>`, `<a:other/>`} {
		if got, ok := colorOf(t, th, s); ok {
			t.Errorf("%s is %s", s, got.Hex())
		}
	}
}

// A theme whose background is darker than its text has the dark color of the
// scheme there, pair by pair: it reads the same through its map.
func TestMapOf(t *testing.T) {
	t.Parallel()

	dark := model.DefaultTheme
	dark.Colors[model.Background1], dark.Colors[model.Text1] = 0x1F2937, 0xFFFFFF
	darker := dark
	darker.Colors[model.Background2], darker.Colors[model.Text2], darker.Colors[model.Accent1] = 0x44546A, 0xE7E6E6, 0xFFFFFF
	even := model.DefaultTheme
	even.Colors[model.Background1] = 0
	for _, tt := range []struct {
		th        *model.Theme
		of, holds string // the names of the first four colors, and what the part holds
	}{
		{nil, "lt1 dk1 lt2 dk2", `<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1><a:dk2><a:srgbClr val="44546A"/>`},
		{&dark, "dk1 lt1 lt2 dk2", `<a:dk1><a:srgbClr val="1F2937"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1><a:dk2><a:srgbClr val="44546A"/>`},
		{&darker, "dk1 lt1 dk2 lt2", `<a:dk2><a:srgbClr val="44546A"/></a:dk2><a:lt2><a:srgbClr val="E7E6E6"/></a:lt2><a:accent1><a:srgbClr val="FFFFFF"/></a:accent1>`},
		{&even, "lt1 dk1 lt2 dk2", `<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:srgbClr val="000000"/></a:lt1><a:dk2><a:srgbClr val="44546A"/>`},
	} {
		m := MapOf(tt.th)
		if got := strings.Join([]string{m["bg1"], m["tx1"], m["bg2"], m["tx2"]}, " "); got != tt.of || len(m) != len(DefaultColorMap) || m["accent1"] != "accent1" {
			t.Errorf("the map is %v, want %s", m, tt.of)
		}
		part := ThemeXML(tt.th, m)
		if got := themeOf(t, part, m).Model(); got != *tt.th.OrDefault() {
			t.Errorf("read %x, want %x", got.Colors, tt.th.OrDefault().Colors)
		}
		if !strings.Contains(part, tt.holds) {
			t.Errorf("the part does not hold %s:\n%s", tt.holds, part)
		}
	}
	if DefaultColorMap["bg1"] != "lt1" {
		t.Error("the default map changed")
	}
}

// A color map gives the names of shapes the colors of others, whatever their
// order, and a name of the scheme is linked to what shapes call it.
func TestColorMap(t *testing.T) {
	t.Parallel()

	colorMap := maps.Clone(DefaultColorMap)
	colorMap["bg1"], colorMap["tx1"] = "dk1", "lt1"
	colorMap["accent1"], colorMap["accent2"] = "accent2", "accent1"
	colorMap["tx2"] = "lt1" // no name for dk2
	th := themeOf(t, ThemeXML(nil, DefaultColorMap), colorMap)
	file := th.Model()
	want := model.DefaultTheme
	want.Colors[model.Background1], want.Colors[model.Text1], want.Colors[model.Text2] = 0, 0xFFFFFF, 0xFFFFFF
	want.Colors[model.Accent1], want.Colors[model.Accent2] = 0xED7D31, 0x4472C4
	if file != want {
		t.Errorf("the file has the colors %x, want %x", file.Colors, want.Colors)
	}
	if c, ok := th.Named("tx1"); !ok || c != file.At(model.Text1) {
		t.Errorf("the text is named %x, %t", c, ok)
	}
	if c, ok := th.Named("phClr"); ok {
		t.Errorf("the color of a style is named %x", c)
	}
	for name, want := range map[string]model.Color{
		"bg1": file.At(model.Background1), "dk1": file.At(model.Background1), "tx1": file.At(model.Text1), "lt2": file.At(model.Background2),
		"accent1": file.At(model.Accent1), "accent2": file.At(model.Accent2), "accent3": file.At(model.Accent3), "dk2": 0x44546A,
	} {
		if got, _ := colorOf(t, th, `<a:schemeClr val="`+name+`"/>`); got != want {
			t.Errorf("%s is %x, want %x", name, got, want)
		}
	}
}

// A color is written as it is linked, and read back so.
func TestWriteColor(t *testing.T) {
	t.Parallel()

	var file *model.Theme
	th := NewTheme()
	accent := file.At(model.Accent1)
	for _, tt := range []struct {
		c            model.Color
		transparency float64
		want         string
	}{
		{0x4472C4, 0, `<a:srgbClr val="4472C4"/>`},
		{0x4472C4, 0.5, `<a:srgbClr val="4472C4"><a:alpha val="50000"/></a:srgbClr>`},
		{accent, 0, `<a:schemeClr val="accent1"/>`},
		{file.At(model.Background1), 0, `<a:schemeClr val="bg1"/>`},
		{file.At(model.FollowedHyperlinkColor), 0, `<a:schemeClr val="folHlink"/>`},
		{accent.Vary(0.4), 0.25, `<a:schemeClr val="accent1"><a:lumMod val="60000"/><a:lumOff val="40000"/><a:alpha val="75000"/></a:schemeClr>`},
		{accent.Vary(-0.25), 0, `<a:schemeClr val="accent1"><a:lumMod val="75000"/></a:schemeClr>`},
		{accent.Changed(model.Tinted, 40000), 0, `<a:schemeClr val="accent1"><a:tint val="40000"/></a:schemeClr>`},
		{accent.Changed(model.Shaded, 50000), 0, `<a:schemeClr val="accent1"><a:shade val="50000"/></a:schemeClr>`},
	} {
		var b strings.Builder
		x := xmlx.NewWriter(&b)
		writeColor(x, tt.c, tt.transparency)
		if err := x.Flush(); err != nil || b.String() != tt.want {
			t.Errorf("%x: %s, %v; want %s", tt.c, b.String(), err, tt.want)
		}
		if got, ok := colorOf(t, th, b.String()); !ok || got != tt.c {
			t.Errorf("%s is read %x, want %x", b.String(), got, tt.c)
		}
	}
}

// A theme part changed keeps all but the colors and the fonts that differ,
// whatever its prefix.
func TestChangeTheme(t *testing.T) {
	t.Parallel()

	from := ThemeOf([]byte(testTheme), DefaultColorMap).Model()
	to := from
	to.Colors[model.Text1], to.Colors[model.Accent2] = 0x112233, from.At(model.Accent1)
	to.Fonts[model.HeadingEastAsianFont], to.Fonts[model.BodyFont] = "A&B", "Verdana"
	want := strings.NewReplacer(`<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1>`, `<a:dk1><a:srgbClr val="112233"/></a:dk1>`,
		`<a:accent2><a:srgbClr val="C00000"/></a:accent2>`, `<a:accent2><a:srgbClr val="4472C4"/></a:accent2>`,
		`<a:ea typeface="HeadEA"/>`, `<a:ea typeface="A&amp;B"/>`, `<a:latin typeface="Body"/>`, `<a:latin typeface="Verdana"/>`)
	if got := string(ChangeTheme([]byte(testTheme), DefaultColorMap, from, to)); got != want.Replace(testTheme) {
		t.Errorf("the theme becomes\n%s\nwant\n%s", got, want.Replace(testTheme))
	}
	bare := strings.NewReplacer("xmlns:a=", "xmlns=", "<a:", "<", "</a:", "</")
	if got := string(ChangeTheme([]byte(bare.Replace(testTheme)), DefaultColorMap, from, to)); got != bare.Replace(want.Replace(testTheme)) {
		t.Errorf("without a prefix, the theme becomes\n%s", got)
	}

	// The map of the colors says which one a name changes; what a part lacks,
	// it does not get.
	colorMap := maps.Clone(DefaultColorMap)
	colorMap["bg1"], colorMap["tx1"] = "dk1", "lt1"
	mapped := ThemeOf([]byte(testTheme), colorMap).Model()
	to = mapped
	to.Colors[model.Background1], to.Colors[model.Accent3], to.Fonts[model.BodyComplexFont] = 0x112233, 0x445566, "Arial"
	if got, want := string(ChangeTheme([]byte(testTheme), colorMap, mapped, to)), strings.Replace(testTheme, `<a:sysClr val="windowText" lastClr="000000"/>`, `<a:srgbClr val="112233"/>`, 1); got != want {
		t.Errorf("by its map, the theme becomes\n%s\nwant\n%s", got, want)
	}
	to = from
	to.Fonts[model.HeadingFont] = "Georgia"
	if none := `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"/>`; string(ChangeTheme([]byte(none), DefaultColorMap, from, to)) != none {
		t.Error("a part without fonts changes")
	}
	if got := ThemeOf([]byte("<none"), DefaultColorMap).Model(); got != model.DefaultTheme {
		t.Errorf("a part that is no theme reads as %+v", got)
	}
}

// The parts kept of a file take the theme of its model in a copy, when it is
// another one.
func TestWithTheme(t *testing.T) {
	t.Parallel()

	const name = "word/theme/theme1.xml"
	own := ThemeOf([]byte(testTheme), DefaultColorMap).Model()
	o := &model.Original{Links: []model.OriginalLink{{Kind: "other", Target: "other.xml"}, {Kind: opc.RelTheme, Target: name}},
		Parts: []model.OriginalPart{{Name: "other.xml", Data: []byte(testTheme)}, {Name: "none.xml"}, {Name: name, Data: []byte(testTheme)}}}
	if got, has := WithTheme(o, &own); got != o || !has {
		t.Errorf("of the same theme, the parts are copied, or without a theme: %t", has)
	}
	if got, has := WithTheme(nil, &own); got != nil || has {
		t.Errorf("no parts have a theme: %+v", got)
	}
	without := &model.Original{Parts: o.Parts, Links: o.Links[:1]}
	if got, has := WithTheme(without, nil); got != without || has {
		t.Error("parts without a theme have one")
	}

	got, has := WithTheme(o, nil)
	if !has || got == o || ThemeOf(got.Parts[2].Data, DefaultColorMap).Model() != model.DefaultTheme {
		t.Errorf("the parts have the theme\n%s", got.Parts[2].Data)
	}
	if string(o.Parts[2].Data) != testTheme || string(got.Parts[0].Data) != testTheme {
		t.Error("the parts read change, or another part does")
	}

	// By the map of the colors that the part keeps.
	o.Parts[2].Props = map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2", "accent2": "accent2"}
	dark := ThemeOf([]byte(testTheme), o.Parts[2].Props).Model()
	dark.Colors[model.Background1] = 0x112233
	got, _ = WithTheme(o, &dark)
	if want := strings.Replace(testTheme, `<a:sysClr val="windowText" lastClr="000000"/>`, `<a:srgbClr val="112233"/>`, 1); string(got.Parts[2].Data) != want {
		t.Errorf("the theme becomes\n%s\nwant\n%s", got.Parts[2].Data, want)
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

// A color map swapped gives the texts the colors of the backgrounds, and follows a theme that
// becomes dark.
func TestSwappedColorMap(t *testing.T) {
	t.Parallel()

	swapped := DefaultColorMap.Swapped()
	want := maps.Clone(DefaultColorMap)
	want["bg1"], want["tx1"], want["bg2"], want["tx2"] = "dk1", "lt1", "dk2", "lt2"
	if !maps.Equal(swapped, want) || !maps.Equal(swapped.Swapped(), DefaultColorMap) || DefaultColorMap["bg1"] != "lt1" {
		t.Errorf("swapped, the map is %v", swapped)
	}
	if swapped.Key() == DefaultColorMap.Key() || swapped.Swapped().Key() != DefaultColorMap.Key() {
		t.Errorf("the keys of the maps are %q and %q", swapped.Key(), DefaultColorMap.Key())
	}

	light := &model.DefaultTheme
	dark := light.WithColor(model.Background1, 0x101010)
	dark.Colors[model.Text1] = 0xF0F0F0
	own := maps.Clone(DefaultColorMap)
	own["accent1"] = "accent2"
	want = maps.Clone(own)
	want["bg1"], want["tx1"] = "dk1", "lt1"
	if got := own.Following(light, &dark); !maps.Equal(got, want) {
		t.Errorf("of a theme that becomes dark, the map is %v", got)
	}
	if got := own.Following(light, light); !maps.Equal(got, own) {
		t.Errorf("of the same theme, the map is %v", got)
	}

	s := outOf(t, func(x *xmlx.Writer) { own.Write(x, "p:clrMap") })
	if s != `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent2" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` {
		t.Errorf("the map is written %s", s)
	}
}

// The part that overrides a theme has its colors and its fonts, which take the place of those
// of the other alone.
func TestOverride(t *testing.T) {
	t.Parallel()

	own := model.DefaultTheme.WithFonts("Georgia", "Verdana")
	own.Colors[model.Accent1] = 0x123456
	part := OverrideXML(&own, DefaultColorMap)
	th := ThemeOf([]byte(testTheme), DefaultColorMap)
	x := xmlx.NewReader(strings.NewReader(part))
	root, err := x.Root()
	if err != nil || root.Name != an("themeOverride") {
		t.Fatalf("the part is a %v, %v", root.Name, err)
	}
	if err := th.Override(x, DefaultColorMap); err != nil {
		t.Fatal(err)
	}
	if got := th.Model(); got != own {
		t.Errorf("overridden, the theme is %+v, not %+v", got, own)
	}
	if len(th.lineWidths) != 2 {
		t.Errorf("the styles of lines are %v", th.lineWidths)
	}
}

func TestRename(t *testing.T) {
	t.Parallel()

	for part, want := range map[string]string{
		`<?xml version="1.0"?><a:theme xmlns:a="x" name="Office &gt; Theme"><a:b name="c"/></a:theme>`: `<?xml version="1.0"?><a:theme xmlns:a="x" name="Kells &amp; co"><a:b name="c"/></a:theme>`,
		`<theme xmlns="x"/>`: `<theme xmlns="x" name="Kells &amp; co"/>`, `<a:themes name="b"/>`: `<a:themes name="b"/>`,
	} {
		if got := string(Rename([]byte(part), "Kells & co")); got != want {
			t.Errorf("%s becomes %s", part, got)
		}
	}
}
