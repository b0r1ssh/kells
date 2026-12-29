package odp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// drawnIn returns a rectangle at x filled with c.
func drawnIn(x int64, c model.Color) *model.Shape {
	return &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{X: x, Y: 360000, Width: 720000, Height: 360000}, Filling: model.Filling{HasFill: true, Fill: c}}
}

// pageNamesIn returns the names of the elements called element of part, in their order: those
// that people know them by, or else those of the file.
func pageNamesIn(part, element string) (names []string) {
	for _, s := range strings.Split(part, "<"+element+" ")[1:] {
		s, _, _ = strings.Cut(s, ">")
		_, name, ok := strings.Cut(s, `style:display-name="`)
		if !ok {
			_, name, _ = strings.Cut(s, `style:name="`)
		}
		name, _, _ = strings.Cut(name, `"`)
		names = append(names, name)
	}
	return names
}

// sameParts checks that the pages and the styles of got are those of want, but for the order
// of the fonts.
func sameParts(t *testing.T, got, want map[string]string) {
	t.Helper()
	for _, name := range []string{"styles.xml", "content.xml"} {
		_, g, _ := strings.Cut(got[name], "</office:font-face-decls>")
		_, w, _ := strings.Cut(want[name], "</office:font-face-decls>")
		i := 0
		for i < min(len(g), len(w)) && g[i] == w[i] {
			i++
		}
		if g != w {
			t.Errorf("%s has\n%s\nin place of\n%s", name, g[max(i-200, 0):min(i+300, len(g))], w[max(i-200, 0):min(i+300, len(w))])
		}
	}
}

// outlineOf returns the names of the masters of p, each before those of its layouts, then
// the layouts of its slides.
func outlineOf(p *model.Presentation) (masters, slides []string) {
	for _, m := range p.Masters {
		masters = append(masters, m.Name)
		for _, l := range m.Layouts {
			masters = append(masters, "- "+l.Name)
		}
	}
	for _, s := range p.Slides {
		slides = append(slides, s.Layout.Master.Name+": "+s.Layout.Name)
	}
	return masters, slides
}

