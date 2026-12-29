package odf

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// xmlOf returns the XML that write writes.
func xmlOf(t *testing.T, write func(x *xmlx.Writer)) string {
	t.Helper()
	var b strings.Builder
	x := xmlx.NewWriter(&b)
	write(x)
	if err := x.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// The colors of a theme read as they are written; those that are none, or of
// no name of LibreOffice, stay what they were.
func TestThemeColors(t *testing.T) {
	t.Parallel()

	want := model.DefaultTheme
	want.Colors[model.Background1], want.Colors[model.Accent1], want.Colors[model.FollowedHyperlinkColor] = 0xFFFFF0, 0xC0504D, 0x112233
	s := xmlOf(t, func(x *xmlx.Writer) { WriteTheme(x, &want) })
	if !strings.HasPrefix(s, `<loext:theme loext:name="Kells"><loext:theme-colors loext:name="Kells"><loext:color loext:name="light1" loext:color="#FFFFF0"/><loext:color loext:name="dark1" loext:color="#000000"/>`) {
		t.Errorf("the theme is written as\n%s", s)
	}
	got := model.DefaultTheme
	read := func(x *xmlx.Reader, _ xml.StartElement) error { return ReadTheme(x, &got) }
	if readIn(t, s, read); got != want {
		t.Errorf("the theme reads as %+v, want %+v", got, want)
	}
	readIn(t, `<loext:theme><loext:other/><loext:theme-colors><loext:color loext:name="accent1" loext:color="red"/><loext:color loext:name="accent7" loext:color="#010203"/></loext:theme-colors></loext:theme>`, read)
	if got != want {
		t.Errorf("colors that are none make the theme %+v, want %+v", got, want)
	}
}

// One link of each change reads as it is written, in the names of LibreOffice.
func TestLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	const accent1 = `<loext:char-complex-color loext:theme-type="accent1" loext:color-type="theme"`
	change := func(name, value string) string {
		return `<loext:transformation loext:type="` + name + `" loext:value="` + value + `"/>`
	}
	for _, tt := range []struct {
		c    model.Color
		want string
	}{
		{0x4472C4, ``},
		{th.At(model.Accent1), accent1 + `/>`},
		{th.At(model.Accent1).Vary(0.4), accent1 + `>` + change("lummod", "6000") + change("lumoff", "4000") + `</loext:char-complex-color>`},
		{th.At(model.Accent1).Vary(-0.25), accent1 + `>` + change("lummod", "7500") + `</loext:char-complex-color>`},
		{th.At(model.Accent1).Changed(model.Tinted, 40000), accent1 + `>` + change("tint", "4000") + `</loext:char-complex-color>`},
		{th.At(model.Accent1).Changed(model.Shaded, 50000), accent1 + `>` + change("shade", "5000") + `</loext:char-complex-color>`},
		{th.At(model.Text2), strings.Replace(accent1, "accent1", "dark2", 1) + `/>`},
		{th.At(model.HyperlinkColor), strings.Replace(accent1, "accent1", "hyperlink", 1) + `/>`},
	} {
		s := xmlOf(t, func(x *xmlx.Writer) { WriteLink(x, "char", tt.c) })
		if s != tt.want {
			t.Errorf("%s is linked by\n%s\nwant\n%s", tt.c.Hex(), s, tt.want)
		}
		got := tt.c.RGB()
		readIn(t, s, func(x *xmlx.Reader, se xml.StartElement) error {
			return ReadLink(x, se, func(name string) *model.Color {
				if name != "char" {
					t.Errorf("the link of the text is that of %q", name)
				}
				return &got
			})
		})
		if got != tt.c {
			t.Errorf("%s reads as %x, want %x", s, got, tt.c)
		}
	}
	// LibreOffice has a tenth of the steps.
	if s, want := xmlOf(t, func(x *xmlx.Writer) { WriteLink(x, "char", th.At(model.Accent1).Changed(model.Darker, 12346)) }), change("lummod", "8765"); !strings.Contains(s, want) {
		t.Errorf("12.346%% darker is written as %s, want %s", s, want)
	}
}

