package kells

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestRuns(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("Sales rose by ")
	r := p.AddText("12%\r\n")
	link := p.AddLink("details", "https://example.com/q3")
	plain := p.AddLink("plain", "")
	if got := p.Text(); got != "Sales rose by 12%\ndetailsplain" {
		t.Errorf("Text() = %q", got)
	}
	runs := p.Runs()
	if len(runs) != 4 || runs[1].Text() != "12%\n" || runs[2].Link() != "https://example.com/q3" || runs[3].Link() != "" {
		t.Fatalf("runs %v", runs)
	}
	want := model.RunFormat{Color: model.Some(model.DefaultTheme.At(model.HyperlinkColor)), Underline: model.Some(model.UnderlineSingle)}
	if got := link.model().Format; got != want {
		t.Errorf("link format %+v", got)
	}
	if got := plain.model().Format; got != (model.RunFormat{}) {
		t.Errorf("plain format %+v", got)
	}
	r.SetLink("other.docx")
	if runs[1].Link() != "other.docx" {
		t.Error("SetLink not seen through Runs")
	}
	// A run stays valid while the paragraph grows.
	for range 100 {
		p.AddText("x")
	}
	r.SetBold(true)
	if !p.Runs()[1].model().Format.Bold.Value {
		t.Error("run lost after the paragraph grew")
	}
}