// Each master has a master page, and each layout that draws or formats something: what
// kells wrote it reads as it was, and writes again alike.
func TestMasterPages(t *testing.T) {
	t.Parallel()

	th, other := model.DefaultTheme, model.DefaultTheme
	th.Colors[model.Accent1], other.Colors[model.Accent1], other.Fonts[model.BodyFont] = 0xC0504D, 0x156082, "Verdana"
	p := &model.Presentation{File: model.File{Theme: &th}}
	content, title, section, blank := p.Layout(model.TitleContentLayout), p.Layout(model.TitleLayout), p.Layout(model.SectionHeaderLayout), p.Layout(model.BlankLayout)
	m := p.Masters[0]
	m.Background = model.Filling{HasFill: true, Fill: th.At(model.Background2)}
	m.Shapes = append([]*model.Shape{drawnIn(0, th.At(model.Accent1))}, m.Shapes...)
	content.Shapes = append(content.Shapes, drawnIn(720000, th.At(model.Accent2)))
	section.HideMasterShapes, section.Background = true, model.Filling{HasFill: true, Fill: th.At(model.Accent3)}
	section.Shapes = append(section.Shapes, drawnIn(0, th.At(model.Accent4)))
	second := p.AddMaster(m.Name) // of the same name
	second.Theme, second.Layouts[0].Name = &other, "Title: Slide"
	second.Shapes = append(second.Shapes, drawnIn(1440000, other.At(model.Accent1)))
	for _, l := range []*model.Layout{content, title, section, blank, second.Layouts[0], content, content, content} {
		p.Slides = append(p.Slides, l.NewSlide())
	}
	dark, blue := *th.Swapped(), th
	blue.Colors[model.Accent2] = 0x0070C0
	p.Slides[5].Theme, p.Slides[6].Theme, p.Slides[7].Theme = &dark, &dark, &blue
	p.Slides[2].Background = model.Filling{HasFill: true, Fill: 0x203040}
	p.Slides[3].HideMasterShapes, p.Slides[4].Hidden = true, true

	parts := partsOf(t, p)
	want := []string{"Kells", "Kells: Title Slide", "Kells: Title and Content", "Kells: Section Header", "1_Kells", "1_Kells: Title: Slide", "1_Kells: Section Header", "Kells: Title and Content: 2", "Kells: Title and Content: 3"}
	if got := pageNamesIn(parts["styles.xml"], "style:master-page"); !slices.Equal(got, want) {
		t.Errorf("the master pages are %q, want %q", got, want)
	}
	got := presentationOf(t, parts)
	second.Name = "1_Kells"
	masters, slides := outlineOf(got)
	if wantMasters, wantSlides := outlineOf(p); !slices.Equal(masters, wantMasters) || !slices.Equal(slides, wantSlides) {
		t.Errorf("the masters read as %q and the layouts of the slides as %q, want %q and %q", masters, slides, wantMasters, wantSlides)
	}
	for i, page := range got.Pages() {
		shapes, background := page.Drawn()
		wantShapes, wantBackground := p.Pages()[i].Drawn()
		var fills, wantFills []model.Color
		for _, sh := range *shapes {
			fills = append(fills, sh.Fill)
		}
		for _, sh := range *wantShapes {
			wantFills = append(wantFills, sh.Fill)
		}
		if !slices.Equal(fills, wantFills) || *background != *wantBackground {
			t.Errorf("page %d reads with the shapes %x and the background %+v, want %x and %+v", i, fills, *background, wantFills, *wantBackground)
		}
		if th, want := page.OwnTheme(), p.Pages()[i].OwnTheme(); (th == nil) != (want == nil) || th != nil && *th != *want {
			t.Errorf("page %d reads with the theme %+v, want %+v", i, th, want)
		}
	}
	l, s := got.Slides[2].Layout, got.Slides[3]
	if !l.HideMasterShapes || got.Slides[0].Layout.HideMasterShapes || !s.HideMasterShapes || s.Hidden || !got.Slides[4].Hidden {
		t.Errorf("what hides the shapes of the master, or is hidden, reads otherwise: %+v, %+v", l, s)
	}
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], ` style:writing-mode="lr-tb"`, "") // which text has anyway
	sameParts(t, partsOf(t, got), parts)
}

// textOf returns a paragraph of text.
func textOf(text string) []*model.Paragraph {
	return []*model.Paragraph{{Runs: []*model.Run{{Text: text}}}}
}

