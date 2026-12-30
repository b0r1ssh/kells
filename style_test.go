package kells

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

func TestBuiltinStyles(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	styles := doc.ParagraphStyles()
	names := make([]string, 0, len(styles))
	for _, s := range styles {
		names = append(names, string(s.Name()))
	}
	want := "Normal|Heading 1|Heading 2|Heading 3|Heading 4|Heading 5|Heading 6|Heading 7|Heading 8|Heading 9|Title|Subtitle"
	if got := strings.Join(names, "|"); got != want {
		t.Errorf("styles %s", got)
	}
	if len(doc.CharacterStyles()) != 0 {
		t.Error("character styles in a new document")
	}
	h1, _ := doc.ParagraphStyle("heading 1")
	if size, _ := h1.Size(); size != Pt(16) || h1.HeadingLevel() != 1 || h1.BasedOn() != "Normal" || h1.NextStyle() != "Normal" {
		t.Errorf("Heading 1: size %v, level %d, based on %q, next %q", size, h1.HeadingLevel(), h1.BasedOn(), h1.NextStyle())
	}
	if on, _ := h1.KeepWithNext(); !on {
		t.Error("Heading 1 does not keep with the next paragraph")
	}
	h4, _ := doc.ParagraphStyle("Heading 4")
	if on, _ := h4.Italic(); !on {
		t.Error("Heading 4 not italic")
	}
	title, _ := doc.ParagraphStyle("Title")
	if a, _ := title.Alignment(); a != AlignCenter || title.HeadingLevel() != 0 {
		t.Errorf("Title: alignment %v, level %d", a, title.HeadingLevel())
	}
	// Each document has its own styles.
	other, _ := NewDocument(Docx)
	h1.SetBold(false)
	h1Other, _ := other.ParagraphStyle("Heading 1")
	if on, _ := h1Other.Bold(); !on {
		t.Error("styles shared between documents")
	}
}

// TestStyleNames checks that the names of the built-in styles name the
// styles of a new document, of each format, and those of headings their
// levels.
func TestStyleNames(t *testing.T) {
	t.Parallel()

	headings := []StyleName{StyleHeading1, StyleHeading2, StyleHeading3, StyleHeading4, StyleHeading5, StyleHeading6, StyleHeading7, StyleHeading8, StyleHeading9}
	for i, name := range headings {
		if name != StyleName(model.HeadingStyle(i+1)) {
			t.Errorf("%q names no heading of level %d", name, i+1)
		}
	}
	if StyleNormal != model.NormalStyle || StyleTitle != model.TitleStyle || StyleSubtitle != model.SubtitleStyle {
		t.Error("the names of the built-in styles differ from those of the model")
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("text")
		for _, name := range append([]StyleName{StyleNormal, StyleTitle, StyleSubtitle}, headings...) {
			if _, ok := doc.ParagraphStyle(name); !ok {
				t.Errorf("%v: no style %q", format, name)
			}
			if err := p.SetStyle(name); err != nil || p.Style() != name {
				t.Errorf("%v: the style %q gives %q, %v", format, name, p.Style(), err)
			}
		}
		if got := doc.AddHeading("heading", 3).Style(); got != StyleHeading3 {
			t.Errorf("%v: a heading of level 3 of style %q", format, got)
		}
	}
}

func TestHeadings(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	for _, tt := range []struct{ level, want int }{{1, 1}, {2, 2}, {9, 9}, {0, 1}, {-3, 1}, {12, 9}} {
		p := doc.AddHeading("x", tt.level)
		if p.HeadingLevel() != tt.want || p.Style() != StyleName(model.HeadingStyle(tt.want)) {
			t.Errorf("AddHeading(%d): level %d, style %q", tt.level, p.HeadingLevel(), p.Style())
		}
	}
	p := doc.AddParagraph("body")
	if p.HeadingLevel() != 0 || p.Style() != "" {
		t.Errorf("body: level %d, style %q", p.HeadingLevel(), p.Style())
	}
	if err := p.SetStyle("title"); err != nil || p.Style() != "Title" {
		t.Errorf("SetStyle(title) = %v, style %q", err, p.Style())
	}
	if err := p.SetStyle("Missing"); err == nil || p.Style() != "Title" {
		t.Errorf("SetStyle(Missing) = %v, style %q", err, p.Style())
	}
	if err := p.SetStyle(""); err != nil || p.Style() != "" {
		t.Errorf("SetStyle(\"\") = %v, style %q", err, p.Style())
	}
}

