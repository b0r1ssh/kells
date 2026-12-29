package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestSlideLayouts(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	if h, b := pres.ThemeFonts(); h != "Calibri Light" || b != "Calibri" {
		t.Errorf("default theme fonts %q %q", h, b)
	}
	check(t, pres.SetThemeFonts("Georgia", "Verdana"))
	if h, b := pres.ThemeFonts(); h != "Georgia" || b != "Verdana" {
		t.Errorf("ThemeFonts() = %q %q", h, b)
	}
	for _, bad := range [][2]string{{"", "Verdana"}, {"Georgia", " "}, {"Geo\ngia", "Verdana"}} {
		if pres.SetThemeFonts(bad[0], bad[1]) == nil {
			t.Errorf("theme fonts %q", bad)
		}
	}

	blank := pres.AddSlide()
	if blank.Layout() != BlankLayout || len(blank.Shapes()) != 0 || blank.SetTitle("x") == nil || blank.ContentParagraphs() != nil {
		t.Error("a blank slide has placeholders")
	}
	if _, ok := blank.Title(); ok {
		t.Error("a blank slide has a title")
	}

	title, err := pres.AddSlideWithLayout(TitleLayout)
	check(t, err)
	if title.Layout() != TitleLayout || len(title.Shapes()) != 2 {
		t.Fatalf("title slide: %v, %d shapes", title.Layout(), len(title.Shapes()))
	}
	check(t, title.SetTitle("Report\r\n2026"))
	check(t, title.SetSubtitle("kells"))
	if got, ok := title.Title(); got != "Report\n2026" || !ok {
		t.Errorf("Title() = %q, %v", got, ok)
	}
	if got, _ := title.Subtitle(); got != "kells" {
		t.Errorf("Subtitle() = %q", got)
	}
	if _, err := title.AddContentParagraph("x", 1); err == nil {
		t.Error("content on a title slide")
	}
	sh, ok := title.Placeholder(TitlePlaceholder)
	if !ok || sh.Placeholder() != TitlePlaceholder || sh.Kind() != TextBox || sh.Frame() != (Rect{X: 1524000, Y: 1122363, Width: 9144000, Height: 2387600}) {
		t.Errorf("title placeholder %v %v %+v", ok, sh.Placeholder(), sh.Frame())
	}
	if _, ok := title.Placeholder(ContentPlaceholder); ok {
		t.Error("a title slide has content")
	}
	if _, ok := title.Placeholder(NoPlaceholder); ok {
		t.Error("NoPlaceholder found a shape")
	}

	content, err := pres.AddSlideWithLayout(TitleContentLayout)
	check(t, err)
	if content.SetSubtitle("x") == nil {
		t.Error("a subtitle on a title and content slide")
	}
	p, err := content.AddContentParagraph("one", 1)
	check(t, err)
	p.AddText(" bold").SetBold(true)
	_, err = content.AddContentParagraph("two", 2)
	check(t, err)
	ps := content.ContentParagraphs()
	if len(ps) != 2 || ps[0].Text() != "one bold" || ps[0].Level() != 1 || ps[1].Level() != 2 {
		t.Errorf("content %d paragraphs", len(ps))
	}
	check(t, ps[1].SetLevel(3))
	if content.ContentParagraphs()[1].Level() != 3 {
		t.Error("SetLevel did not set the level")
	}
	for name, err := range map[string]error{
		"level 0":           func() error { _, err := content.AddContentParagraph("x", 0); return err }(),
		"level 10":          func() error { _, err := content.AddContentParagraph("x", 10); return err }(),
		"SetLevel 10":       ps[0].SetLevel(10),
		"unknown layout":    func() error { _, err := pres.AddSlideWithLayout(Layout(3)); return err }(),
		"document SetLevel": func() error { doc, _ := NewDocument(Docx); return doc.AddParagraph("x").SetLevel(2) }(),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	narrow, _ := NewPresentation(Odp)
	check(t, narrow.SetSlideSize(Inch(10), Inch(7.5)))
	s, _ := narrow.AddSlideWithLayout(TitleContentLayout)
	if sh, _ := s.Placeholder(ContentPlaceholder); sh.Frame() != (Rect{X: 628650, Y: 1825625, Width: 7886700, Height: 4351338}) {
		t.Errorf("4:3 content frame %+v", sh.Frame())
	}

	for v, want := range map[Layout]string{BlankLayout: "blank", TitleLayout: "title", TitleContentLayout: "title and content", 7: "Layout(7)"} {
		if v.String() != want {
			t.Errorf("%d: %q", int(v), v.String())
		}
	}
	for v, want := range map[Placeholder]string{NoPlaceholder: "no placeholder", TitlePlaceholder: "title", SubtitlePlaceholder: "subtitle", ContentPlaceholder: "content", 7: "Placeholder(7)"} {
		if v.String() != want {
			t.Errorf("%d: %q", int(v), v.String())
		}
	}
}

// layoutPresentation returns a presentation of all P6 writes: theme fonts,
// a slide of the title layout and one of the title and content layout
// with two levels.
func layoutPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres, _ := NewPresentation(format)
	check(t, pres.SetThemeFonts("Georgia", "Verdana"))
	s1, _ := pres.AddSlideWithLayout(TitleLayout)
	check(t, s1.SetTitle("Title"))
	s2, _ := pres.AddSlideWithLayout(TitleContentLayout)
	_, err := s2.AddContentParagraph("one", 1)
	check(t, err)
	_, err = s2.AddContentParagraph("two", 2)
	check(t, err)
	return pres
}

func TestLayoutsWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Pptx: {
			"ppt/slides/_rels/slide1.xml.rels": {`Target="../slideLayouts/slideLayout2.xml"`},
			"ppt/slides/_rels/slide2.xml.rels": {`Target="../slideLayouts/slideLayout3.xml"`},
			"ppt/slides/slide1.xml": {
				`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="ctrTitle"/></p:nvPr></p:nvSpPr>` +
					`<p:spPr><a:xfrm><a:off x="1524000" y="1122363"/><a:ext cx="9144000" cy="2387600"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:t>Title</a:t></a:r></a:p></p:txBody></p:sp>`,
				`<p:nvPr><p:ph type="subTitle" idx="1"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="1524000" y="3602038"/><a:ext cx="9144000" cy="1655762"/></a:xfrm></p:spPr>` +
					`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody>`,
			},
			"ppt/slides/slide2.xml": {`<p:ph type="title"/>`, `<p:cNvPr id="3" name="Content Placeholder 2"/>`, `<p:ph idx="1"/>`,
				`<a:p><a:r><a:t>one</a:t></a:r></a:p><a:p><a:pPr lvl="1"/><a:r><a:t>two</a:t></a:r></a:p>`},
			"ppt/slideMasters/slideMaster1.xml": {
				`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/><p:sldLayoutId id="2147483651" r:id="rId3"/></p:sldLayoutIdLst>`,
				`<p:titleStyle><a:lvl1pPr algn="l"`, `<a:defRPr sz="4400" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mj-lt"/>`,
				`<a:lvl1pPr marL="228600" indent="-228600"`, `<a:buChar char="&#8226;"/><a:defRPr sz="2800"`, `<p:otherStyle>`,
			},
			"ppt/slideMasters/_rels/slideMaster1.xml.rels": {`Target="../slideLayouts/slideLayout2.xml"`, `Target="../slideLayouts/slideLayout3.xml"`},
			"ppt/slideLayouts/slideLayout2.xml":            {`type="title" preserve="1"><p:cSld name="Title Slide">`, `<a:lvl1pPr algn="ctr"><a:defRPr sz="6000"/>`, `<a:buNone/><a:defRPr sz="2400"/>`},
			"ppt/slideLayouts/slideLayout3.xml":            {`type="obj" preserve="1"><p:cSld name="Title and Content">`},
			"ppt/theme/theme1.xml":                         {`<a:majorFont><a:latin typeface="Georgia"/>`, `<a:minorFont><a:latin typeface="Verdana"/>`},
			"[Content_Types].xml":                          {`<Override PartName="/ppt/slideLayouts/slideLayout3.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>`},
		},
		Odp: {
			"styles.xml": {
				`<style:default-style style:family="graphic"><style:text-properties fo:font-family="Verdana" style:font-family-asian="Verdana" style:font-family-complex="Verdana" fo:font-size="18pt"`,
				`<style:style style:name="Default-title" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="middle"/>` +
					`<style:paragraph-properties fo:line-height="90%" fo:text-align="start"/><style:text-properties fo:font-family="Georgia"`,
				`<style:style style:name="Default-outline2" style:family="presentation" style:parent-style-name="Default-outline1">`,
				`<style:presentation-page-layout style:name="AL1T0"><presentation:placeholder presentation:object="title" svg:x="4.2333cm" svg:y="3.1177cm" svg:width="25.4cm" svg:height="6.6322cm"/>`,
				`<style:presentation-page-layout style:name="AL2T1">`,
				`<style:master-page style:name="Default" style:page-layout-name="PM1" draw:style-name="Mdp1"><loext:theme `,
				`</loext:theme><draw:frame presentation:style-name="Default-title"`,
				`presentation:class="outline" presentation:placeholder="true"><draw:text-box/></draw:frame>`,
			},
			"content.xml": {
				`<style:style style:name="pr1" style:family="presentation" style:parent-style-name="Default-title"><style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="bottom"/></style:style>`,
				`<text:list-style style:name="Lcontent"><text:list-level-style-bullet text:level="1" text:bullet-char="•"><style:list-level-properties text:space-before="0cm" text:min-label-width="0.635cm"/>`,
				`<draw:page draw:name="page1" draw:master-page-name="Default" presentation:presentation-page-layout-name="AL1T0"><draw:frame presentation:style-name="pr1"`,
				`presentation:class="title"><draw:text-box><text:p text:style-name="P1"><text:span text:style-name="T1">Title</text:span></text:p></draw:text-box></draw:frame>`,
				`presentation:class="subtitle" presentation:placeholder="true"><draw:text-box/></draw:frame>`,
				`presentation:presentation-page-layout-name="AL2T1"`,
				`presentation:class="outline"><draw:text-box><text:list text:style-name="Lcontent"><text:list-item><text:p>one</text:p></text:list-item></text:list>` +
					`<text:list text:style-name="Lcontent"><text:list-item><text:list><text:list-item><text:p>two</text:p></text:list-item></text:list></text:list-item></text:list></draw:text-box>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		check(t, layoutPresentation(t, format).Write(&b))
		got, _ := readZip(t, b.Bytes())
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
}