// The placeholders of slides and of layouts that do not look as the styles of their page
// say have styles of their own, which vertical text needs whatever they say.
func TestLooksOfPlaceholders(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{SlideWidth: 6858000, SlideHeight: 9144000} // upright
	m := func() *model.Master { p.Complete(); return p.Masters[0] }()
	frame := func(i int) model.Rect {
		return model.Rect{X: 360000 * int64(i), Y: 8280000, Width: 360000, Height: 360000}
	}
	for i, role := range []model.Placeholder{model.DatePlaceholder, model.FooterPlaceholder, model.NumberPlaceholder} {
		m.Shapes = append(m.Shapes, &model.Shape{Placeholder: role, Index: role.MasterIndex(), Frame: frame(i)})
	}
	vertical, both, all := p.AddLayout(m, model.TitleContentLayout), p.AddLayout(m, model.TitleContentLayout), p.AddLayout(m, model.BlankLayout)
	vertical.Name, both.Name, all.Name = "Vertical Text", "Vertical Title and Text", "All"
	vertical.Shapes[1].Text = model.TextFrame{Direction: model.Vertical, Anchor: model.Some(model.VAlignMiddle), Insets: model.Some(model.Insets{Left: 36000, Top: 72000, Right: 108000, Bottom: 144000})}
	both.Shapes[0].Text.Direction, both.Shapes[1].Text.Direction = model.Vertical, model.Vertical
	for i, role := range []model.Placeholder{model.TextPlaceholder, model.PicturePlaceholder, model.TablePlaceholder, model.ChartPlaceholder, model.DiagramPlaceholder, model.MediaPlaceholder} {
		all.Shapes = append(all.Shapes, &model.Shape{Placeholder: role, Index: 20 + i, Frame: model.Rect{X: 360000 * int64(i), Width: 360000, Height: 360000}})
	}

	plain := p.Layout(model.TitleContentLayout).NewSlide()
	plain.Shapes[0].Paragraphs, plain.Shapes[1].Paragraphs = textOf("Title"), textOf("text")
	filled := p.Layout(model.TitleContentLayout).NewSlide()
	filled.Shapes[0].Filling = model.Filling{HasFill: true, Fill: 0xFFF2CC}
	filled.Shapes[1].Text.Direction, filled.Shapes[1].Paragraphs = model.Vertical, textOf("down")
	down := vertical.NewSlide()
	down.Shapes[1].Paragraphs = textOf("down")
	across := vertical.NewSlide()
	across.Shapes[1].Clears, across.Shapes[1].Text.Insets, across.Shapes[1].Paragraphs = model.ClearsDirection, model.Some(model.DefaultInsets), textOf("across")
	objects := all.NewSlide()
	objects.Shapes[1].Kind, objects.Shapes[1].Picture = model.PictureShape, seedPicture()
	objects.Shapes[2].Kind, objects.Shapes[2].Table = model.TableShape, seedTable()
	objects.Shapes[3].Paragraphs = textOf("in place of a chart")
	p.Slides = []*model.Slide{plain, filled, down, across, both.NewSlide(), objects}

	parts := partsOf(t, p)
	holds(t, parts, "styles.xml", `style:display-name="Kells: Vertical Text"><presentation:placeholder presentation:object="title"`, `<presentation:placeholder presentation:object="vertical_outline"`,
		`style:display-name="Kells: Vertical Title and Text"><presentation:placeholder presentation:object="vertical_title"`, `presentation:object="vertical_outline"`,
		`style:display-name="Kells: All"><presentation:placeholder presentation:object="text"`, `presentation:object="graphic"`, `presentation:object="table"`,
		`presentation:object="chart"`, `presentation:object="orgchart"`, `presentation:object="object"`, `style:print-orientation="portrait"`)
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], ` style:writing-mode="lr-tb"`, "")
	got := presentationOf(t, parts)
	sameParts(t, partsOf(t, got), parts)
	text := func(slide, shape int) model.TextFrame { return got.Slides[slide].Shapes[shape].Text }
	unset := model.TextFrame{}
	if text(0, 1) != unset || text(1, 1) != (model.TextFrame{Direction: model.Vertical}) || text(2, 1) != unset || text(4, 0) != unset {
		t.Errorf("the placeholders read with %+v, %+v, %+v and %+v", text(0, 1), text(1, 1), text(2, 1), text(4, 0))
	}
	if sh := got.Slides[3].Shapes[1]; sh.Clears != model.ClearsDirection || got.Shown(got.Slides[3], sh).Text.Direction != model.Horizontal {
		t.Errorf("the text that runs across reads as %+v, without %b", sh.Text, sh.Clears)
	}
	if f := got.Shown(got.Slides[2], got.Slides[2].Shapes[1]).Text; f.Direction != model.Vertical || f.Anchor != vertical.Shapes[1].Text.Anchor || f.Insets != vertical.Shapes[1].Text.Insets {
		t.Errorf("the vertical text reads as %+v, want %+v", f, vertical.Shapes[1].Text)
	}
	for i, sh := range got.Slides[5].Shapes {
		if want := objects.Shapes[i]; sh.Kind != want.Kind || sh.Placeholder != want.Placeholder && i != 3 || sh.Clears != 0 || len(sh.Paragraphs) != len(want.Paragraphs) {
			t.Errorf("object %d reads as %+v, want %+v", i, sh, want)
		}
	}
}