// What is no link to the theme, or one of a color that is not set, changes
// nothing.
func TestNoLinks(t *testing.T) {
	t.Parallel()

	for _, s := range []string{
		`<loext:char-complex-color loext:theme-type="accent1" loext:color-type="rgb"/>`,
		`<loext:char-complex-color loext:theme-type="accent9" loext:color-type="theme"/>`,
		`<loext:char-color loext:theme-type="accent1" loext:color-type="theme"/>`,
		`<style:char-complex-color loext:theme-type="accent1" loext:color-type="theme"/>`,
		`<loext:fill-complex-color loext:theme-type="accent1" loext:color-type="theme"><loext:transformation loext:type="tint" loext:value="1"/></loext:fill-complex-color>`,
	} {
		got := model.Color(0x4472C4)
		readIn(t, s, func(x *xmlx.Reader, se xml.StartElement) error {
			return ReadLink(x, se, func(name string) *model.Color {
				if name == "fill" {
					return nil
				}
				return &got
			})
		})
		if got != 0x4472C4 {
			t.Errorf("%s links the color as %x", s, got)
		}
	}
}

// The changes of a link, as LibreOffice writes those of the files of Office,
// and what the color shows, say which color of the theme it is.
func TestSettleLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	accent := th.At(model.Accent1)
	for _, tt := range []struct {
		name, changes string
		shown         model.Color
		want          model.Color
	}{
		{"lighter in Word", `<loext:transformation loext:type="tint" loext:value="4000"/>`, accent.Vary(0.4), accent.Vary(0.4)},
		{"darker in Word", `<loext:transformation loext:type="shade" loext:value="2509"/>`, accent.Vary(-0.25), accent.Vary(-0.25)},
		{"half as dark in Word", `<loext:transformation loext:type="shade" loext:value="4980"/>`, accent.Vary(-0.5), accent.Vary(-0.5)},
		{"tinted in DrawingML", `<loext:transformation loext:type="tint" loext:value="4000"/>`, accent.Changed(model.Tinted, 40000), accent.Changed(model.Tinted, 40000)},
		{"shaded in DrawingML", `<loext:transformation loext:type="shade" loext:value="5000"/>`, accent.Changed(model.Shaded, 50000), accent.Changed(model.Shaded, 50000)},
		{"lighter in Excel", `<loext:transformation loext:type="lummod" loext:value="6000"/><loext:transformation loext:type="lumoff" loext:value="3999"/>`,
			model.Tint(accent, 0.3999755851924192), model.Tint(accent, 0.3999755851924192)},
		{"darker in Excel", `<loext:transformation loext:type="lummod" loext:value="7500"/><loext:transformation loext:type="lumoff" loext:value="0"/>`, accent.Vary(-0.25), accent.Vary(-0.25)},
		{"of another theme", ``, 0x18A303, 0x18A303},
		{"of another change", `<loext:transformation loext:type="lummod" loext:value="7500"/>`, accent.Vary(0.4), accent.Vary(0.4).RGB()},
		{"of changes it cannot read", `<loext:other/><loext:transformation loext:type="satmod" loext:value="1000"/><loext:transformation loext:type="tint" loext:value="x"/>`, accent, accent},
	} {
		c := tt.shown.RGB()
		readIn(t, `<loext:char-complex-color loext:theme-type="accent1" loext:color-type="theme">`+tt.changes+`</loext:char-complex-color>`, func(x *xmlx.Reader, se xml.StartElement) error {
			return ReadLink(x, se, func(string) *model.Color { return &c })
		})
		d := &model.Document{DefaultRun: model.RunFormat{Color: model.Some(c)}}
		if SettleLinks(d); d.DefaultRun.Color.Value != tt.want {
			t.Errorf("%s: the color is %x, want %x", tt.name, d.DefaultRun.Color.Value, tt.want)
		}
	}
}

