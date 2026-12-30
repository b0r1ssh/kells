package pptx

import (
	"bytes"
	"maps"
	"regexp"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// partsOf returns the parts of the file p is written in, by name.
func partsOf(t *testing.T, p *model.Presentation) map[string]string {
	t.Helper()

	var b bytes.Buffer
	if err := (Codec{}).Write(&b, p, codec.Options{}); err != nil {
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

// presentationOf returns the presentation of the file of parts.
func presentationOf(t *testing.T, parts map[string]string) *model.Presentation {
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
	p, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	return p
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

// themedSlide returns a slide of a background, a box of text and a table of the
// colors of th.
func themedSlide(th *model.Theme) *model.Slide {
	frame := model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000}
	text := []*model.Paragraph{{Runs: []*model.Run{{Text: "text", Format: model.RunFormat{Font: "+mj-lt", Color: model.Some(th.At(model.Accent2).Vary(0.4))}}}}}
	return &model.Slide{Background: model.Filling{HasFill: true, Fill: th.At(model.Background2)}, Shapes: []*model.Shape{
		{Kind: model.DrawnShape, Frame: frame, Filling: model.Filling{HasFill: true, Fill: th.At(model.Accent1)}, HasLine: true,
			Line: th.At(model.Accent1).Changed(model.Shaded, 50000), LineWidth: 12700, Paragraphs: text},
		{Kind: model.TableShape, Frame: frame, Table: &model.Table{Cells: [][]model.TableCell{{{Fill: model.FillOf(model.Some(th.At(model.Accent6)))}}}}},
	}}
}

// looks returns what the shapes of themedSlide show: the colors of the
// background, the box, its line, its text and the cell, and the font.
func looks(s *model.Slide) (colors [5]model.Color, font string) {
	box, run := s.Shapes[0], s.Shapes[0].Paragraphs[0].Runs[0]
	return [5]model.Color{s.Background.Fill, box.Fill, box.Line, run.Format.Color.Value, s.Shapes[1].Table.Cells[0][0].Fill.Value.Color}, run.Format.Font
}

// What a slide shows stays linked to the theme, and follows it.
func TestThemeLinks(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{themedSlide(nil)}}
	parts := partsOf(t, p)
	holds(t, parts, slideName(0), `<p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg2"/></a:solidFill>`, `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`,
		`<a:schemeClr val="accent1"><a:shade val="50000"/></a:schemeClr>`, `<a:schemeClr val="accent2"><a:lumMod val="60000"/><a:lumOff val="40000"/></a:schemeClr>`,
		`<a:latin typeface="+mj-lt"/>`, `<a:schemeClr val="accent6"/>`)

	got := presentationOf(t, parts)
	wantColors, wantFont := looks(p.Slides[0])
	if colors, font := looks(got.Slides[0]); got.Theme != nil || got.Slides[0].Theme != nil || colors != wantColors || font != wantFont {
		t.Errorf("the slide reads as %X %s of themes %+v and %+v, want %X %s", colors, font, got.Theme, got.Slides[0].Theme, wantColors, wantFont)
	}

	// The parts kept take the theme changed, but for what stays.
	change(t, parts, themeName, `<a:clrScheme name="Kells">`, `<a:clrScheme name="Own">`)
	got = presentationOf(t, parts)
	if again := partsOf(t, got); again[themeName] != parts[themeName] {
		t.Errorf("the theme is written back as\n%s", again[themeName])
	}
	model.SetThemeColor(got, model.Accent1, 0xC0504D)
	th := *got.Theme
	th.Fonts[model.HeadingFont] = "Georgia"
	got.SetTheme(th)
	again := partsOf(t, got)
	holds(t, again, themeName, `<a:clrScheme name="Own">`, `<a:accent1><a:srgbClr val="C0504D"/></a:accent1><a:accent2><a:srgbClr val="ED7D31"/>`, `<a:majorFont><a:latin typeface="Georgia"/>`)
	if again[slideName(0)] != parts[slideName(0)] {
		t.Errorf("the slide is written as\n%s", again[slideName(0)])
	}
	if kept := partsByName(got.Original)[themeName]; string(kept.Data) != parts[themeName] {
		t.Errorf("writing the presentation changes the theme it keeps to\n%s", kept.Data)
	}
	reread := presentationOf(t, again)
	wantColors, _ = looks(got.Slides[0])
	if colors, _ := looks(reread.Slides[0]); *reread.Theme != th || colors != wantColors || colors[1].RGB() != 0xC0504D {
		t.Errorf("in the changed theme the slide reads as %X, want %X", colors, wantColors)
	}
}

// secondMaster adds to parts a master of theme th, with a layout, that the
// slide of index i takes.
func secondMaster(t *testing.T, parts map[string]string, th *model.Theme, i int) {
	t.Helper()

	const master, layout, theme = "ppt/slideMasters/slideMaster2.xml", "ppt/slideLayouts/slideLayout9.xml", "ppt/theme/theme9.xml"
	parts[master] = regexp.MustCompile(`(<p:sldLayoutIdLst><p:sldLayoutId id=")\d+(" r:id="rId1"/>).*</p:sldLayoutIdLst>`).ReplaceAllString(parts[masterName], "${1}2147483700${2}</p:sldLayoutIdLst>")
	parts["ppt/slideMasters/_rels/slideMaster2.xml.rels"] = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="` + relSlideLayout + `" Target="../slideLayouts/slideLayout9.xml"/><Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme9.xml"/></Relationships>`
	parts[layout] = parts[layoutName]
	parts["ppt/slideLayouts/_rels/slideLayout9.xml.rels"] = strings.Replace(parts["ppt/slideLayouts/_rels/slideLayout1.xml.rels"], "slideMaster1", "slideMaster2", 1)
	parts[theme] = dml.ThemeXML(th, dml.DefaultColorMap)
	change(t, parts, "[Content_Types].xml", "</Types>", `<Override PartName="/`+master+`" ContentType="`+typeSlideMaster+`"/><Override PartName="/`+layout+`" ContentType="`+typeSlideLayout+`"/>`+
		`<Override PartName="/`+theme+`" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/></Types>`)
	change(t, parts, presentationName, "</p:sldMasterIdLst>", `<p:sldMasterId id="2147483690" r:id="rIdSecond"/></p:sldMasterIdLst>`)
	change(t, parts, "ppt/_rels/presentation.xml.rels", "</Relationships>", `<Relationship Id="rIdSecond" Type="`+relSlideMaster+`" Target="slideMasters/slideMaster2.xml"/></Relationships>`)
	rels := "ppt/slides/_rels/slide" + string(rune('1'+i)) + ".xml.rels"
	parts[rels] = regexp.MustCompile(`slideLayout\d+\.xml`).ReplaceAllString(parts[rels], "slideLayout9.xml")
}

// A slide on a master of another theme is of that theme, linked to it, whatever
// becomes of that of the presentation.
func TestSlideOfOwnTheme(t *testing.T) {
	t.Parallel()

	other := model.DefaultTheme
	other.Colors[model.Accent1], other.Colors[model.Background2] = 0x156082, 0xE8E8E8
	other.Fonts[model.HeadingFont] = "Georgia"
	p := &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{themedSlide(nil), themedSlide(nil)}}
	parts := partsOf(t, p)
	secondMaster(t, parts, &other, 1)

	got := presentationOf(t, parts)
	want := themedSlide(&other)
	wantColors, _ := looks(want)
	if s := got.Slides[1]; got.Theme != nil || got.Slides[0].Theme != nil || s.Theme == nil || *s.Theme != other {
		t.Fatalf("the themes read as %+v, %+v and %+v", got.Theme, got.Slides[0].Theme, s.Theme)
	}
	if colors, _ := looks(got.Slides[1]); colors != wantColors {
		t.Errorf("the slide of its own theme reads as %X, want %X", colors, wantColors)
	}

	model.SetThemeColor(got, model.Accent1, 0xC0504D)
	got.Slides = append(got.Slides, themedSlide(got.Theme))
	again := partsOf(t, got)
	if again["ppt/theme/theme9.xml"] != parts["ppt/theme/theme9.xml"] {
		t.Errorf("the other theme changes to\n%s", again["ppt/theme/theme9.xml"])
	}
	for i := range 2 {
		if again[slideName(i)] != parts[slideName(i)] {
			t.Errorf("slide %d is written as\n%s", i+1, again[slideName(i)])
		}
	}
	holds(t, again, themeName, `<a:accent1><a:srgbClr val="C0504D"/>`)
	holds(t, again, "ppt/slides/_rels/slide3.xml.rels", "slideLayouts/slideLayout1.xml")
	reread := presentationOf(t, again)
	if colors, _ := looks(reread.Slides[1]); colors != wantColors {
		t.Errorf("the slide of its own theme becomes %X, want %X", colors, wantColors)
	}
	if colors, _ := looks(reread.Slides[2]); colors[1].RGB() != 0xC0504D {
		t.Errorf("the new slide reads as %X", colors)
	}
}

// The cells of a table of a slide of another theme show the colors their style
// has there, which they need not set, whether slides of the theme of the
// presentation use it too or not.
func TestTableStyleOfOwnTheme(t *testing.T) {
	t.Parallel()

	const name = "Medium Style 2 - Accent 1"
	other := model.DefaultTheme
	other.Colors[model.Accent1], other.Fonts[model.BodyFont] = 0x156082, "Georgia"
	for _, first := range []string{name, ""} {
		p := &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000}
		p.TableStyles = model.TableStyles{model.BuiltinTableStyle(name, nil)}
		for _, style := range []string{first, name} {
			s := themedSlide(nil)
			tb := &model.Table{Style: style, Look: model.TableLook{HeaderRow: true, BandedRows: true}}
			for range 3 {
				tb.Cells = append(tb.Cells, []model.TableCell{{Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "cell"}}}}}})
			}
			s.Shapes[1].Table = tb
			p.Slides = append(p.Slides, s)
		}
		parts := partsOf(t, p)
		secondMaster(t, parts, &other, 1)

		got := presentationOf(t, parts)
		tb := got.Slides[1].Shapes[1].Table
		shows := got.TableStyles.SlideIndex().Looks(tb).Cell(0, 0).Fill
		if own := tb.Cells[0][0].Fill; own.Set {
			shows = own.Value
		}
		if c := shows.Color; c.RGB() != 0x156082 {
			t.Errorf("the header row is filled with %x, want 156082, the accent of the slide", c)
		}
		again := partsOf(t, got)
		for i := range 2 {
			if again[slideName(i)] != parts[slideName(i)] {
				t.Errorf("slide %d is written as\n%s\nwas\n%s", i+1, again[slideName(i)], parts[slideName(i)])
			}
		}
	}
}