func TestRunSetters(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	r := doc.AddParagraph("").AddText("x")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	r.SetFont("Arial")
	r.SetEastAsianFont("MS Mincho")
	r.SetComplexScriptFont("Arial Unicode MS")
	must(r.SetSize(Pt(14)))
	r.SetBold(true)
	r.SetItalic(false)
	r.SetStrikethrough(true)
	r.SetAllCaps(false)
	r.SetSmallCaps(true)
	must(r.SetUnderline(UnderlineWavy))
	r.SetColor(RGB(0xC0, 0, 0))
	r.SetHighlight(RGB(0xFF, 0xFF, 0))
	r.SetSuperscript(true)
	must(r.SetLetterSpacing(-Pt(0.5)))
	must(r.SetLanguage("fr-FR"))
	want := model.RunFormat{
		Font: "Arial", EastAsianFont: "MS Mincho", ComplexFont: "Arial Unicode MS", Language: "fr-FR",
		Size: model.Some(int64(Pt(14))), Bold: model.Some(true), Italic: model.Some(false), Strike: model.Some(true),
		Caps: model.Some(false), SmallCaps: model.Some(true), Underline: model.Some(model.UnderlineWavy),
		Color: model.Some(model.Color(0xC00000)), Highlight: model.Some(model.Color(0xFFFF00)),
		VertAlign: model.Some(model.Superscript), LetterSpacing: model.Some(-int64(Pt(0.5))),
	}
	if got := r.model().Format; got != want {
		t.Errorf("format\n got %+v\nwant %+v", got, want)
	}
	r.SetSubscript(false)
	if got := r.model().Format.VertAlign; got != model.Some(model.Baseline) {
		t.Errorf("SetSubscript(false) = %+v", got)
	}

	for name, err := range map[string]error{
		"size 0":         r.SetSize(0),
		"size negative":  r.SetSize(-Pt(1)),
		"size too large": r.SetSize(Pt(1638.5)),
		"spacing":        r.SetLetterSpacing(Pt(1585)),
		"language":       r.SetLanguage("french"),
		"underline":      r.SetUnderline(Underline(99)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if r.model().Format != (model.RunFormat{
		Font: "Arial", EastAsianFont: "MS Mincho", ComplexFont: "Arial Unicode MS", Language: "fr-FR",
		Size: model.Some(int64(Pt(14))), Bold: model.Some(true), Italic: model.Some(false), Strike: model.Some(true),
		Caps: model.Some(false), SmallCaps: model.Some(true), Underline: model.Some(model.UnderlineWavy),
		Color: model.Some(model.Color(0xC00000)), Highlight: model.Some(model.Color(0xFFFF00)),
		VertAlign: model.Some(model.Baseline), LetterSpacing: model.Some(-int64(Pt(0.5))),
	}) {
		t.Errorf("refused values changed the format: %+v", r.model().Format)
	}
	if err := r.SetLanguage(""); err != nil || r.model().Format.Language != "" {
		t.Errorf("SetLanguage(\"\") = %v", err)
	}
}

func TestParagraphSetters(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("x")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.SetAlignment(AlignJustify))
	p.SetIndentation(Cm(1), Cm(0.5), -Cm(0.5))
	must(p.SetSpacing(Pt(6), Pt(12)))
	must(p.SetLineSpacingMultiple(1.5))
	p.SetRightToLeft(true)
	want := model.ParagraphFormat{
		Align: model.Some(model.AlignJustify), IndentLeft: model.Some(int64(Cm(1))), IndentRight: model.Some(int64(Cm(0.5))),
		FirstLine: model.Some(-int64(Cm(0.5))), SpaceBefore: model.Some(int64(Pt(6))), SpaceAfter: model.Some(int64(Pt(12))),
		LineSpacing: model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: 1.5}), RightToLeft: model.Some(true),
	}
	if got := p.model.Format; got != want {
		t.Errorf("format\n got %+v\nwant %+v", got, want)
	}
	must(p.SetLineSpacingExact(Pt(18)))
	if got := p.model.Format.LineSpacing.Value; got != (model.LineSpacing{Rule: model.LineExact, Height: int64(Pt(18))}) {
		t.Errorf("exact %+v", got)
	}
	must(p.SetLineSpacingAtLeast(Pt(14)))
	if got := p.model.Format.LineSpacing.Value; got != (model.LineSpacing{Rule: model.LineAtLeast, Height: int64(Pt(14))}) {
		t.Errorf("at least %+v", got)
	}
	for name, err := range map[string]error{
		"alignment":         p.SetAlignment(Alignment(-1)),
		"spacing":           p.SetSpacing(-Pt(1), 0),
		"multiple 0":        p.SetLineSpacingMultiple(0),
		"multiple NaN":      p.SetLineSpacingMultiple(math.NaN()),
		"multiple too high": p.SetLineSpacingMultiple(133),
		"exact 0":           p.SetLineSpacingExact(0),
		"at least too high": p.SetLineSpacingAtLeast(Pt(1585)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// formattedDocument returns a document of each format, with every
// formatting D1 sets.
func formattedDocument(t *testing.T, format Format) *Document {
	t.Helper()
	doc, _ := NewDocument(format)
	p := doc.AddParagraph("Sales rose by ")
	r := p.AddText("12%")
	r.SetBold(true)
	r.SetFont("Times New Roman")
	check(t, r.SetSize(Pt(14)))
	r.SetColor(RGB(0xC0, 0, 0))
	check(t, r.SetUnderline(UnderlineDouble))
	check(t, r.SetLanguage("fr-FR"))
	same := p.AddText(" again")
	same.SetBold(true)
	same.SetFont("Times New Roman")
	check(t, same.SetSize(Pt(14)))
	same.SetColor(RGB(0xC0, 0, 0))
	check(t, same.SetUnderline(UnderlineDouble))
	check(t, same.SetLanguage("fr-FR"))
	p.AddText(", see ")
	p.AddLink("the details", "https://example.com/q3?a=1&b=2")
	p.AddLink(" here", "https://example.com/q3?a=1&b=2")
	check(t, p.SetAlignment(AlignJustify))
	p.SetIndentation(Cm(1), Cm(0.5), -Cm(0.5))
	check(t, p.SetSpacing(Pt(6), Pt(12)))
	check(t, p.SetLineSpacingMultiple(1.5))

	q := doc.AddParagraph("")
	h := q.AddText("H")
	h.SetHighlight(RGB(0xFF, 0xFF, 0))
	o := q.AddText("2")
	o.SetSubscript(true)
	o.SetHighlight(RGB(0x12, 0x34, 0x56))
	s := q.AddText("x")
	s.SetSuperscript(true)
	s.SetItalic(false)
	s.SetStrikethrough(true)
	s.SetSmallCaps(true)
	s.SetAllCaps(true)
	check(t, s.SetLetterSpacing(Pt(1.5)))
	s.SetEastAsianFont("MS Mincho")
	s.SetComplexScriptFont("Arial")
	check(t, s.SetUnderline(UnderlineNone))
	q.SetRightToLeft(true)
	check(t, q.SetLineSpacingAtLeast(Pt(14)))
	check(t, q.SetAlignment(AlignCenter))
	return doc
}

func TestFormattingWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Docx: {
			"word/document.xml": {
				`<w:p><w:pPr><w:spacing w:before="120" w:after="240" w:line="360" w:lineRule="auto"/><w:ind w:left="567" w:right="283" w:hanging="283"/><w:jc w:val="both"/></w:pPr>`,
				`<w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman"/><w:b/><w:bCs/><w:color w:val="C00000"/><w:sz w:val="28"/><w:szCs w:val="28"/><w:u w:val="double"/><w:lang w:val="fr-FR"/></w:rPr><w:t>12%</w:t></w:r>`,
				`<w:hyperlink r:id="rId1"><w:r><w:rPr><w:color w:val="0563C1" w:themeColor="hyperlink"/><w:u w:val="single"/></w:rPr><w:t>the details</w:t></w:r><w:r><w:rPr><w:color w:val="0563C1" w:themeColor="hyperlink"/><w:u w:val="single"/></w:rPr><w:t xml:space="preserve"> here</w:t></w:r></w:hyperlink>`,
				`<w:pPr><w:bidi/><w:spacing w:line="280" w:lineRule="atLeast"/><w:jc w:val="center"/></w:pPr>`,
				`<w:rPr><w:highlight w:val="yellow"/></w:rPr><w:t>H</w:t>`,
				`<w:rPr><w:shd w:val="clear" w:color="auto" w:fill="123456"/><w:vertAlign w:val="subscript"/></w:rPr>`,
				`<w:rPr><w:rFonts w:eastAsia="MS Mincho" w:cs="Arial"/><w:i w:val="0"/><w:iCs w:val="0"/><w:caps/><w:smallCaps/><w:strike/><w:spacing w:val="30"/><w:u w:val="none"/><w:vertAlign w:val="superscript"/></w:rPr>`,
			},
			"word/_rels/document.xml.rels": {`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/q3?a=1&amp;b=2" TargetMode="External"/>`},
		},
		Odt: {
			"content.xml": {
				`<office:font-face-decls><style:font-face style:name="Times New Roman" svg:font-family="'Times New Roman'"/><style:font-face style:name="MS Mincho" svg:font-family="'MS Mincho'"/><style:font-face style:name="Arial" svg:font-family="Arial"/></office:font-face-decls>`,
				`<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:text-align="justify" fo:margin-left="1cm" fo:margin-right="0.5cm" fo:text-indent="-0.5cm" fo:margin-top="0.2117cm" fo:margin-bottom="0.4233cm" fo:line-height="150%"/></style:style>`,
				`<style:style style:name="P2" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:text-align="center" style:line-height-at-least="0.4939cm" style:writing-mode="rl-tb"/></style:style>`,
				`<style:style style:name="T1" style:family="text"><style:text-properties style:font-name="Times New Roman" fo:font-size="14pt" style:font-size-asian="14pt" style:font-size-complex="14pt" fo:font-weight="bold" style:font-weight-asian="bold" style:font-weight-complex="bold" style:text-underline-style="solid" style:text-underline-type="double" style:text-underline-width="auto" style:text-underline-color="font-color" fo:color="#C00000" fo:language="fr" fo:country="FR"/></style:style>`,
				`<style:text-properties style:text-underline-style="solid" style:text-underline-type="single" style:text-underline-width="auto" style:text-underline-color="font-color" fo:color="#0563C1">` + odfLink("char", "hyperlink") + `</style:text-properties>`,
				`<style:text-properties fo:background-color="#123456" style:text-position="sub 58%"/>`,
				`<style:text-properties style:font-name-asian="MS Mincho" style:font-name-complex="Arial" fo:font-style="normal" style:font-style-asian="normal" style:font-style-complex="normal" style:text-line-through-style="solid" fo:font-variant="small-caps" fo:text-transform="uppercase" style:text-underline-style="none" style:text-position="super 58%" fo:letter-spacing="0.0529cm"/>`,
				// A space that ends a run is written as text:s: what the next run
				// starts with is not known yet.
				`<text:p text:style-name="P1">Sales rose by<text:s/><text:span text:style-name="T1">12%</text:span><text:span text:style-name="T1"> again</text:span>, see<text:s/><text:span text:style-name="T2"><text:a xlink:type="simple" xlink:href="https://example.com/q3?a=1&amp;b=2">the details</text:a></text:span><text:span text:style-name="T2"><text:a xlink:type="simple" xlink:href="https://example.com/q3?a=1&amp;b=2"> here</text:a></text:span></text:p>`,
				`<text:p text:style-name="P2"><text:span text:style-name="T3">H</text:span>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := formattedDocument(t, format).Write(&b); err != nil {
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
		if n := strings.Count(string(got["content.xml"]), `style:family="text"`); format == Odt && n != 5 {
			t.Errorf("odt: %d text styles, want 5: one per distinct format", n)
		}
	}
}
