package odp

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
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
	text := []*model.Paragraph{{Runs: []*model.Run{{Text: "text", Format: model.RunFormat{Font: "Georgia", Color: model.Some(th.At(model.Accent2).Vary(0.4))}}}}}
	return &model.Slide{Background: model.Filling{HasFill: true, Fill: th.At(model.Background2)}, Shapes: []*model.Shape{
		{Kind: model.DrawnShape, Frame: frame, Filling: model.Filling{HasFill: true, Fill: th.At(model.Accent1)}, HasLine: true,
			Line: th.At(model.Accent1).Changed(model.Shaded, 50000), LineWidth: 12700, Paragraphs: text},
		{Kind: model.TableShape, Frame: frame, Table: &model.Table{Cells: [][]model.TableCell{{{Fill: model.FillOf(model.Some(th.At(model.Accent6))),
			Top: model.Some(model.Border{Style: model.BorderThin, Color: th.At(model.Text2)})}}}}},
	}}
}

// looks returns what the shapes of themedSlide show: the colors of the
// background, the box, its line, its text, the cell and its line.
func looks(s *model.Slide) [6]model.Color {
	box, cell := s.Shapes[0], s.Shapes[1].Table.Cells[0][0]
	return [6]model.Color{s.Background.Fill, box.Fill, box.Line, box.Paragraphs[0].Runs[0].Format.Color.Value, cell.Fill.Value.Color, cell.Top.Value.Color}
}

// What a slide shows stays linked to the theme of its master, whose fonts are
// those of its titles and of its content.
func TestThemeLinks(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Colors[model.Accent1], th.Fonts[model.HeadingFont], th.Fonts[model.BodyFont] = 0xC0504D, "Georgia", "Verdana"
	p := &model.Presentation{File: model.File{Theme: &th}, SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{themedSlide(&th)}}
	parts := partsOf(t, p)
	holds(t, parts, "styles.xml", `<style:master-page `, `><loext:theme loext:name="Kells">`, `<loext:color loext:name="accent1" loext:color="#C0504D"/>`)
	holds(t, parts, "content.xml",
		`<loext:stroke-complex-color loext:theme-type="accent1" loext:color-type="theme"><loext:transformation loext:type="shade" loext:value="5000"/></loext:stroke-complex-color><loext:fill-complex-color loext:theme-type="accent1" loext:color-type="theme"/></style:graphic-properties>`,
		`<loext:fill-complex-color loext:theme-type="accent6" loext:color-type="theme"/></loext:graphic-properties>`, `<loext:border-top-complex-color loext:theme-type="dark2" loext:color-type="theme"/>`,
		`<loext:fill-complex-color loext:theme-type="light2" loext:color-type="theme"/></style:drawing-page-properties>`)

	got := presentationOf(t, parts)
	if *got.Theme.OrDefault() != th {
		t.Errorf("the theme reads as %+v, want %+v", got.Theme, th)
	}
	if colors, want := looks(got.Slides[0]), looks(p.Slides[0]); colors != want {
		t.Errorf("the slide reads as %x, want %x", colors, want)
	}

	// Titles that name no font are of that of all text.
	fontless := strings.ReplaceAll(parts["styles.xml"], ` style:font-name="Georgia" style:font-name-asian="Georgia" style:font-name-complex="Georgia"`, "")
	parts["styles.xml"], fontless = fontless, parts["styles.xml"]
	if got := presentationOf(t, parts).Theme; got.Font("+mj-lt") != "Verdana" || got.Font("+mn-lt") != "Verdana" {
		t.Errorf("without a font of titles, the theme has %q", got.Fonts)
	}
	parts["styles.xml"] = fontless

	// The colors follow those of the theme of the file, or lose their links.
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], `loext:name="accent1" loext:color="#C0504D"`, `loext:name="accent1" loext:color="#4472C4"`)
	want := looks(p.Slides[0])
	want[1], want[2] = want[1].RGB(), want[2].RGB()
	if colors := looks(presentationOf(t, parts).Slides[0]); colors != want {
		t.Errorf("the slide of another theme reads as %x, want %x", colors, want)
	}
}

// A slide of a theme of its own is of a master page of its own, which has its
// colors: they stay linked to it, and its fonts are by name.
func TestSlideOfOwnTheme(t *testing.T) {
	t.Parallel()

	other := model.DefaultTheme
	other.Colors[model.Accent1], other.Fonts[model.HeadingFont], other.Fonts[model.BodyFont] = 0x156082, "Georgia", "Verdana"
	own := themedSlide(&other)
	own.Theme = &other
	own.Shapes[0].Paragraphs[0].Runs = append(own.Shapes[0].Paragraphs[0].Runs, &model.Run{Text: "body"}, &model.Run{Text: "heading", Format: model.RunFormat{Font: "+mj-lt"}}, &model.Run{Text: "own", Format: model.RunFormat{Font: "Arial"}})
	frame := model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000}
	own.Shapes = append(own.Shapes, &model.Shape{Kind: model.TextBoxShape, Placeholder: model.TitlePlaceholder, Frame: frame, Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "title"}}}}})
	first := themedSlide(nil)
	first.Shapes[0].Action = model.Action{Kind: model.SlideAction, Slide: own}
	own.Shapes[0].Action = model.Action{Kind: model.SlideAction, Slide: own}
	p := &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{first, own}}
	before := looks(own)

	got := presentationOf(t, partsOf(t, p))
	if to := got.ThemeOf(got.Slides[1]); got.Theme != nil || to == nil || to.Colors != other.Colors {
		t.Errorf("the themes read as %+v and %+v", got.Theme, to)
	}
	if colors := looks(got.Slides[1]); colors != before {
		t.Errorf("the slide of its own theme reads as %x, want %x", colors, before)
	}
	if colors := looks(got.Slides[0]); colors != looks(first) {
		t.Errorf("the other slide reads as %x, want %x", colors, looks(first))
	}
	var fonts []string
	for _, sh := range []*model.Shape{got.Slides[1].Shapes[0], got.Slides[1].Shapes[2], got.Slides[0].Shapes[0]} {
		for _, r := range sh.Paragraphs[0].Runs {
			fonts = append(fonts, r.Format.Font)
		}
	}
	if s := strings.Join(fonts, ","); s != "Georgia,Verdana,Georgia,Arial,Georgia,Georgia" {
		t.Errorf("the text reads as of the fonts %s", s)
	}
	for i, s := range got.Slides {
		if c := s.Shapes[0].Action; c.Kind != model.SlideAction || c.Slide != got.Slides[1] {
			t.Errorf("the click on slide %d reads as %+v", i+1, c)
		}
	}
	if own.Theme != &other || looks(own) != before || own.Shapes[0].Paragraphs[0].Runs[1].Format.Font != "" {
		t.Error("writing the presentation changes it")
	}
}