// A new slide takes a layout of its theme, that of its kind when there is one.
func TestLayoutOfTheme(t *testing.T) {
	t.Parallel()

	const rels, first, second = "ppt/slides/_rels/slide3.xml.rels", "slideLayouts/slideLayout1.xml", "slideLayouts/slideLayout9.xml"
	other := model.DefaultTheme
	other.Colors[model.Accent1] = 0x156082
	parts := partsOf(t, &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{themedSlide(nil), themedSlide(nil)}})
	secondMaster(t, parts, &other, 1)
	for _, tt := range []struct {
		name   string
		theme  *model.Theme
		layout model.Layout
		want   string
	}{
		{"of the presentation", nil, model.BlankLayout, first},
		{"of the other", &other, model.BlankLayout, second},
		{"of the other, of a kind it has not", &other, model.TitleLayout, second},
		{"of the presentation, a title", nil, model.TitleLayout, "slideLayouts/slideLayout2.xml"},
	} {
		p := presentationOf(t, parts)
		s := themedSlide(tt.theme)
		s.Theme, s.Layout = tt.theme, tt.layout
		p.Slides = append(p.Slides, s)
		if again := partsOf(t, p); !strings.Contains(again[rels], tt.want) {
			t.Errorf("a slide %s is on\n%s\nwant %s", tt.name, again[rels], tt.want)
		}
	}

	// Of several of its kind, the best one, wherever it is.
	kinds := partsOf(t, &model.Presentation{Slides: []*model.Slide{{Layout: model.TitleLayout}}})
	change(t, kinds, layoutName, `type="blank"`, `type="obj"`)
	change(t, kinds, contentLayoutName, `type="obj"`, `type="twoObj"`)
	p := presentationOf(t, kinds)
	p.Slides = append(p.Slides, &model.Slide{Layout: model.TitleContentLayout})
	if again := partsOf(t, p); !strings.Contains(again["ppt/slides/_rels/slide2.xml.rels"], first) {
		t.Errorf("a slide of a title and a content is on\n%s", again["ppt/slides/_rels/slide2.xml.rels"])
	}

	// The first one where the master has no theme to change.
	none := maps.Clone(parts)
	delete(none, themeName)
	p = presentationOf(t, none)
	model.SetThemeColor(p, model.Accent1, 0xC0504D)
	p.Slides = append(p.Slides, &model.Slide{Layout: model.TitleContentLayout})
	if again := partsOf(t, p); !strings.Contains(again[rels], first) {
		t.Errorf("a slide without a theme is on\n%s", again[rels])
	}

	// Without the masters it was read with, it shows the same on that of kells.
	p = presentationOf(t, parts)
	p.Original = nil
	want, _ := looks(p.Slides[1])
	want[1], want[2] = want[1].RGB(), want[2].RGB()
	got := presentationOf(t, partsOf(t, p)).Slides[1]
	if colors, _ := looks(got); got.Theme != nil || colors != want {
		t.Errorf("without its master, the slide shows %x, want %x", colors, want)
	}
}