// impressFile returns the parts of a file as Impress writes them: its styles, the automatic
// ones of its master pages, these, the automatic styles of its slides, and these.
func impressFile(styles, masterStyles, masters, slideStyles, slides string) map[string]string {
	const spaces = ` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
		` xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"` +
		` xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:xlink="http://www.w3.org/1999/xlink"`
	return map[string]string{
		"styles.xml": `<office:document-styles` + spaces + `><office:styles>` + styles + `</office:styles><office:automatic-styles><style:page-layout style:name="PM1">` +
			`<style:page-layout-properties fo:page-width="28cm" fo:page-height="21cm"/></style:page-layout>` + masterStyles + `</office:automatic-styles><office:master-styles>` + masters + `</office:master-styles></office:document-styles>`,
		"content.xml": `<office:document-content` + spaces + `><office:automatic-styles>` + slideStyles + `</office:automatic-styles><office:body><office:presentation>` + slides + `</office:presentation></office:body></office:document-content>`,
	}
}

// frameOf returns a draw:frame of the presentation:class class, of the attributes attrs, at
// x, y of width by height centimetres, which holds content.
func frameOf(class, attrs, place, content string) string {
	at := strings.Fields(place)
	return `<draw:frame presentation:class="` + class + `" svg:x="` + at[0] + `cm" svg:y="` + at[1] + `cm" svg:width="` + at[2] + `cm" svg:height="` + at[3] + `cm" ` + attrs + `>` + content + `</draw:frame>`
}

// describe returns what the shapes of a page are: its placeholders by their role and their
// index, the others by their kind, with their text and their frame in centimetres.
func describe(shapes []*model.Shape) string {
	const cm = 360000
	roles := [...]string{"", "title", "subtitle", "content", "text", "picture", "table", "chart", "diagram", "media", "date", "footer", "number"}
	all := make([]string, 0, len(shapes))
	for _, sh := range shapes {
		s := roles[sh.Placeholder] + strconv.Itoa(sh.Index)
		if sh.Placeholder == model.NoPlaceholder {
			s = "shape" + strconv.Itoa(int(sh.Kind))
		}
		for _, p := range sh.Paragraphs {
			s += " " + strconv.Quote(p.Text())
		}
		f := sh.Frame
		all = append(all, s+fmt.Sprintf(" %d,%d %dx%d", f.X/cm, f.Y/cm, f.Width/cm, f.Height/cm))
	}
	return strings.Join(all, "; ")
}