// What sets no color shows those of the theme: the slides its background, and
// their text its text color, in cells too.
func TestThemeDefaults(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Colors[model.Background1], th.Colors[model.Text1] = 0x203040, 0xFFC0A0
	frame := model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000}
	text := func() []*model.Paragraph { return []*model.Paragraph{{Runs: []*model.Run{{Text: "text"}}}} }
	cells := []model.TableCell{{Paragraphs: text()}, {Paragraphs: text(), Fill: model.FillOf(model.Some[model.Color](0xFFFFFF))}, {Paragraphs: text(), Fill: model.FillOf(model.Some[model.Color](0x101010))}}
	p := &model.Presentation{File: model.File{Theme: &th}, Slides: []*model.Slide{
		{Notes: text(), Shapes: []*model.Shape{
			{Placeholder: model.ContentPlaceholder, Frame: frame, Paragraphs: text()},
			{Kind: model.TableShape, Frame: frame, Table: &model.Table{Cells: [][]model.TableCell{cells}}},
		}},
		{Background: model.Filling{HasFill: true, Fill: 0xFFFFFF}},
	}}
	p.Slides[0].Layout = p.Layout(model.TitleContentLayout)
	parts := partsOf(t, p)
	color := `fo:color="#FFC0A0"><loext:char-complex-color loext:theme-type="dark1" loext:color-type="theme"/></style:text-properties>`
	holds(t, parts, "styles.xml", `<style:default-style style:family="graphic"><style:paragraph-properties style:font-independent-line-spacing="true"/>`, color,
		`<style:style style:name="standard" style:family="graphic"><style:text-properties style:font-name="Calibri"`, color,
		`style:name="Kells-title"`, color, `style:name="Kells-subtitle"`, color, `style:name="Kells-outline1"`, color, // which its other levels inherit
		`draw:fill="solid" draw:fill-color="#203040"><loext:fill-complex-color loext:theme-type="light1" loext:color-type="theme"/>`,
		`<style:text-properties style:use-window-font-color="true" `, `<style:master-page style:name="Kells" style:page-layout-name="PM1" draw:style-name="Mdp1">`)

	// colors returns the backgrounds of the slides and the colors of the cells.
	colors := func(p *model.Presentation) (backgrounds []model.Filling, cells []model.Opt[model.Color]) {
		for _, s := range p.Slides {
			backgrounds = append(backgrounds, p.Backdrop(s))
		}
		for _, c := range p.Slides[0].Shapes[1].Table.Cells[0] {
			cells = append(cells, c.Paragraphs[0].Runs[0].Format.Color)
		}
		return backgrounds, cells
	}
	white, dark := model.Filling{HasFill: true, Fill: 0xFFFFFF}, model.Filling{HasFill: true, Fill: 0x203040}
	unset := model.Opt[model.Color]{}
	check := func(name string, backgrounds [2]model.Filling, cells [3]model.Opt[model.Color]) {
		t.Helper()
		b, c := colors(presentationOf(t, parts))
		if !slices.Equal(b, backgrounds[:]) || !slices.Equal(c, cells[:]) {
			t.Errorf("%s: the slides show %+v and the cells %+v, want %+v and %+v", name, b, c, backgrounds, cells)
		}
	}
	check("as written", [2]model.Filling{{}, white}, [3]model.Opt[model.Color]{})

	// Impress chooses the color where its own style leaves it to do so.
	set := func(c model.Color) model.Opt[model.Color] { return model.Some(c) }
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], color, `style:use-window-font-color="true"/>`)
	check("the color left to Impress", [2]model.Filling{{}, white}, [3]model.Opt[model.Color]{set(0xFFFFFF), set(0), set(0xFFFFFF)})
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], ` draw:style-name="Mdp1"`, "")
	check("a master without a background", [2]model.Filling{white, white}, [3]model.Opt[model.Color]{set(0), set(0), set(0xFFFFFF)})
	parts["styles.xml"] = strings.NewReplacer(`loext:name="light1" loext:color="#203040"`, `loext:name="light1" loext:color="#FFFFFF"`,
		`loext:name="dark1" loext:color="#FFC0A0"`, `loext:name="dark1" loext:color="#000000"`).Replace(parts["styles.xml"])
	check("a theme of white and black", [2]model.Filling{{}, white}, [3]model.Opt[model.Color]{unset, unset, set(0xFFFFFF)})
	change(t, parts, "styles.xml", `<style:master-page style:name="Kells" `, `<style:master-page style:name="Kells" draw:style-name="Mdp1" `)
	check("a master of another background", [2]model.Filling{dark, white}, [3]model.Opt[model.Color]{set(0xFFFFFF), unset, set(0xFFFFFF)})
}
