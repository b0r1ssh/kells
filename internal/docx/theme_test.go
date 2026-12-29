package docx

import (
	"bytes"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// partsOf returns the parts of the file d is written in, by name.
func partsOf(t *testing.T, d *model.Document) map[string]string {
	t.Helper()

	var b bytes.Buffer
	if err := (Codec{}).Write(&b, d, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.Files() {
		data, err := zr.ReadFile(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(data)
	}
	return parts
}

// documentOf returns the document of the file of parts.
func documentOf(t *testing.T, parts map[string]string) *model.Document {
	t.Helper()

	var b bytes.Buffer
	w := zipx.NewWriter(&b)
	for name, data := range parts {
		if err := w.Stored(name, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// change replaces, in the part called name, each old by the new after it.
func change(t *testing.T, parts map[string]string, name string, oldnew ...string) {
	t.Helper()
	for i := 0; i < len(oldnew); i += 2 {
		if strings.Count(parts[name], oldnew[i]) != 1 {
			t.Fatalf("%s does not hold %q once:\n%s", name, oldnew[i], parts[name])
		}
		parts[name] = strings.Replace(parts[name], oldnew[i], oldnew[i+1], 1)
	}
}

// holds checks that the part called name holds each of wants, in order.
func holds(t *testing.T, parts map[string]string, name string, wants ...string) {
	t.Helper()
	rest := parts[name]
	for _, w := range wants {
		var ok bool
		if _, rest, ok = strings.Cut(rest, w); !ok {
			t.Errorf("%s lacks, or has out of order,\n%s\nin\n%s", name, w, parts[name])
			return
		}
	}
}

// firstRun returns the format of the first run of d.
func firstRun(t *testing.T, d *model.Document) model.RunFormat {
	t.Helper()
	p, ok := d.Body[0].(*model.Paragraph)
	if !ok || len(p.Runs) == 0 {
		t.Fatalf("the document starts with %+v", d.Body[0])
	}
	return p.Runs[0].Format
}

// The fills behind the pages, and the shapes that older versions of Word draw,
// have the links of VML.
func TestThemeLinksOfVML(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	light, dark, other := th.At(model.Accent1).Vary(0.6), th.At(model.Accent1).Vary(-0.25), th.At(model.Accent4)
	stops := func(cs ...model.Color) *model.Gradient {
		g := &model.Gradient{Angle: 90 * 60000}
		for i, c := range cs {
			g.Stops = append(g.Stops, model.GradientStop{Position: float64(i) / float64(len(cs)-1), Color: c})
		}
		return g
	}
	for name, tt := range map[string]struct {
		fill, want model.Filling
		holds      []string
	}{
		"a gradient": {model.Filling{HasFill: true, Fill: light, Gradient: stops(light, dark)}, model.Filling{HasFill: true, Fill: light, Gradient: stops(light, dark)},
			[]string{`w:themeColor="accent1" w:themeTint="66"`, `fillcolor="#2F5597 [2404]"`, `<v:fill color2="#B4C7E7 [1300]" type="gradient"/>`}},
		"a gradient of three colors": {model.Filling{HasFill: true, Fill: light, Gradient: stops(light, other, dark)}, model.Filling{HasFill: true, Fill: light, Gradient: stops(light, other.RGB(), dark)},
			[]string{`fillcolor="#2F5597 [2404]"`, `color2="#B4C7E7 [1300]" colors="0 #2F5597;0.5 #FFC000;1 #B4C7E7"`}},
		"a pattern": {model.Filling{HasFill: true, Fill: dark, Pattern: &model.PatternFill{Pattern: model.Percent25Pattern, Foreground: dark, Background: other}},
			model.Filling{HasFill: true, Fill: dark, Pattern: &model.PatternFill{Pattern: model.Percent25Pattern, Foreground: dark, Background: other}},
			[]string{`fillcolor="#2F5597 [2404]"`, `color2="#FFC000 [3207]" type="pattern"`}},
	} {
		parts := partsOf(t, &model.Document{Background: tt.fill})
		holds(t, parts, documentName, tt.holds...)
		if got := documentOf(t, parts).Background; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s reads as %+v, want %+v", name, got, tt.want)
		}
	}

	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "x"}}}}})
	change(t, parts, documentName, `<w:t>x</w:t>`, `<w:pict xmlns:v="urn:schemas-microsoft-com:vml"><v:rect style="width:100pt;height:50pt" fillcolor="#4472c4 [3204]" strokecolor="#1f3763 [1604]" strokeweight="1pt"><v:shadow color="#ffc000 [3207]"/></v:rect></w:pict>`)
	p, _ := documentOf(t, parts).Body[0].(*model.Paragraph)
	if len(p.Runs) != 1 || p.Runs[0].Shape == nil {
		t.Fatalf("no shape in %+v", p)
	}
	sh := p.Runs[0].Shape
	if line := model.Color(0x1F3763).Linked(model.ColorLink{To: model.Accent1, Change: model.Darker, Amount: 50000}); sh.Fill != th.At(model.Accent1) || sh.Line != line || sh.Shadow.Color != other {
		t.Errorf("the shape is filled with %x, outlined with %x, over a shadow of %x", sh.Fill, sh.Line, sh.Shadow.Color)
	}
}