// The links of the colors of a cell read as they are written, those of what it
// does not show left out.
func TestCellLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	line := func(to model.ThemeColor) model.Border {
		return model.Border{Style: model.BorderThin, Color: th.At(to)}
	}
	fill := model.Some(th.At(model.Accent6).Vary(0.8))
	sides := [4]model.Border{line(model.Accent1), line(model.Accent2), {Style: model.NoBorder, Color: th.At(model.Accent3)}, {Style: model.BorderThick, Color: 0xC00000}}
	s := xmlOf(t, func(x *xmlx.Writer) { WriteCellLinks(x, fill, sides) })
	for _, want := range []string{`<loext:background-complex-color loext:theme-type="accent6"`, `<loext:border-top-complex-color loext:theme-type="accent1"`, `<loext:border-left-complex-color loext:theme-type="accent2"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the links lack %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "bottom") || strings.Contains(s, "right") {
		t.Errorf("a side without a line, or of a color of its own, is linked:\n%s", s)
	}
	gotFill, got := model.Some(fill.Value.RGB()), sides
	for i := range got {
		got[i].Color = got[i].Color.RGB()
	}
	sides[2].Color = sides[2].Color.RGB()
	read := func(fill *model.Opt[model.Color]) {
		readIn(t, `<style:table-cell-properties>`+s+`<loext:border-diagonal-complex-color loext:theme-type="accent1" loext:color-type="theme"/><loext:border-bottom-complex-color loext:theme-type="accent1" loext:color-type="theme"/></style:table-cell-properties>`, func(x *xmlx.Reader, _ xml.StartElement) error {
			return ReadCellLinks(x, fill, [4]*model.Border{&got[0], &got[1], &got[2], &got[3]})
		})
	}
	read(&gotFill)
	if gotFill != fill || got != sides {
		t.Errorf("the cell reads as %+v %+v, want %+v %+v", gotFill, got, fill, sides)
	}
	var none model.Opt[model.Color]
	if read(&none); none != (model.Opt[model.Color]{}) {
		t.Errorf("a cell of no fill reads as one of %+v", none)
	}
	if s := xmlOf(t, func(x *xmlx.Writer) { WriteCellLinks(x, model.Opt[model.Color]{Value: fill.Value}, [4]model.Border{}) }); s != "" {
		t.Errorf("a cell of no fill nor line is linked:\n%s", s)
	}
}

// The text of a style is of the font of the theme by its name, and keeps the
// links of its colors.
func TestTextOfTheme(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Fonts[model.HeadingFont], th.Fonts[model.BodyFont] = "Georgia", "Verdana"
	want := model.RunFormat{Font: "+mj-lt", EastAsianFont: "+mn-ea", ComplexFont: "Arial", Color: model.Some(th.At(model.Accent1)), Highlight: model.Some(th.At(model.Accent2).Vary(0.8))}
	s := xmlOf(t, func(x *xmlx.Writer) { WriteTextProperties(x, &th, want) })
	if !strings.Contains(s, `style:font-name="Georgia"`) || strings.Contains(s, "+m") || strings.Contains(s, "-asian") {
		t.Errorf("the text is written as\n%s", s)
	}
	want.Font, want.EastAsianFont = "Georgia", ""
	var got model.RunFormat
	readIn(t, s, func(x *xmlx.Reader, se xml.StartElement) error {
		return ReadTextProperties(x, se, map[string]string{"Georgia": "Georgia", "Arial": "Arial"}, &got)
	})
	if got != want {
		t.Errorf("the text reads as %+v, want %+v", got, want)
	}

	fonts := Fonts{Theme: &th}
	fonts.Add(model.RunFormat{Font: "+mj-lt", EastAsianFont: "+mj-ea"})
	fonts.Add(model.RunFormat{Font: "Georgia", ComplexFont: "+mn-lt"})
	if s := xmlOf(t, fonts.Write); strings.Count(s, "<style:font-face ") != 2 || !strings.Contains(s, `style:name="Verdana"`) || strings.Contains(s, `style:name=""`) {
		t.Errorf("the fonts are written as\n%s", s)
	}

	// The letters of WordArt too, which take their font from their style.
	g := NewGraphics(&th, "", false, &Pictures{})
	g.Add(&model.Shape{Kind: model.TextBoxShape, Text: model.TextFrame{Warp: model.TextWarp{Preset: "textWave1"}},
		Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "wave", Format: model.RunFormat{Font: "+mj-lt"}}}}}})
	if s := xmlOf(t, g.Write); !strings.Contains(s, `<style:text-properties fo:font-family="Georgia"/>`) {
		t.Errorf("the letters are written as\n%s", s)
	}
}

// The outline and the fill of a shape stay linked to the theme, but for a fill
// that is no color.
func TestShapeLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	line, fill := th.At(model.Accent1).Changed(model.Shaded, 50000), th.At(model.Accent1)
	sh := &model.Shape{Kind: model.DrawnShape, HasLine: true, Line: line, LineWidth: 12700, Filling: model.Filling{HasFill: true, Fill: fill}}
	g := NewGraphics(th, "gr", false, &Pictures{})
	g.Add(sh)
	s := xmlOf(t, g.Write)
	if strings.Count(s, "-complex-color ") != 2 {
		t.Errorf("the shape is written as\n%s", s)
	}

	var gs GraphicStyle
	readIn(t, s, func(x *xmlx.Reader, _ xml.StartElement) error {
		return NewGraphicStyles(nil).Read(x, nil, &gs)
	})
	if gs.strokeColor != model.Some(line) || gs.fillColor != model.Some(fill) {
		t.Errorf("the shape reads as of an outline %+v and a fill %+v", gs.strokeColor, gs.fillColor)
	}

	// A pattern keeps the link of its foreground, light over dark as it is.
	sh.HasLine, sh.Pattern = false, &model.PatternFill{Pattern: model.Percent25Pattern, Foreground: fill, Background: 0x000080}
	g = NewGraphics(th, "gr", false, &Pictures{})
	g.Add(sh)
	gs = GraphicStyle{}
	readIn(t, xmlOf(t, g.Write), func(x *xmlx.Reader, _ xml.StartElement) error {
		return NewGraphicStyles(nil).Read(x, nil, &gs)
	})
	gs.fillPicture = sh.Pattern.Tile()
	var f model.Filling
	if gs.ApplyFill(&f); f.Pattern == nil || *f.Pattern != *sh.Pattern || f.Fill != fill {
		t.Errorf("a pattern %+v reads as %+v, of color %x", *sh.Pattern, f.Pattern, f.Fill)
	}

	// Neither an outline that is not set nor a gradient has a link.
	sh.Pattern, sh.Gradient = nil, &model.Gradient{Stops: []model.GradientStop{{Color: fill}, {Color: line, Position: model.Whole}}}
	g = NewGraphics(th, "gr", false, &Pictures{})
	g.Add(sh)
	if s := xmlOf(t, g.Write); strings.Contains(s, "-complex-color") {
		t.Errorf("a gradient is linked:\n%s", s)
	}
	sh.Gradient, sh.FillPicture = nil, &model.PictureFill{Picture: model.PatternFill{Pattern: model.Percent25Pattern}.Tile()}
	g = NewGraphics(th, "gr", false, &Pictures{})
	g.Add(sh)
	if s := xmlOf(t, g.Write); !strings.Contains(s, `draw:fill="bitmap"`) || strings.Contains(s, "-complex-color") {
		t.Errorf("a picture is linked:\n%s", s)
	}
	var none, other GraphicStyle
	children := 0
	readIn(t, `<style:graphic-properties><loext:fill-complex-color loext:theme-type="accent1" loext:color-type="theme"/><loext:stroke-complex-color loext:theme-type="accent1" loext:color-type="theme"/><style:columns/></style:graphic-properties>`, func(x *xmlx.Reader, se xml.StartElement) error {
		return none.ReadProperties(x, se, func(se xml.StartElement) error {
			children++
			if se.Name.Local != "columns" {
				t.Errorf("the reader is asked for %s", se.Name.Local)
			}
			return nil
		})
	})
	if none != other || children != 1 {
		t.Errorf("links of colors that are not set read as %+v, after %d other children", none, children)
	}
}

// The text of a shape is of the color and the font its style gives it.
func TestTextOfGraphicStyle(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	styles := NewGraphicStyles(nil)
	read := func(name, parent, properties string) {
		g := &GraphicStyle{Parent: parent}
		styles.Add(name, g)
		readIn(t, `<style:style>`+properties+`<style:other/></style:style>`, func(x *xmlx.Reader, _ xml.StartElement) error {
			return styles.Read(x, map[string]string{"F": "Georgia"}, g)
		})
	}
	read("linked", "", `<style:paragraph-properties fo:text-align="center"/><style:text-properties fo:color="#4472C4" style:font-name="F"><loext:char-complex-color loext:theme-type="accent1" loext:color-type="theme"/></style:text-properties>`)
	read("heir", "linked", ``)
	read("auto", "linked", `<style:text-properties style:use-window-font-color="true" fo:color="#4472C4"/>`)
	font := func(name string) string { return styles.Words(name, 0).Run.Font }
	if font("linked") != "Georgia" || font("heir") != "Georgia" || font("none") != "" {
		t.Errorf("the fonts of the styles are %q, %q and %q", font("linked"), font("heir"), font("none"))
	}
	sh := &model.Shape{Filling: model.Filling{HasFill: true, Fill: 0x000000}}
	for name, want := range map[string]model.Color{"linked": th.At(model.Accent1), "heir": th.At(model.Accent1), "auto": 0xFFFFFF} {
		if align, c := styles.Look(name).Text(sh, model.Filling{}); c != want || align != model.AlignCenter {
			t.Errorf("the text of %s is of %x, aligned as %v, want %x", name, c, align, want)
		}
	}
}
