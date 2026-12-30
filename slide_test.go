package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestSlideSize(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	if w, h := pres.SlideSize(); w != 12192000 || h != 6858000 {
		t.Errorf("new presentation: %v by %v", w, h)
	}
	if err := pres.SetSlideSize(Cm(19.05), Cm(25.4)); err != nil {
		t.Fatal(err)
	}
	if w, h := pres.SlideSize(); w != Cm(19.05) || h != Cm(25.4) {
		t.Errorf("after SetSlideSize: %v by %v", w, h)
	}
	for _, size := range [][2]Length{{Inch(1) - 1, Inch(5)}, {Inch(5), Inch(56) + 1}, {0, 0}, {-Inch(5), Inch(5)}} {
		if err := pres.SetSlideSize(size[0], size[1]); err == nil {
			t.Errorf("SetSlideSize(%v, %v) succeeded", size[0], size[1])
		}
	}
	if w, h := pres.SlideSize(); w != Cm(19.05) || h != Cm(25.4) {
		t.Errorf("refused sizes changed it: %v by %v", w, h)
	}
	for format, want := range map[Format][2]string{
		Pptx: {"ppt/presentation.xml", `<p:sldSz cx="6858000" cy="9144000"/>`},
		Odp:  {"styles.xml", `fo:page-width="19.05cm" fo:page-height="25.4cm" style:print-orientation="portrait"`},
	} {
		pres, _ := NewPresentation(format)
		check(t, pres.SetSlideSize(Cm(19.05), Cm(25.4)))
		var b bytes.Buffer
		if err := pres.Write(&b); err != nil {
			t.Fatal(err)
		}
		parts, _ := readZip(t, b.Bytes())
		if !strings.Contains(string(parts[want[0]]), want[1]) {
			t.Errorf("%v: %s lacks %s in\n%s", format, want[0], want[1], parts[want[0]])
		}
	}
}

// formattedPresentation returns a presentation with a text box holding
// every formatting P1 writes.
func formattedPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()
	pres, _ := NewPresentation(format)
	box := pres.AddSlide().AddTextBox(Rect{X: Cm(1), Y: Cm(1), Width: Cm(20), Height: Cm(10)}, "")
	p := box.Paragraphs()[0]
	p.AddText("Sales ")
	r := p.AddText("up 12%")
	r.SetBold(true)
	r.SetItalic(false)
	r.SetFont("Arial")
	check(t, r.SetSize(Pt(28)))
	r.SetColor(RGB(0xC0, 0, 0))
	check(t, r.SetUnderline(UnderlineDouble))
	check(t, r.SetLanguage("fr-FR"))
	p.AddLink(" here", "https://example.com/q3")
	check(t, p.SetAlignment(AlignCenter))
	p.SetIndentation(Cm(1), Cm(0.5), -Cm(0.5))
	check(t, p.SetSpacing(Pt(6), Pt(12)))
	check(t, p.SetLineSpacingMultiple(1.5))

	q := addParagraph(t, box, "")
	s := q.AddText("x\ny")
	s.SetSuperscript(true)
	s.SetStrikethrough(true)
	s.SetSmallCaps(true)
	check(t, s.SetLetterSpacing(Pt(1.5)))
	s.SetHighlight(RGB(0xFF, 0xFF, 0))
	s.SetEastAsianFont("MS Mincho")
	s.SetComplexScriptFont("Arial")
	q.SetRightToLeft(true)
	check(t, q.SetLineSpacingExact(Pt(20)))
	return pres
}

func TestSlideFormattingWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Pptx: {
			"ppt/slides/slide1.xml": {
				`<a:p><a:pPr marL="360000" marR="180000" indent="-180000" algn="ctr"><a:lnSpc><a:spcPct val="150000"/></a:lnSpc><a:spcBef><a:spcPts val="600"/></a:spcBef><a:spcAft><a:spcPts val="1200"/></a:spcAft></a:pPr><a:r><a:t>Sales </a:t></a:r>`,
				`<a:r><a:rPr lang="fr-FR" sz="2800" b="1" i="0" u="dbl"><a:solidFill><a:srgbClr val="C00000"/></a:solidFill><a:latin typeface="Arial"/></a:rPr><a:t>up 12%</a:t></a:r>`,
				`<a:r><a:rPr u="sng"><a:solidFill><a:schemeClr val="hlink"/></a:solidFill><a:hlinkClick r:id="rId2"/></a:rPr><a:t> here</a:t></a:r>`,
				`<a:p><a:pPr rtl="1"><a:lnSpc><a:spcPts val="2000"/></a:lnSpc></a:pPr><a:r><a:rPr strike="sngStrike" spc="150" cap="small" baseline="30000"><a:highlight><a:srgbClr val="FFFF00"/></a:highlight><a:ea typeface="MS Mincho"/><a:cs typeface="Arial"/></a:rPr><a:t>x</a:t></a:r><a:br><a:rPr strike="sngStrike" spc="150" cap="small" baseline="30000">`,
			},
			"ppt/slides/_rels/slide1.xml.rels": {`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/q3" TargetMode="External"/>`},
		},
		Odp: {
			"content.xml": {
				`<office:font-face-decls><style:font-face style:name="Arial" svg:font-family="Arial"/><style:font-face style:name="MS Mincho" svg:font-family="'MS Mincho'"/></office:font-face-decls>`,
				`<style:style style:name="gr1" style:family="graphic">`,
				`<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:text-align="center" fo:margin-left="1cm" fo:margin-right="0.5cm" fo:text-indent="-0.5cm" fo:margin-top="0.2117cm" fo:margin-bottom="0.4233cm" fo:line-height="150%"/></style:style>`,
				`<style:paragraph-properties fo:line-height="0.7056cm" style:writing-mode="rl-tb"/>`,
				`<style:text-properties style:font-name="Arial" fo:font-size="28pt"`,
				`<text:p text:style-name="P1">Sales<text:s/><text:span text:style-name="T1">up 12%</text:span><text:span text:style-name="T2"><text:a xlink:type="simple" xlink:href="https://example.com/q3"> here</text:a></text:span></text:p>`,
				`<text:span text:style-name="T3">x<text:line-break/>y</text:span>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := formattedPresentation(t, format).Write(&b); err != nil {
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