// Notes show the theme of their master: in the model as one of that of the
// presentation shows it, and back in the file.
func TestThemeOfNotes(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	note := func(c model.Color) []*model.Paragraph {
		return []*model.Paragraph{{Runs: []*model.Run{{Text: "note", Format: model.RunFormat{Font: "+mn-lt", Color: model.Some(c)}}}}}
	}
	s := &model.Slide{Notes: note(th.At(model.Accent1))}
	parts := partsOf(t, &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{s}})
	first := func(p *model.Presentation) model.RunFormat { return p.Slides[0].Notes[0].Runs[0].Format }
	if f := first(presentationOf(t, parts)); f.Color.Value != th.At(model.Accent1) || f.Font != "+mn-lt" {
		t.Errorf("the notes read as %+v", f)
	}

	// They follow that of the presentation when it is the same.
	got := presentationOf(t, parts)
	model.SetThemeColor(got, model.Accent1, 0xC0504D)
	again := partsOf(t, got)
	holds(t, again, notesThemeName, `<a:accent1><a:srgbClr val="C0504D"/>`)
	holds(t, again, notesName(0), `<a:schemeClr val="accent1"/></a:solidFill><a:latin typeface="+mn-lt"/>`)

	other := model.DefaultTheme
	other.Colors[model.Accent1], other.Fonts[model.BodyFont] = 0x156082, "Verdana"
	parts[notesThemeName] = dml.ThemeXML(&other, dml.DefaultColorMap)
	got = presentationOf(t, parts)
	if f := first(got); f.Color.Value != 0x156082 || f.Font != "Verdana" {
		t.Errorf("the notes of another theme read as %+v", f)
	}
	got.Slides[0].Notes = append(got.Slides[0].Notes, note(th.At(model.Accent1))...)
	got.Slides[0].Notes = append(got.Slides[0].Notes, note(th.At(model.Accent2))...)
	again = partsOf(t, got)
	holds(t, again, notesName(0), `<a:srgbClr val="156082"/></a:solidFill><a:latin typeface="Verdana"/>`,
		`<a:srgbClr val="4472C4"/></a:solidFill><a:latin typeface="Calibri"/>`, `<a:schemeClr val="accent2"/></a:solidFill><a:latin typeface="Calibri"/>`)
	if again[notesThemeName] != parts[notesThemeName] {
		t.Errorf("the theme of the notes changes to\n%s", again[notesThemeName])
	}
}