// Impress has no layouts: slides get one of the placeholders that its page layouts or its
// master pages have, where the first of its slides puts them. What the slides have none of
// is not theirs: the empty footers, the thumbnails, and the objects that kells does not read.
func TestPagesOfImpress(t *testing.T) {
	t.Parallel()

	box := func(text string) string { return `<draw:text-box><text:p>` + text + `</text:p></draw:text-box>` }
	const empty, held = "<draw:text-box/>", `presentation:placeholder="true"`
	styles := `<style:style style:name="Default-title" style:family="presentation"><style:text-properties fo:font-size="44pt" fo:font-family="'Liberation Sans'"/></style:style>` +
		`<style:style style:name="Default-outline1" style:family="presentation"><style:text-properties fo:font-size="28pt" fo:font-family="'Liberation Serif'"/></style:style>` +
		`<style:style style:name="Default-background" style:family="presentation"><style:graphic-properties draw:fill="solid" draw:fill-color="#102030"/></style:style>` +
		`<style:presentation-page-layout style:name="AL1T0"><presentation:placeholder presentation:object="title" svg:x="2cm" svg:y="1cm" svg:width="3cm" svg:height="4cm"/>` +
		`<presentation:placeholder presentation:object="subtitle"/><presentation:placeholder presentation:object="handout"/></style:presentation-page-layout>` +
		`<style:presentation-page-layout style:name="AL2T3"><presentation:placeholder presentation:object="title"/><presentation:placeholder presentation:object="outline"/>` +
		`<presentation:placeholder presentation:object="object"/><presentation:placeholder presentation:object="footer"/></style:presentation-page-layout>`
	master := func(name, more string) string {
		return `<style:master-page style:name="` + name + `" style:page-layout-name="PM1" draw:style-name="Mdp1">` + frameOf("title", held, "1 1 26 3", empty) + more +
			`<presentation:notes>` + frameOf("notes", held, "1 1 5 5", empty) + `</presentation:notes></style:master-page>`
	}
	page := func(attrs, content string) string { return `<draw:page ` + attrs + `>` + content + `</draw:page>` }
	parts := impressFile(styles, `<style:style style:name="Mdp1" style:family="drawing-page"><style:drawing-page-properties draw:fill="solid" draw:fill-color="#FF0000"/></style:style>`,
		master("Default", frameOf("outline", held, "1 5 26 12", empty)+frameOf("footer", held, "9 19 9 1", empty))+
			master("Two_20_halves", frameOf("outline", held, "1 5 12 12", empty)+frameOf("outline", held, "15 5 12 12", empty)+frameOf("date-time", held, "1 19 9 1", empty)),
		`<style:style style:name="dp1" style:family="drawing-page"><style:drawing-page-properties presentation:background-visible="false"/></style:style>`,
		page(`draw:name="page1" draw:master-page-name="Default" presentation:presentation-page-layout-name="AL1T0"`,
			frameOf("title", "", "1 2 26 3", box("One"))+frameOf("subtitle", "", "1 6 26 11", box("sub")))+
			page(`draw:name="Second" draw:master-page-name="Default" presentation:presentation-page-layout-name="AL2T3"`,
				frameOf("title", "", "1 1 26 3", box("Two"))+frameOf("outline", "", "1 5 12 12", box("left"))+frameOf("outline", `presentation:user-transformed="true"`, "15 6 12 11", box("right"))+
					frameOf("footer", "", "9 19 9 1", box("my footer"))+frameOf("page-number", "", "20 19 9 1", box(""))+frameOf("text", "", "1 18 2 1", box("plain")))+
			page(`draw:name="page3" draw:master-page-name="Default" presentation:presentation-page-layout-name="AL2T3"`,
				frameOf("title", "", "1 1 26 3", box("Three"))+frameOf("chart", "", "1 5 12 12", `<draw:object xlink:href="./Object 1"/>`)+frameOf("outline", held, "15 6 12 11", empty)+frameOf("page", "", "1 1 1 1", box("a page")))+
			page(`draw:name="page5" draw:master-page-name="Two_20_halves"`,
				frameOf("title", "", "1 1 26 3", box("Four"))+frameOf("outline", "", "1 5 12 12", box("left"))+frameOf("object", held, "15 5 12 12", ""))+
			page(`draw:name="page5" draw:master-page-name="Missing"`, frameOf("outline", "", "1 5 26 12", box("text")))+
			page(`draw:name="page6" draw:style-name="dp1" draw:master-page-name="Two_20_halves"`, ""))
	p := presentationOf(t, parts)
	masters, slides := outlineOf(p)
	if want := []string{"Default", "- Title Slide", "- Two Content", "- Custom Layout", "Two halves", "- Two halves", "- Blank"}; !slices.Equal(masters, want) {
		t.Errorf("the masters read as %q, want %q", masters, want)
	}
	if want := []string{"Default: Title Slide", "Default: Two Content", "Default: Two Content", "Two halves: Two halves", "Default: Custom Layout", "Two halves: Blank"}; !slices.Equal(slides, want) {
		t.Errorf("the slides are of the layouts %q, want %q", slides, want)
	}
	check := func(what string, shapes []*model.Shape, want string) {
		t.Helper()
		if got := describe(shapes); got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	first, second := p.Masters[0], p.Masters[1]
	check("the first master", first.Shapes, "title0 1,1 26x3; content1 1,5 26x12; footer3 9,19 9x1")
	check("the title layout", first.Layouts[0].Shapes, "title0 1,2 26x3; subtitle1 1,6 26x11; footer10 9,19 9x1")
	check("the layout of two halves", first.Layouts[1].Shapes, "title0 1,1 26x3; content1 1,5 12x12; content2 15,6 12x11; footer10 9,19 9x1")
	check("the second master", second.Shapes, "title0 1,1 26x3; content1 1,5 12x12; date2 1,19 9x1")
	check("the layout of its own", second.Layouts[0].Shapes, "title0 1,1 26x3; content1 1,5 12x12; content2 15,5 12x12; date10 1,19 9x1")
	for i, want := range []string{
		`title0 "One" 1,2 26x3; subtitle1 "sub" 1,6 26x11`,
		`title0 "Two" 1,1 26x3; content1 "left" 1,5 12x12; content2 "right" 15,6 12x11; shape0 "my footer" 9,19 9x1; shape0 "plain" 1,18 2x1`,
		`title0 "Three" 1,1 26x3; content2 15,6 12x11`,
		`title0 "Four" 1,1 26x3; content1 "left" 1,5 12x12; content2 15,5 12x12`,
		`content1 "text" 1,5 26x12`, ``,
	} {
		check("slide "+strconv.Itoa(i+1), p.Slides[i].Shapes, want)
	}
	if names := []string{p.Slides[0].Name, p.Slides[1].Name, p.Slides[3].Name, p.Slides[4].Name}; !slices.Equal(names, []string{"", "Second", "page5", ""}) {
		t.Errorf("the slides are called %q", names)
	}
	if a, b, c := first.Background.Fill, second.Background.Fill, p.Slides[5].Background.Fill; a != 0x102030 || b != 0xFF0000 || c != 0xFFFFFF {
		t.Errorf("the backgrounds are %x, %x and %x", a, b, c)
	}
	if w, h := p.SlideSize(); w != 28*360000 || h != 21*360000 {
		t.Errorf("the slides are of %d by %d", w, h)
	}
	if o := p.Original; o == nil || string(o.Fragments[evenLines]) != "false" {
		t.Errorf("the spacing of the lines of the file is not kept: %+v", o)
	}
	holds(t, partsOf(t, p), "styles.xml", `<style:default-style style:family="graphic"><style:paragraph-properties style:font-independent-line-spacing="false"/>`)
}

// The lines of a presentation have the height that most of its shapes of text say, for those
// that LibreOffice makes of PowerPoint's to stay as they are, and its own too.
func TestHeightOfLines(t *testing.T) {
	t.Parallel()

	const style = `<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties style:font-independent-line-spacing="true"/></style:style>`
	box := func(attrs, text string) string {
		return frameOf("", attrs, "1 1 9 3", "<draw:text-box><text:p>"+text+"</text:p></draw:text-box>")
	}
	even, plain, empty := box(`draw:text-style-name="P1"`, "text"), box("", "text"), box("", "")
	for _, tt := range []struct{ shapes, want string }{
		{even + empty + empty, "true"}, {even + plain + even, "true"}, {plain + even, "false"}, {empty, "false"},
	} {
		p := presentationOf(t, impressFile("", "", `<style:master-page style:name="M" style:page-layout-name="PM1"/>`, style, `<draw:page draw:master-page-name="M">`+tt.shapes+`</draw:page>`))
		holds(t, partsOf(t, p), "styles.xml", `<style:default-style style:family="graphic"><style:paragraph-properties style:font-independent-line-spacing="`+tt.want+`"/>`)
	}
}

// A file without master pages has one that holds nothing.
func TestFileWithoutMasterPage(t *testing.T) {
	t.Parallel()

	parts := impressFile("", "", "", "", `<draw:page>`+frameOf("title", "", "1 1 26 3", "<draw:text-box><text:p>One</text:p></draw:text-box>")+`</draw:page>`)
	for _, styles := range []string{parts["styles.xml"], ""} {
		if parts["styles.xml"] = styles; styles == "" {
			delete(parts, "styles.xml")
		}
		p := presentationOf(t, parts)
		if got := describe(p.Slides[0].Shapes); got != `title0 "One" 1,1 26x3` || len(p.Masters) != 1 || len(p.Masters[0].Shapes) != 0 || p.Slides[0].Layout.Kind != model.TitleOnlyLayout {
			t.Errorf("the slide reads with %s, of a master with %s", got, describe(p.Masters[0].Shapes))
		}
		sameParts(t, partsOf(t, presentationOf(t, partsOf(t, p))), partsOf(t, p))
	}
}

// Groups are written with their shapes where they are on the page, on masters and on slides:
// connectors join these, and clicks on them lead where they did.
func TestGroupsOfPages(t *testing.T) {
	t.Parallel()

	group := func(shapes ...*model.Shape) *model.Shape {
		return &model.Shape{Kind: model.GroupShape, Frame: model.Rect{X: 360000, Y: 720000, Width: 1440000, Height: 720000}, Alt: "group", Shapes: shapes}
	}
	line := func(from, to *model.Shape) *model.Shape {
		return &model.Shape{Kind: model.LineShape, Frame: model.Rect{X: 1080000, Y: 1260000, Width: 720000, Height: 360000},
			HasLine: true, LineWidth: 12700, Start: model.Connection{Shape: from, Site: 3}, End: model.Connection{Shape: to, Site: 1}}
	}
	p := &model.Presentation{}
	blank := p.Layout(model.BlankLayout)
	nested := make([]*model.Shape, 0, 6)
	for _, page := range []*model.Shape{drawnIn(0, 0xC00000), drawnIn(0, 0x00C000)} {
		other, away := drawnIn(720000, 0x0000C0), drawnIn(2880000, 0xC0C000)
		nested = append(nested, group(group(page, other)), away, line(page, away))
	}
	last := group(drawnIn(0, 0))
	for range model.MaxGroupDepth { // one deeper than any group read
		last = group(drawnIn(0, 0), last)
	}
	m := p.Masters[0]
	m.Shapes = append(m.Shapes, nested[:3]...)
	s := blank.NewSlide()
	s.Shapes = append(nested[3:6:6], last)
	p.Slides = []*model.Slide{s}
	for _, g := range []*model.Shape{nested[0], nested[3]} {
		g.Action = model.Action{Kind: model.SlideAction, Slide: s}
	}
	nested[1].ThreeD = model.ThreeD{Camera: "perspectiveRelaxed", Depth: 360000}

	parts := partsOf(t, p)
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], ` style:writing-mode="lr-tb"`, "")
	got := presentationOf(t, parts)
	sameParts(t, partsOf(t, got), parts)
	for name, shapes := range map[string][]*model.Shape{"master": got.Masters[0].Shapes[2:], "slide": got.Slides[0].Shapes} {
		joined := shapes[0].Shapes[0].Shapes[0]
		if c := shapes[2]; c.Start != (model.Connection{Shape: joined, Site: 3}) || c.End != (model.Connection{Shape: shapes[1], Site: 1}) {
			t.Errorf("%s: the connector joins %+v and %+v", name, c.Start, c.End)
		}
		if a := shapes[0].Action; a.Kind != model.SlideAction || a.Slide != got.Slides[0] || shapes[0].Alt != "group" {
			t.Errorf("%s: the group reads as %+v", name, shapes[0])
		}
	}
	if d := got.Masters[0].Shapes[3].ThreeD.Depth; d != 360000 {
		t.Errorf("the extruded shape reads with the depth %d", d)
	}
	depth := 0
	for sh := got.Slides[0].Shapes[3]; sh.Kind == model.GroupShape; sh = sh.Shapes[len(sh.Shapes)-1] {
		depth++
	}
	if depth != model.MaxGroupDepth {
		t.Errorf("the groups read %d deep, want %d", depth, model.MaxGroupDepth)
	}
}