// TestHeadingsOfOtherStyles adds headings to documents read that lack their styles, as
// templates do, or whose styles have no level, as those of old ones.
func TestHeadingsOfOtherStyles(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		doc.model.Styles = slices.DeleteFunc(doc.model.Styles, func(s *model.Style) bool { return s.Name == "Heading 1" })
		h2, _ := doc.ParagraphStyle(StyleHeading2)
		h2.model.Outline = 0
		h2.SetColor(RGB(255, 0, 0))
		h3, _ := doc.ParagraphStyle(StyleHeading3)
		h3.model.Name, h3.model.Outline = "HEADING 3", 4
		doc = reread(t, doc)
		if _, ok := doc.ParagraphStyle(StyleHeading1); ok || doc.model.OutlineLevel("Heading 2") != 0 {
			t.Fatalf("%v: the document has the styles of headings", format)
		}
		styles := len(doc.ParagraphStyles())
		for _, level := range []int{1, 1, 2, 3} {
			doc.AddHeading("heading", level)
		}
		if n := len(doc.ParagraphStyles()); n != styles+1 {
			t.Errorf("%v: %d styles, want one more than %d", format, n, styles)
		}
		doc = reread(t, doc)
		var levels []int
		for _, p := range doc.Paragraphs() {
			levels = append(levels, p.HeadingLevel())
		}
		if want := []int{1, 1, 2, 4}; !slices.Equal(levels, want) { // the level a file gives stays
			t.Errorf("%v: headings of levels %v, want %v", format, levels, want)
		}
		h1, _ := doc.ParagraphStyle(StyleHeading1)
		h2, _ = doc.ParagraphStyle(StyleHeading2)
		if size, _ := h1.Size(); size != Pt(16) {
			t.Errorf("%v: a Heading 1 of %v, want that of a new document", format, size)
		}
		if color, _ := h2.Color(); color != RGB(255, 0, 0) {
			t.Errorf("%v: a Heading 2 of color %v, want that of the file", format, color)
		}
	}
}

func TestCustomStyles(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	box, err := doc.AddParagraphStyle("Quote Box")
	if err != nil {
		t.Fatal(err)
	}
	if box.BasedOn() != "Normal" || box.NextStyle() != "Quote Box" || box.HeadingLevel() != 0 {
		t.Errorf("new style: based on %q, next %q, level %d", box.BasedOn(), box.NextStyle(), box.HeadingLevel())
	}
	box.SetItalic(true)
	box.SetIndentation(Cm(1), Cm(1), 0)
	if on, set := box.Italic(); !on || !set {
		t.Error("Italic not set on the style")
	}
	if l, _, _, _ := box.Indentation(); l != Cm(1) {
		t.Errorf("indentation %v", l)
	}
	code, err := doc.AddCharacterStyle("Code")
	if err != nil {
		t.Fatal(err)
	}
	code.SetFont("Courier New")
	if code.Font() != "Courier New" || code.BasedOn() != "" {
		t.Errorf("Code: font %q, based on %q", code.Font(), code.BasedOn())
	}

	for _, name := range []StyleName{"", "  ", "quote box", "NORMAL", "code", "tab\tname"} {
		if _, err := doc.AddParagraphStyle(name); err == nil {
			t.Errorf("AddParagraphStyle(%q) succeeded", name)
		}
		if _, err := doc.AddCharacterStyle(name); err == nil {
			t.Errorf("AddCharacterStyle(%q) succeeded", name)
		}
	}

	sub, _ := doc.AddParagraphStyle("Sub Box")
	if err := sub.SetBasedOn("Quote Box"); err != nil {
		t.Fatal(err)
	}
	if err := box.SetBasedOn("Sub Box"); err == nil {
		t.Error("a loop of BasedOn accepted")
	}
	if err := box.SetBasedOn("Quote Box"); err == nil {
		t.Error("a style based on itself accepted")
	}
	if err := box.SetBasedOn("Code"); err == nil {
		t.Error("a paragraph style based on a character style accepted")
	}
	if err := box.SetNextStyle("Code"); err == nil {
		t.Error("a character style as next style accepted")
	}
	if err := box.SetNextStyle("normal"); err != nil || box.NextStyle() != "Normal" {
		t.Errorf("SetNextStyle(normal) = %v, next %q", err, box.NextStyle())
	}
	if err := sub.SetHeadingLevel(10); err == nil {
		t.Error("heading level 10 accepted")
	}
	h2, _ := doc.ParagraphStyle("Heading 2")
	if err := sub.SetBasedOn("Heading 2"); err != nil || sub.HeadingLevel() != 2 {
		t.Errorf("inherited heading level %d, %v", sub.HeadingLevel(), err)
	}
	if err := sub.SetHeadingLevel(4); err != nil || sub.HeadingLevel() != 4 || h2.HeadingLevel() != 2 {
		t.Errorf("SetHeadingLevel(4): %d, %v", sub.HeadingLevel(), err)
	}

	p := doc.AddParagraph("Run ")
	r := p.AddText("go test")
	if err := r.SetStyle("code"); err != nil || r.Style() != "Code" {
		t.Errorf("SetStyle(code) = %v, %q", err, r.Style())
	}
	if err := r.SetStyle("Quote Box"); err == nil {
		t.Error("a paragraph style given to a run")
	}
	if err := p.SetStyle("Code"); err == nil {
		t.Error("a character style given to a paragraph")
	}

	pres, _ := NewPresentation(Pptx)
	bp := pres.AddSlide().AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "x").Paragraphs()[0]
	if err := bp.SetStyle("Normal"); err == nil {
		t.Error("a style given to a paragraph of a text box")
	}
	if err := bp.Runs()[0].SetStyle("Code"); err == nil {
		t.Error("a style given to the text of a text box")
	}
	if bp.HeadingLevel() != 0 {
		t.Error("a paragraph of a text box is a heading")
	}
}