// Text, borders, fills and the background of the pages stay linked to the
// theme, as Word links them, with its fonts.
func TestThemeLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	f := model.RunFormat{Font: "+mj-lt", EastAsianFont: "+mn-ea", ComplexFont: "+mj-cs", Color: model.Some(th.At(model.Accent1).Vary(-0.25)), Highlight: model.Some(th.At(model.Text2).Vary(0.8))}
	cell := model.TableCell{Fill: model.FillOf(model.Some(th.At(model.Accent6).Vary(0.4))), Top: model.Some(model.Border{Style: model.BorderThin, Color: th.At(model.Text1).Vary(0.5)})}
	d := &model.Document{Body: []model.Block{
		&model.Paragraph{Runs: []*model.Run{{Text: "a", Format: f}, {Text: "b", Format: model.RunFormat{Color: model.Some(th.At(model.Accent1).Changed(model.Shaded, 50000))}}}},
		&model.Table{Cells: [][]model.TableCell{{cell}}},
	}, Background: model.Filling{HasFill: true, Fill: th.At(model.Background2)}}
	parts := partsOf(t, d)
	holds(t, parts, documentName, `<w:background w:color="E7E6E6" w:themeColor="background2"/>`,
		`<w:rFonts w:asciiTheme="majorHAnsi" w:hAnsiTheme="majorHAnsi" w:eastAsiaTheme="minorEastAsia" w:cstheme="majorBidi"/>`,
		`<w:color w:val="2F5597" w:themeColor="accent1" w:themeShade="BF"/>`,
		`<w:shd w:val="clear" w:color="auto" w:fill="D6DCE5" w:themeFill="text2" w:themeFillTint="33"/>`,
		`<w:color w:val="2F528F"/>`, // Word has no such variant
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="808080" w:themeColor="text1" w:themeTint="80"/>`,
		`w:fill="A9D18E" w:themeFill="accent6" w:themeFillTint="99"/>`)
	holds(t, parts, "word/_rels/document.xml.rels", `Target="theme/theme1.xml"`)
	holds(t, parts, "word/settings.xml", `<w:clrSchemeMapping w:bg1="light1" w:t1="dark1" w:bg2="light2" w:t2="dark2"`)
	holds(t, parts, themeName, `<a:accent1><a:srgbClr val="4472C4"/>`)

	got := documentOf(t, parts)
	if got.Theme != nil {
		t.Errorf("the default theme reads as %+v", got.Theme)
	}
	if r := firstRun(t, got); r != f {
		t.Errorf("the text reads as %+v, want %+v", r, f)
	}
	if !reflect.DeepEqual(got.Background, d.Background) {
		t.Errorf("the background reads as %+v, want %+v", got.Background, d.Background)
	}
	tbl, ok := got.Body[1].(*model.Table)
	if !ok || tbl.Cells[0][0].Fill != cell.Fill || tbl.Cells[0][0].Top != cell.Top {
		t.Errorf("the cell reads as %+v, want %+v", got.Body[1], cell)
	}

	// A solid pattern is all of its front color.
	change(t, parts, documentName, `<w:shd w:val="clear" w:color="auto" w:fill="D6DCE5" w:themeFill="text2" w:themeFillTint="33"/>`,
		`<w:shd w:val="solid" w:color="D6DCE5" w:themeColor="text2" w:themeTint="33" w:fill="auto"/>`)
	if h := firstRun(t, documentOf(t, parts)).Highlight; h != f.Highlight {
		t.Errorf("a solid shade reads as %+v, want %+v", h, f.Highlight)
	}
}

// What a color of Word links to, and what it shows, by its attributes.
func TestReadThemeColor(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	const color = `<w:color w:val="C00000"/>`
	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "a", Format: model.RunFormat{Color: model.Some(model.Color(0xC00000))}}}}}})
	for _, tt := range []struct {
		name, color string
		want        model.Opt[model.Color]
	}{
		{"accent", `<w:color w:val="4472C4" w:themeColor="accent1"/>`, model.Some(th.At(model.Accent1))},
		{"as Word rounds it", `<w:color w:val="2F5496" w:themeColor="accent1" w:themeShade="BF"/>`,
			model.Some(model.Color(0x2F5496).Linked(model.ColorLink{To: model.Accent1, Change: model.Darker, Amount: 25000}))},
		{"of no whole percentage", `<w:color w:val="auto" w:themeColor="accent1" w:themeTint="EE"/>`,
			model.Some(th.At(model.Accent1).Changed(model.Lighter, 6667))},
		{"of another theme", `<w:color w:val="112233" w:themeColor="hyperlink"/>`, model.Some(th.At(model.HyperlinkColor))},
		{"automatic", `<w:color w:val="auto" w:themeColor="text1" w:themeTint="80"/>`, model.Some(th.At(model.Text1).Vary(0.5))},
		{"by its name in the scheme", `<w:color w:val="44546A" w:themeColor="dark2"/>`, model.Some(th.At(model.Text2))},
		{"none", `<w:color w:val="112233" w:themeColor="none"/>`, model.Some(model.Color(0x112233))},
		{"twice changed", `<w:color w:val="auto" w:themeColor="accent2" w:themeTint="80" w:themeShade="80"/>`,
			model.Some(th.At(model.Accent2).Changed(model.Lighter, 50000).Changed(model.Darker, 50000))},
		{"without any", `<w:color w:val="auto"/>`, model.Opt[model.Color]{}},
	} {
		own := maps.Clone(parts)
		change(t, own, documentName, color, tt.color)
		if got := firstRun(t, documentOf(t, own)).Color; got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}

	// Without a theme part, what the color says it shows.
	change(t, parts, documentName, color, `<w:color w:val="112233" w:themeColor="accent1"/>`)
	delete(parts, themeName)
	if got := firstRun(t, documentOf(t, parts)).Color; got != model.Some(model.Color(0x112233)) {
		t.Errorf("a color of no theme part reads as %+v", got)
	}
}

// A theme read stays as it is but for what changes in it, through the map of
// its colors, which stays too.
func TestKeptTheme(t *testing.T) {
	t.Parallel()

	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "a", Format: model.RunFormat{Font: "+mn-lt", Color: model.Some(model.DefaultTheme.Colors[model.Text1])}}}}}})
	change(t, parts, "word/settings.xml", `w:bg1="light1" w:t1="dark1"`, `w:bg1="dark1" w:t1="light1"`)
	change(t, parts, themeName, `<a:clrScheme name="Kells">`, `<a:clrScheme name="Own">`, `<a:minorFont><a:latin typeface="Calibri"/>`, `<a:minorFont><a:latin typeface="Verdana" panose="020B0604030504040204"/>`)
	change(t, parts, documentName, `<w:color w:val="000000"/>`, `<w:color w:val="FFFFFF" w:themeColor="text1"/>`)

	d := documentOf(t, parts)
	if c := d.Theme.At(model.Background1).RGB(); c != 0 || d.Theme.Font("+mn-lt") != "Verdana" {
		t.Errorf("the theme reads as %+v", d.Theme)
	}
	if f := firstRun(t, d); f.Font != "+mn-lt" || f.Color != model.Some(d.Theme.At(model.Text1)) || f.Color.Value.RGB() != 0xFFFFFF {
		t.Errorf("the text reads as %+v", f)
	}
	if again := partsOf(t, d); again[themeName] != parts[themeName] {
		t.Errorf("the theme is written back as\n%s", again[themeName])
	}

	model.ChangeTheme(d, d.Theme.WithColor(model.Text1, 0xFFF2CC))
	changed := *d.Theme
	changed.Fonts[model.BodyFont] = "Georgia"
	d.SetTheme(changed)
	again := partsOf(t, d)
	holds(t, again, themeName, `<a:clrScheme name="Own">`, `<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:srgbClr val="FFF2CC"/></a:lt1>`, `<a:minorFont><a:latin typeface="Georgia"/>`)
	holds(t, again, "word/settings.xml", `w:bg1="dark1" w:t1="light1"`)
	holds(t, again, documentName, `<w:color w:val="FFF2CC" w:themeColor="text1"/>`)
	if got := documentOf(t, again); *got.Theme != *d.Theme || firstRun(t, got) != firstRun(t, d) {
		t.Errorf("the changed theme reads as %+v, want %+v", got.Theme, d.Theme)
	}
}

// The fonts of a run by the attributes of w:rFonts, that of the theme first.
func TestThemeFonts(t *testing.T) {
	t.Parallel()

	const fonts = `<w:rFonts w:ascii="Arial" w:hAnsi="Arial"/>`
	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "a", Format: model.RunFormat{Font: "Arial"}}}}}})
	for _, tt := range []struct {
		fonts string
		want  model.RunFormat
	}{
		{`<w:rFonts w:ascii="Arial" w:asciiTheme="minorAscii" w:eastAsia="SimSun" w:eastAsiaTheme="minorEastAsia" w:cstheme="minorBidi"/>`,
			model.RunFormat{Font: "+mn-lt", EastAsianFont: "SimSun", ComplexFont: "+mn-cs"}},
		{`<w:rFonts w:hAnsiTheme="majorHAnsi" w:eastAsiaTheme="majorHAnsi"/>`, model.RunFormat{Font: "+mj-lt", EastAsianFont: "+mj-lt"}},
		{`<w:rFonts w:ascii="Arial" w:asciiTheme="other"/>`, model.RunFormat{Font: "Arial"}},
	} {
		own := maps.Clone(parts)
		change(t, own, documentName, fonts, tt.fonts)
		if got := firstRun(t, documentOf(t, own)); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.fonts, got, tt.want)
		}
	}

	// Without a theme part, the names that the fonts have beside.
	change(t, parts, documentName, fonts, `<w:rFonts w:ascii="Arial" w:asciiTheme="minorHAnsi" w:cstheme="minorBidi"/>`)
	delete(parts, themeName)
	if got, want := firstRun(t, documentOf(t, parts)), (model.RunFormat{Font: "Arial", ComplexFont: "+mn-cs"}); got != want {
		t.Errorf("without a theme, the fonts are %+v, want %+v", got, want)
	}
}