// A color map gives the colors of a master the colors of its theme it names.
func TestColorMapOfMaster(t *testing.T) {
	t.Parallel()

	parts := partsOf(t, &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{themedSlide(nil)}})
	change(t, parts, masterName, `bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2"`, `bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2"`)
	got := presentationOf(t, parts)
	if c := got.Slides[0].Background.Fill; got.Theme.At(model.Background1).RGB() != 0 || c != got.Theme.At(model.Background2) || c.RGB() != 0x44546A {
		t.Errorf("the background reads as %s in %+v", c.Hex(), got.Theme)
	}
	model.SetThemeColor(got, model.Background2, 0x203040)
	again := partsOf(t, got)
	holds(t, again, themeName, `<a:dk2><a:srgbClr val="203040"/></a:dk2><a:lt2><a:srgbClr val="E7E6E6"/></a:lt2>`)
	if maps.Equal(again, parts) || again[masterName] != parts[masterName] {
		t.Errorf("the master is written as\n%s", again[masterName])
	}
}

// What sets no color shows those of the theme: a slide its background, and
// its text its text color.
func TestThemeDefaults(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Colors[model.Background1], th.Colors[model.Text1] = 0x203040, 0xFFC0A0
	parts := partsOf(t, &model.Presentation{File: model.File{Theme: &th}, Slides: []*model.Slide{{}}})
	holds(t, parts, presentationName, `<p:defaultTextStyle><a:defPPr>`, `<a:lvl1pPr marL="0"`, `<a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/>`, `</a:lvl9pPr></p:defaultTextStyle></p:presentation>`)
	background := func() model.Filling { return presentationOf(t, parts).Slides[0].Background }
	if b := background(); b.HasFill {
		t.Errorf("a slide on the background of its theme sets %+v", b)
	}
	change(t, parts, masterName, `<p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef>`, `<p:bgPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill><a:effectLst/></p:bgPr>`)
	if b := background(); !b.Plain(0xFFFFFF) {
		t.Errorf("a slide on a white background shows %+v", b)
	}
	change(t, parts, themeName, `<a:dk1><a:srgbClr val="203040"/>`, `<a:dk1><a:srgbClr val="FFFFFF"/>`)
	if b := background(); b.HasFill {
		t.Errorf("a slide on the white of its theme sets %+v", b)
	}
}