func TestStyleName(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"Normal": "Standard", "Heading 1": "Heading_20_1", "Title": "Title", "Quote Box": "Quote_20_Box",
		"1st": "_31_st", "a_b": "a_5f_b", "Résumé": "Résumé", "a/b": "a_2f_b",
	} {
		if got := odf.StyleName(in); got != want {
			t.Errorf("StyleName(%q) = %q, want %q", in, got, want)
		}
	}
}

// styledDocument returns a document with headings, the built-in title
// styles, a custom paragraph and character style, and a Normal changed.
func styledDocument(t *testing.T, format Format) *Document {
	t.Helper()
	doc, _ := NewDocument(format)
	check(t, doc.AddParagraph("Annual report").SetStyle("Title"))
	doc.AddHeading("Sales", 1)
	h := doc.AddHeading("Europe", 2)
	check(t, h.SetAlignment(AlignCenter))
	box, _ := doc.AddParagraphStyle("Quote Box")
	box.SetItalic(true)
	box.SetIndentation(Cm(1), Cm(1), 0)
	check(t, box.SetNextStyle("Normal"))
	clash, _ := doc.AddParagraphStyle("Quote-Box")
	clash.SetBold(true)
	check(t, doc.AddParagraph("A boxed quote.").SetStyle("Quote Box"))
	code, _ := doc.AddCharacterStyle("Code")
	code.SetFont("Courier New")
	p := doc.AddParagraph("Run ")
	check(t, p.AddText("go test").SetStyle("Code"))
	bold := p.AddText(" now")
	check(t, bold.SetStyle("Code"))
	bold.SetBold(true)
	normal, _ := doc.ParagraphStyle("Normal")
	normal.SetFont("Arial")
	return doc
}

func TestStylesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Docx: {
			"word/styles.xml": {
				`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:asciiTheme="minorHAnsi" w:hAnsiTheme="minorHAnsi" w:eastAsiaTheme="minorHAnsi" w:cstheme="minorHAnsi"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:before="0" w:after="120" w:line="264" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>`,
				`<w:style w:type="character" w:default="1" w:styleId="DefaultParagraphFont">`,
				`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/></w:rPr></w:style>`,
				`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:keepLines/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:rFonts w:asciiTheme="majorHAnsi" w:hAnsiTheme="majorHAnsi" w:eastAsiaTheme="majorHAnsi" w:cstheme="majorHAnsi"/><w:b/><w:bCs/><w:sz w:val="32"/><w:szCs w:val="32"/></w:rPr></w:style>`,
				`<w:style w:type="paragraph" w:styleId="QuoteBox"><w:name w:val="Quote Box"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:ind w:left="567" w:right="567" w:firstLine="0"/></w:pPr><w:rPr><w:i/><w:iCs/></w:rPr></w:style>`,
				`<w:style w:type="paragraph" w:styleId="QuoteBox1"><w:name w:val="Quote-Box"/>`,
				`<w:style w:type="character" w:styleId="Code"><w:name w:val="Code"/><w:qFormat/><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New"/></w:rPr></w:style>`,
			},
			"word/document.xml": {
				`<w:p><w:pPr><w:pStyle w:val="Title"/></w:pPr><w:r><w:t>Annual report</w:t></w:r></w:p>`,
				`<w:p><w:pPr><w:pStyle w:val="Heading2"/><w:jc w:val="center"/></w:pPr>`,
				`<w:r><w:rPr><w:rStyle w:val="Code"/></w:rPr><w:t>go test</w:t></w:r><w:r><w:rPr><w:rStyle w:val="Code"/><w:b/><w:bCs/></w:rPr>`,
			},
			"word/_rels/document.xml.rels": {`Target="styles.xml"`},
		},
		Odt: {
			"styles.xml": {
				`<style:default-style style:family="paragraph"><style:paragraph-properties fo:margin-top="0cm" fo:margin-bottom="0.2117cm" fo:line-height="110%"/><style:text-properties style:font-name="Arial" style:font-name-asian="Calibri" style:font-name-complex="Calibri" fo:font-size="11pt"`,
				`style:use-window-font-color="true"/></style:default-style><style:style style:name="Standard" style:family="paragraph"><style:text-properties style:font-name="Arial"/></style:style>`,
				`<style:style style:name="Heading_20_1" style:display-name="Heading 1" style:family="paragraph" style:parent-style-name="Standard" style:next-style-name="Standard" style:default-outline-level="1"><style:paragraph-properties fo:margin-top="0.635cm" fo:margin-bottom="0.2117cm" fo:keep-with-next="always" fo:keep-together="always"/>`,
				`<style:style style:name="Quote_20_Box" style:display-name="Quote Box" style:family="paragraph" style:parent-style-name="Standard" style:next-style-name="Standard">`,
				`<style:style style:name="Quote-Box" style:family="paragraph" style:parent-style-name="Standard">`,
				`<style:style style:name="Code" style:family="text"><style:text-properties style:font-name="Courier New"/></style:style>`,
				`<style:font-face style:name="Courier New" svg:font-family="'Courier New'"/>`,
			},
			"content.xml": {
				`<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Heading_20_2"><style:paragraph-properties fo:text-align="center"/></style:style>`,
				`<style:style style:name="T1" style:family="text" style:parent-style-name="Code"><style:text-properties fo:font-weight="bold"`,
				`<text:p text:style-name="Title">Annual report</text:p><text:h text:outline-level="1" text:style-name="Heading_20_1">Sales</text:h><text:h text:outline-level="2" text:style-name="P1">Europe</text:h><text:p text:style-name="Quote_20_Box">A boxed quote.</text:p>`,
				`<text:span text:style-name="Code">go test</text:span><text:span text:style-name="T1"> now</text:span>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := styledDocument(t, format).Write(&b); err != nil {
			t.Fatal(err)
		}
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

// The text that sets no color is black, or white on a dark cell: odt says
// so, unless Normal has a color.
func TestAutomaticColorWritten(t *testing.T) {
	t.Parallel()

	const auto = `style:use-window-font-color="true"`
	doc, _ := NewDocument(Odt)
	wantIn(t, written(t, doc), "styles.xml", auto)
	if c := reread(t, doc).model.DefaultRun.Color; c.Set {
		t.Errorf("the automatic color reads as %+v", c)
	}
	normal, _ := doc.ParagraphStyle(StyleNormal)
	normal.SetColor(RGB(1, 2, 3))
	parts := written(t, doc)
	wantNone(t, parts, "styles.xml", auto)
	wantIn(t, parts, "styles.xml", `fo:color="#010203"`)
}
