package pptx

import (
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
)

// names returns the names of the parts whose names start with prefix, in order.
func names(parts map[string]string, prefix string) []string {
	var out []string
	for name := range parts {
		if strings.HasPrefix(name, prefix) && !strings.Contains(name, "/_rels/") {
			out = append(out, strings.TrimPrefix(name, prefix))
		}
	}
	slices.Sort(out)
	return out
}

// Masters and layouts are added and removed with their parts, and have IDs of their own.
func TestAddAndRemoveMasters(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	first := p.Layout(model.TitleLayout).Master
	second := p.AddMaster("Second")
	own := model.DefaultTheme.WithColor(model.Accent1, 0x156082)
	p.ChangeMasterTheme(second, own)
	p.Slides = []*model.Slide{first.Layouts[0].NewSlide(), second.Layouts[1].NewSlide()}
	parts := partsOf(t, p)
	holds(t, parts, presentationName, `<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/><p:sldMasterId id="2147483649" r:id="rId2"/></p:sldMasterIdLst>`)
	holds(t, parts, masterName, `<p:sldMaster xmlns:a=`, `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld>`, `<p:sldLayoutId id="2147483650" r:id="rId1"/>`, `<p:sldLayoutId id="2147483655" r:id="rId6"/></p:sldLayoutIdLst>`)
	holds(t, parts, "ppt/slideMasters/slideMaster2.xml", ` preserve="1"><p:cSld>`, `<p:sldLayoutId id="2147483656" r:id="rId1"/>`)
	holds(t, parts, "ppt/theme/theme2.xml", ` name="Second"`, `<a:accent1><a:srgbClr val="156082"/>`)
	holds(t, parts, "ppt/slides/_rels/slide2.xml.rels", "../slideLayouts/slideLayout8.xml")

	got := presentationOf(t, parts)
	if m := got.Masters; len(m) != 2 || m[0].Name != "Kells" || m[1].Name != "Second" || m[0].Theme != nil || m[1].Theme == nil || *m[1].Theme != own || len(m[1].Layouts) != 6 || got.Slides[1].Layout != m[1].Layouts[1] {
		t.Fatalf("the masters are read as %+v", m)
	}
	if again := partsOf(t, got); again[masterName] != parts[masterName] || again["ppt/slideMasters/slideMaster2.xml"] != parts["ppt/slideMasters/slideMaster2.xml"] || again[presentationName] != parts[presentationName] {
		t.Error("masters that do not change are written otherwise")
	}

	// A layout more takes the next ID, whatever master it is of; one less leaves its own.
	extra := got.AddLayout(got.Masters[0], model.OtherLayout)
	extra.Name = "Extra"
	again := partsOf(t, got)
	holds(t, again, masterName, `<p:sldLayoutId id="2147483655" r:id="rId6"/><p:sldLayoutId id="2147483662" r:id="rId8"/></p:sldLayoutIdLst>`)
	holds(t, again, "ppt/slideLayouts/slideLayout13.xml", ` preserve="1"><p:cSld name="Extra">`, `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
	holds(t, again, "[Content_Types].xml", `/ppt/slideLayouts/slideLayout13.xml`)
	got.Masters[0].Layouts = slices.Delete(got.Masters[0].Layouts, 1, 3)
	again = partsOf(t, got)
	holds(t, again, masterName, `<p:sldLayoutId id="2147483650" r:id="rId1"/><p:sldLayoutId id="2147483653" r:id="rId4"/>`)
	if n := names(again, "ppt/slideLayouts/"); len(n) != 11 || slices.Contains(n, "slideLayout2.xml") || again["ppt/slideLayouts/_rels/slideLayout2.xml.rels"] != "" || strings.Contains(again["ppt/slideMasters/_rels/slideMaster1.xml.rels"], "slideLayout2.xml") {
		t.Errorf("the layouts left are %q", n)
	}

	// Without the first master, the theme of the second one is that of the presentation.
	got = presentationOf(t, parts)
	got.SetLayout(got.Slides[0], got.Masters[1].Layouts[0])
	got.RemoveMaster(got.Masters[0])
	again = partsOf(t, got)
	if m, l, th := names(again, "ppt/slideMasters/"), names(again, "ppt/slideLayouts/"), names(again, "ppt/theme/"); !slices.Equal(m, []string{"slideMaster2.xml"}) || len(l) != 6 || !slices.Equal(th, []string{"theme2.xml"}) {
		t.Errorf("the parts left are %q, %q and %q", m, l, th)
	}
	holds(t, again, "ppt/_rels/presentation.xml.rels", "slideMasters/slideMaster2.xml", "theme/theme2.xml")
	if last := presentationOf(t, again); *last.Theme != own || len(last.Masters) != 1 || last.Masters[0].Theme != nil {
		t.Errorf("the theme left is %+v", last.Theme)
	}
}

// A layout and a slide in other colors than their master swap its map when they can, or
// override its theme.
func TestOwnThemesOfPages(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	l, blank := p.Layout(model.TitleContentLayout), p.Layout(model.BlankLayout)
	dark, green := *model.DefaultTheme.Swapped(), model.DefaultTheme.WithColor(model.Accent1, 0x00B050)
	l.Theme = &dark
	l.Background = model.Filling{HasFill: true, Fill: dark.At(model.Background1)}
	s, other, third := l.NewSlide(), blank.NewSlide(), blank.NewSlide()
	s.Shapes[0].Paragraphs = []*model.Paragraph{{Runs: []*model.Run{{Text: "title", Format: model.RunFormat{Color: model.Some(dark.At(model.Text1))}}}}}
	other.Theme, third.Theme = &green, &green
	other.Shapes = []*model.Shape{{Kind: model.DrawnShape, Frame: model.Rect{Width: 5, Height: 5}, Filling: model.Filling{HasFill: true, Fill: green.At(model.Accent1)}}}
	p.Slides = []*model.Slide{s, other, third, blank.NewSlide()}
	parts := partsOf(t, p)
	const swapped = `<p:clrMapOvr><a:overrideClrMapping bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1"`
	holds(t, parts, contentLayoutName, `<a:schemeClr val="bg1"/>`, swapped)
	holds(t, parts, slideName(0), `<a:schemeClr val="tx1"/>`, swapped)
	holds(t, parts, slideName(1), `<a:schemeClr val="accent1"/>`, `<p:clrMapOvr><a:overrideClrMapping bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2"`)
	holds(t, parts, slideName(3), `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`)
	holds(t, parts, "ppt/theme/themeOverride1.xml", `<a:accent1><a:srgbClr val="00B050"/></a:accent1>`)
	for _, i := range []string{"2", "3"} {
		holds(t, parts, "ppt/slides/_rels/slide"+i+".xml.rels", relThemeOverride, "../theme/themeOverride1.xml")
	}
	if n := names(parts, "ppt/theme/"); len(n) != 2 {
		t.Errorf("the themes are in %q", n)
	}

	got := presentationOf(t, parts)
	if th := got.ThemeOf(got.Slides[0]); got.Slides[0].Theme != nil || th == nil || *th != dark || got.Slides[0].Layout.Theme == nil {
		t.Errorf("the first slide is of theme %+v", th)
	}
	if th := got.Slides[1].Theme; th == nil || *th != green || got.Slides[1].Shapes[0].Fill != green.At(model.Accent1) || got.Slides[3].Theme != nil {
		t.Errorf("the second slide is of theme %+v", th)
	}
	again := partsOf(t, got)
	for _, name := range []string{contentLayoutName, slideName(0), slideName(1), slideName(2), slideName(3), "ppt/theme/themeOverride1.xml"} {
		if again[name] != parts[name] {
			t.Errorf("%s is written again as\n%s", name, again[name])
		}
	}

	// A layout that no longer has a theme of its own takes the colors of its master.
	got.InTheme(got.Slides[0].Layout, nil)
	got.Slides[0].Layout.Theme = nil
	again = partsOf(t, got)
	holds(t, again, contentLayoutName, `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
}

// Two masters of one part of theme share it until one changes; a part damaged is replaced.
func TestSharedThemes(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	p.Slides = []*model.Slide{p.Layout(model.TitleLayout).NewSlide()}
	p.AddMaster("Second")
	parts := partsOf(t, p)
	const rels, second = "ppt/slideMasters/_rels/slideMaster2.xml.rels", "ppt/slideMasters/slideMaster2.xml"
	change(t, parts, rels, "theme2.xml", "theme1.xml")
	delete(parts, "ppt/theme/theme2.xml")
	change(t, parts, "[Content_Types].xml", `<Override PartName="/ppt/theme/theme2.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`, "")

	got := presentationOf(t, parts)
	if got.Masters[0].Name != "Kells" || got.Masters[1].Name != "Kells" || got.Masters[1].Theme != nil {
		t.Fatalf("the masters of one theme are %+v and %+v", got.Masters[0], got.Masters[1])
	}
	if again := partsOf(t, got); again[themeName] != parts[themeName] || again[rels] != parts[rels] {
		t.Error("the theme shared is written otherwise")
	}
	own := model.DefaultTheme.WithColor(model.Accent2, 0x123456)
	got.ChangeMasterTheme(got.Masters[1], own)
	again := partsOf(t, got)
	if again[themeName] != parts[themeName] {
		t.Error("the theme of the first master changes with that of the second")
	}
	holds(t, again, rels, "../theme/theme2.xml")
	holds(t, again, "ppt/theme/theme2.xml", `<a:accent2><a:srgbClr val="123456"/>`)
	if last := presentationOf(t, again); last.Theme != nil || last.Masters[1].Theme == nil || *last.Masters[1].Theme != own {
		t.Errorf("the themes are read as %+v and %+v", last.Theme, last.Masters[1].Theme)
	}

	// The name of a master is that of its theme.
	got = presentationOf(t, again)
	got.Masters[1].Name = "Renamed & more"
	holds(t, partsOf(t, got), "ppt/theme/theme2.xml", ` name="Renamed &amp; more"`)

	parts[themeName] = `<a:theme xmlns:a="` + opc.NSDrawing + `"><a:themeElements>`
	got = presentationOf(t, parts)
	model.ChangeTheme(got, own)
	again = partsOf(t, got)
	if th := presentationOf(t, again).Theme; th == nil || *th != own {
		t.Errorf("the theme in place of one damaged is read as %+v", th)
	}
}

// The masters of notes and of handouts of the theme of the presentation follow it.
func TestThemeOfHandouts(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{Slides: []*model.Slide{{Notes: []*model.Paragraph{{Runs: []*model.Run{{Text: "notes"}}}}}}}
	parts := partsOf(t, p)
	const handout, theme = "ppt/handoutMasters/handoutMaster1.xml", "ppt/theme/theme3.xml"
	parts[handout] = `<p:handoutMaster xmlns:a="` + opc.NSDrawing + `" xmlns:p="` + nsP + `"><p:cSld><p:spTree/></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:handoutMaster>`
	parts["ppt/handoutMasters/_rels/handoutMaster1.xml.rels"] = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + opc.RelTheme + `" Target="../theme/theme3.xml"/></Relationships>`
	parts[theme] = dml.ThemeXML(&model.DefaultTheme, dml.DefaultColorMap)
	change(t, parts, "[Content_Types].xml", "</Types>", `<Override PartName="/`+handout+`" ContentType="application/vnd.openxmlformats-officedocument.presentationml.handoutMaster+xml"/><Override PartName="/`+theme+`" ContentType="`+opc.TypeTheme+`"/></Types>`)
	change(t, parts, presentationName, "<p:sldIdLst>", `<p:handoutMasterIdLst><p:handoutMasterId r:id="rIdHandout"/></p:handoutMasterIdLst><p:sldIdLst>`)
	change(t, parts, "ppt/_rels/presentation.xml.rels", "</Relationships>", `<Relationship Id="rIdHandout" Type="`+relHandoutMaster+`" Target="handoutMasters/handoutMaster1.xml"/></Relationships>`)
	got := presentationOf(t, parts)
	model.ChangeTheme(got, got.Theme.WithColor(model.Accent1, 0xC0504D))
	again := partsOf(t, got)
	if again[handout] != parts[handout] {
		t.Errorf("the master of handouts is written\n%s", again[handout])
	}
	holds(t, again, presentationName, `<p:handoutMasterIdLst><p:handoutMasterId r:id="rId`)
	for _, name := range []string{themeName, notesThemeName, theme} {
		holds(t, again, name, `<a:accent1><a:srgbClr val="C0504D"/>`)
	}
}

// What the pages above slides link to are pictures, slides and pages of the web.
func TestLinksOfMasters(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	l := p.Layout(model.TitleContentLayout)
	first, last := l.NewSlide(), l.NewSlide()
	p.Slides = []*model.Slide{first, last}
	frame := model.Rect{Width: model.Inch, Height: model.Inch}
	pic := seedPicture()
	l.Master.Shapes = append(l.Master.Shapes,
		&model.Shape{Kind: model.PictureShape, Frame: frame, Picture: pic, Action: model.Action{Kind: model.SlideAction, Slide: last}},
		&model.Shape{Kind: model.DrawnShape, Frame: frame, Action: model.Action{Kind: model.LinkAction, Target: "https://example.com"}},
		&model.Shape{Kind: model.DrawnShape, Frame: frame, Action: model.Action{Kind: model.NextSlideAction}})
	l.Master.Background = model.Filling{HasFill: true, FillPicture: &model.PictureFill{Picture: pic}}
	l.Shapes[1].Filling = model.Filling{HasFill: true, FillPicture: &model.PictureFill{Picture: pic, Tiled: true}}
	l.Shapes[1].Levels = model.TextLevels{{Label: model.Some(model.ListLevel{Style: model.NumBullet, Picture: pic})}}
	parts := partsOf(t, p)
	if n := names(parts, "ppt/media/"); !slices.Equal(n, []string{"image1.png"}) {
		t.Errorf("the picture is in %q", n)
	}
	holds(t, parts, masterName, `<p:bgPr><a:blipFill`, `<a:blip r:embed="rId`, `action="ppaction://hlinksldjump"`, `<a:hlinkClick r:id="rId`, `<a:hlinkClick r:id="" action="ppaction://hlinkshowjump?jump=nextslide"/>`)
	holds(t, parts, contentLayoutName, `<a:blipFill`, `<a:tile `, `<a:buBlip><a:blip r:embed="rId`)

	got := presentationOf(t, parts)
	shapes := got.Masters[0].Shapes
	if len(shapes) != 5 || shapes[2].Action.Slide != got.Slides[1] || shapes[3].Action.Target != "https://example.com" || shapes[4].Action.Kind != model.NextSlideAction || got.Masters[0].Background.FillPicture == nil {
		t.Fatalf("the shapes of the master are read otherwise, on %+v", got.Masters[0].Background)
	}
	if lv := got.Slides[0].Layout.Shapes[1].Levels; len(lv) == 0 || lv[0].Label.Value.Picture == nil {
		t.Errorf("the bullet of the layout is read as %+v", lv)
	}
	if again := partsOf(t, got); again[masterName] != parts[masterName] || again["ppt/slideMasters/_rels/slideMaster1.xml.rels"] != parts["ppt/slideMasters/_rels/slideMaster1.xml.rels"] {
		t.Error("the master that links is written otherwise")
	}

	// The links follow the slides, whose parts have other names once they move.
	got.Slides[0], got.Slides[1] = got.Slides[1], got.Slides[0]
	again := partsOf(t, got)
	if s := again["ppt/slideMasters/_rels/slideMaster1.xml.rels"]; again[masterName] != parts[masterName] || !strings.Contains(s, "../slides/slide1.xml") || strings.Contains(s, "slide2.xml") {
		t.Errorf("the master links to\n%s", s)
	}
	got.Slides[0], got.Slides[1] = got.Slides[1], got.Slides[0]

	// A slide removed is no longer linked to, nor what a shape removed shows.
	got.Slides = got.Slides[:1]
	again = partsOf(t, got)
	if strings.Contains(again[masterName], "hlinksldjump") || !strings.Contains(again[masterName], "hlinkshowjump") || strings.Contains(again["ppt/slideMasters/_rels/slideMaster1.xml.rels"], "slides/") {
		t.Errorf("a shape of the master leads to a slide removed:\n%s", again[masterName])
	}
	shapes = got.Masters[0].Shapes
	shapes[4].Frame.X = 9
	got.Masters[0].Shapes = slices.Delete(shapes, 3, 4)
	again = partsOf(t, got)
	if s := again["ppt/slideMasters/_rels/slideMaster1.xml.rels"]; strings.Contains(s, "example.com") || strings.Contains(s, "slides/") {
		t.Errorf("the master links to what is gone:\n%s", s)
	}
	if strings.Contains(again[masterName], "hlinksldjump") {
		t.Errorf("a shape leads to a slide removed:\n%s", again[masterName])
	}
}

// The clicks of the text of a layout, which kells does not read, follow the slides too, and go
// with those removed.
func TestClicksOfText(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	l := p.Layout(model.TitleLayout)
	p.Slides = []*model.Slide{l.NewSlide(), l.NewSlide()}
	parts := partsOf(t, p)
	const rels = "ppt/slideLayouts/_rels/slideLayout1.xml.rels"
	click := func(id string) string {
		return `<a:rPr><a:hlinkClick xmlns:r2="http://schemas.openxmlformats.org/officeDocument/2006/relationships" tooltip="a > b" r2:id="` + id + `" action="ppaction://hlinksldjump"><a:extLst/></a:hlinkClick>` +
			`<a:hlinkMouseOver r:id='` + id + `' action="ppaction://hlinksldjump"/></a:rPr>`
	}
	text := func(rPr string) string { return `<a:p><a:r>` + rPr + `<a:t>go</a:t></a:r></a:p>` }
	change(t, parts, titleLayoutName, `<a:p><a:r><a:rPr lang="en-US"/><a:t>Click to edit Master title style</a:t></a:r></a:p>`, text(click("rId21"))+text(click("rId22")))
	link := func(id, slide string) string {
		return `<Relationship Id="` + id + `" Type="` + relSlide + `" Target="../slides/` + slide + `"/>`
	}
	change(t, parts, rels, "</Relationships>", link("rId21", "slide1.xml")+link("rId22", "slide2.xml")+"</Relationships>")

	got := presentationOf(t, parts)
	got.Slides[0], got.Slides[1] = got.Slides[1], got.Slides[0]
	again := partsOf(t, got)
	if again[titleLayoutName] != parts[titleLayoutName] {
		t.Errorf("the layout is written\n%s", again[titleLayoutName])
	}
	holds(t, again, rels, link("rId21", "slide2.xml"), link("rId22", "slide1.xml"))

	got.Slides = got.Slides[:1] // the second one
	again = partsOf(t, got)
	if want := strings.Replace(parts[titleLayoutName], click("rId21"), "<a:rPr></a:rPr>", 1); again[titleLayoutName] != want {
		t.Errorf("without the slide, the layout is written\n%s\nwant\n%s", again[titleLayoutName], want)
	}
	if s := again[rels]; strings.Contains(s, "rId21") || !strings.Contains(s, link("rId22", "slide1.xml")) {
		t.Errorf("without the slide, the layout links to\n%s", s)
	}
}

// The placeholders of masters and of layouts have the prompts of PowerPoint, which are no text
// of theirs; what a layout has in their place shows in the slides that are empty there.
func TestPrompts(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	l := p.Layout(model.TitleContentLayout)
	l.Shapes = append(l.Shapes, &model.Shape{Placeholder: model.PicturePlaceholder, Index: 2, Frame: model.Rect{Width: 9, Height: 9}})
	p.Slides = []*model.Slide{l.NewSlide()}
	parts := partsOf(t, p)
	prompt := func(level, text string) string {
		return `<a:p>` + level + `<a:r><a:rPr lang="en-US"/><a:t>` + text + `</a:t></a:r></a:p>`
	}
	title := prompt("", "Click to edit Master title style")
	content := prompt("", "Click to edit Master text styles") + prompt(`<a:pPr lvl="1"/>`, "Second level") + prompt(`<a:pPr lvl="2"/>`, "Third level") +
		prompt(`<a:pPr lvl="3"/>`, "Fourth level") + prompt(`<a:pPr lvl="4"/>`, "Fifth level") + `</p:txBody>`
	const none = `<a:p><a:endParaRPr lang="en-US"/></a:p>`
	holds(t, parts, masterName, title, content)
	holds(t, parts, contentLayoutName, title, content, `type="pic"`, none)
	if strings.Contains(parts[slideName(0)], "Click to") {
		t.Errorf("the slide has the prompts:\n%s", parts[slideName(0)])
	}

	got := presentationOf(t, parts)
	l = got.Slides[0].Layout
	for _, sh := range slices.Concat(got.Masters[0].Shapes, l.Shapes) {
		if len(sh.Paragraphs) != 0 {
			t.Errorf("placeholder %d is read with %d paragraphs", sh.Placeholder, len(sh.Paragraphs))
		}
	}

	// The prompt of a layout takes the place of that of PowerPoint, and back.
	l.Shapes[0].Paragraphs = []*model.Paragraph{{Runs: []*model.Run{{Text: "Name of the project"}}}}
	again := partsOf(t, got)
	want := strings.NewReplacer(`<p:ph type="title"/>`, `<p:ph type="title" hasCustomPrompt="1"/>`, title, `<a:p><a:r><a:t>Name of the project</a:t></a:r></a:p>`).Replace(parts[contentLayoutName])
	if again[contentLayoutName] != want {
		t.Errorf("with a prompt of its own, the layout is written\n%s\nwant\n%s", again[contentLayoutName], want)
	}
	got = presentationOf(t, again)
	l = got.Slides[0].Layout
	if ps := l.Shapes[0].Paragraphs; len(ps) != 1 || ps[0].Runs[0].Text != "Name of the project" || len(l.Shapes[1].Paragraphs) != 0 {
		t.Fatalf("the prompt of the layout is read as %+v", ps)
	}
	l.Shapes[0].Paragraphs = nil
	if again = partsOf(t, got); again[contentLayoutName] != parts[contentLayoutName] {
		t.Errorf("without its prompt, the layout is written\n%s\nwant\n%s", again[contentLayoutName], parts[contentLayoutName])
	}
}

// Placeholders of a slide take the place and the look of those of its layout, by their index
// or their role; those of the footer, and those of a group, are text boxes.
func TestReadPlaceholders(t *testing.T) {
	t.Parallel()

	p := &model.Presentation{}
	l := p.Layout(model.TwoContentLayout)
	l.Shapes = append(l.Shapes, &model.Shape{Placeholder: model.FooterPlaceholder, Index: 11, Frame: model.Rect{X: 9, Y: 9, Width: 9, Height: 9}})
	l.Shapes[1].Filling = model.Filling{HasFill: true, Fill: 0xFFFF00}
	s := l.NewSlide()
	s.Name = "Two & more"
	p.Slides = []*model.Slide{s}
	parts := partsOf(t, p)
	holds(t, parts, slideName(0), `<p:cSld name="Two &amp; more">`)
	ph := func(id, attrs, spPr, text string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="` + id + `" name="x"/><p:cNvSpPr/><p:nvPr><p:ph ` + attrs + `/></p:nvPr></p:nvSpPr><p:spPr>` + spPr + `</p:spPr><p:txBody><a:bodyPr/><a:p>` + text + `</a:p></p:txBody></p:sp>`
	}
	run := `<a:r><a:t>text</a:t></a:r>`
	change(t, parts, slideName(0), "</p:spTree>", ph("20", `type="ftr" idx="11"`, "", run)+ph("21", `type="dt" idx="10"`, "", "")+
		`<p:grpSp><p:nvGrpSpPr><p:cNvPr id="22" name="g"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill></p:grpSpPr>`+
		ph("23", `idx="2"`, `<a:xfrm><a:off x="1" y="2"/><a:ext cx="3" cy="4"/></a:xfrm><a:prstGeom prst="rect"/><a:grpFill/>`, run)+`</p:grpSp></p:spTree>`)
	got := presentationOf(t, parts).Slides[0]
	if got.Name != "Two & more" || len(got.Shapes) != 5 {
		t.Fatalf("the slide %q has %d shapes", got.Name, len(got.Shapes))
	}
	of := got.Layout.Shapes
	for i := range 3 {
		if sh := got.Shapes[i]; sh.Placeholder != of[i].Placeholder || sh.Index != of[i].Index || sh.Frame != of[i].Frame || sh.HasFill {
			t.Errorf("placeholder %d is read as %+v", i, sh)
		}
	}
	footer, group := got.Shapes[3], got.Shapes[4]
	if footer.Placeholder != model.NoPlaceholder || footer.Kind != model.TextBoxShape || footer.Frame != of[3].Frame || footer.Paragraphs[0].Text() != "text" {
		t.Errorf("the footer is read as %+v", footer)
	}
	if sh := group.Shapes[0]; sh.Placeholder != model.NoPlaceholder || sh.Fill != 0x00FF00 {
		t.Errorf("the placeholder of a group is read as %+v", sh)
	}
}

// Layouts say what they are by their type, or else by their placeholders, and slides take the
// kind of title of theirs.
func TestLayoutsWithoutType(t *testing.T) {
	t.Parallel()

	for _, centered := range []bool{true, false} {
		p := &model.Presentation{}
		l := p.Layout(model.TitleLayout)
		s := l.NewSlide()
		s.Shapes[0].Paragraphs = []*model.Paragraph{{Runs: []*model.Run{{Text: "title"}}}}
		p.Slides = []*model.Slide{s}
		parts := partsOf(t, p)
		change(t, parts, titleLayoutName, ` type="title" `, " ")
		typ := `<p:ph type="ctrTitle"/>`
		if !centered {
			typ = `<p:ph type="title"/>`
			change(t, parts, titleLayoutName, `<p:ph type="ctrTitle"/>`, typ)
			change(t, parts, slideName(0), `<p:ph type="ctrTitle"/>`, typ)
		}
		got := presentationOf(t, parts)
		if kind := got.Slides[0].Layout.Kind; kind != model.TitleLayout {
			t.Errorf("a layout of a title and a subtitle is of kind %v", kind)
		}
		again := partsOf(t, got)
		holds(t, again, slideName(0), typ)
		got.Slides[0].Layout.Shapes[1].Frame.X = 7
		if again = partsOf(t, got); strings.Contains(again[titleLayoutName], ` type="title" preserve`) {
			t.Errorf("the layout changed takes a type:\n%s", again[titleLayoutName])
		}
		holds(t, again, titleLayoutName, typ, `<a:off x="7" `)
	}
}

// Files that lack masters or layouts, or name some they lack, are read with what they have.
func TestIncompleteMasters(t *testing.T) {
	t.Parallel()

	fresh := func() map[string]string {
		p := &model.Presentation{}
		p.Slides = []*model.Slide{p.Layout(model.TitleLayout).NewSlide()}
		p.Slides[0].Shapes[0].Paragraphs = []*model.Paragraph{{Runs: []*model.Run{{Text: "title"}}}}
		return partsOf(t, p)
	}
	for _, c := range []struct {
		name            string
		edit            func(parts map[string]string)
		masters, layout int
	}{
		{"a master that names a layout it lacks", func(parts map[string]string) { delete(parts, layoutName) }, 1, 5},
		{"a master that names no layout", func(parts map[string]string) {
			before, rest, _ := strings.Cut(parts[masterName], "<p:sldLayoutIdLst>")
			_, after, _ := strings.Cut(rest, "</p:sldLayoutIdLst>")
			parts[masterName] = before + after
		}, 1, 1},
		{"a presentation that names no master", func(parts map[string]string) {
			before, rest, _ := strings.Cut(parts[presentationName], "<p:sldMasterIdLst>")
			_, after, _ := strings.Cut(rest, "</p:sldMasterIdLst>")
			parts[presentationName] = before + after
		}, 1, 6},
		{"a slide without its master, which is one of kells then", func(parts map[string]string) { delete(parts, masterName) }, 1, 6},
		{"a slide without its layout", func(parts map[string]string) { delete(parts, titleLayoutName) }, 1, 5},
		{"a master cut short", func(parts map[string]string) {
			parts[masterName], _, _ = strings.Cut(parts[masterName], "<p:txStyles>")
		}, 1, 6},
		{"a layout cut short", func(parts map[string]string) {
			parts[titleLayoutName], _, _ = strings.Cut(parts[titleLayoutName], "<p:clrMapOvr>")
		}, 1, 6},
	} {
		parts := fresh()
		c.edit(parts)
		p := presentationOf(t, parts)
		layouts := 0
		for _, m := range p.Masters {
			layouts += len(m.Layouts)
		}
		if len(p.Masters) != c.masters || layouts != c.layout || len(p.Slides) != 1 || p.Slides[0].Shapes[0].Paragraphs[0].Text() != "title" {
			t.Errorf("%s is read with %d masters, %d layouts, and %d slides", c.name, len(p.Masters), layouts, len(p.Slides))
		}
		p.Complete()
		if again := presentationOf(t, partsOf(t, p)); len(again.Masters) == 0 || again.Slides[0].Layout == nil {
			t.Errorf("%s: written, it has %d masters", c.name, len(again.Masters))
		}
	}
}