// The master of a dark theme takes its dark color for the background, as those
// of PowerPoint, whose table styles have it for the text of their cells; the
// pages of notes stay light.
func TestDarkTheme(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Colors[model.Background1], th.Colors[model.Text1] = 0x1F2937, 0xF9FAFB
	const name = "Medium Style 2 - Accent 1"
	text := func(c model.Color) []*model.Paragraph {
		return []*model.Paragraph{{Runs: []*model.Run{{Text: "text", Format: model.RunFormat{Color: model.Some(c)}}}}}
	}
	s := themedSlide(&th)
	s.Shapes[1].Table.Style, s.Shapes[1].Table.Look = name, model.TableLook{HeaderRow: true, BandedRows: true}
	s.Notes = text(th.At(model.Text1))
	p := &model.Presentation{File: model.File{Theme: &th, TableStyles: model.TableStyles{model.BuiltinTableStyle(name, &th)}}, SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{s}}
	parts := partsOf(t, p)
	holds(t, parts, masterName, `<p:clrMap bg1="dk1" tx1="lt1" bg2="lt2" tx2="dk2" accent1="accent1"`)
	holds(t, parts, notesMasterName, `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1"`)
	for _, part := range []string{themeName, notesThemeName} {
		holds(t, parts, part, `<a:dk1><a:srgbClr val="1F2937"/></a:dk1><a:lt1><a:srgbClr val="F9FAFB"/></a:lt1><a:dk2>`)
	}
	// The style is that of PowerPoint, which needs no other.
	holds(t, parts, tableStylesName, `styleId="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"`, `<a:schemeClr val="dk1"/></a:tcTxStyle>`)
	// Light on light, the notes keep the color they show.
	holds(t, parts, notesName(0), `<a:solidFill><a:srgbClr val="F9FAFB"/></a:solidFill>`)

	got := presentationOf(t, parts)
	if *got.Theme.OrDefault() != th || *got.TableStyles[0] != *p.TableStyles[0] || got.Slides[0].Background.Fill != s.Background.Fill {
		t.Errorf("the theme reads as %x, its style as %+v", got.Theme.OrDefault().Colors, got.TableStyles[0])
	}
}
