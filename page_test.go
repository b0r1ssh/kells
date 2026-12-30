package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestPageSetup(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	w, h := doc.PageSize()
	top, right, bottom, left := doc.PageMargins()
	count, gap := doc.Columns()
	if w != Cm(21) || h != Cm(29.7) || doc.PageOrientation() != Portrait ||
		top != Cm(2.5) || right != Cm(2.5) || bottom != Cm(2.5) || left != Cm(2.5) ||
		doc.HeaderDistance() != Cm(1.25) || doc.FooterDistance() != Cm(1.25) || count != 1 || gap != Cm(1.25) {
		t.Errorf("defaults %v %v %v, %v %v %v %v, %v %v, %d %v", w, h, doc.PageOrientation(), top, right, bottom, left,
			doc.HeaderDistance(), doc.FooterDistance(), count, gap)
	}

	check(t, doc.SetPageSize(Inch(8.5), Inch(11)))
	check(t, doc.SetPageOrientation(Landscape))
	if w, h := doc.PageSize(); w != Inch(11) || h != Inch(8.5) || doc.PageOrientation() != Landscape {
		t.Errorf("landscape %v by %v", w, h)
	}
	check(t, doc.SetPageOrientation(Landscape))
	if w, _ := doc.PageSize(); w != Inch(11) {
		t.Error("landscape twice turned the page")
	}
	check(t, doc.SetPageMargins(Cm(3), Cm(2), Cm(1), Cm(4)))
	check(t, doc.SetHeaderDistance(Cm(1)))
	check(t, doc.SetFooterDistance(Cm(0.5)))
	check(t, doc.SetColumns(3, Cm(0.5)))
	top, right, bottom, left = doc.PageMargins()
	count, gap = doc.Columns()
	if top != Cm(3) || right != Cm(2) || bottom != Cm(1) || left != Cm(4) || doc.HeaderDistance() != Cm(1) ||
		doc.FooterDistance() != Cm(0.5) || count != 3 || gap != Cm(0.5) {
		t.Errorf("set %v %v %v %v, %v %v, %d %v", top, right, bottom, left, doc.HeaderDistance(), doc.FooterDistance(), count, gap)
	}
	if Portrait.String() != "portrait" || Orientation(5).String() != "Orientation(5)" {
		t.Error("String of orientations")
	}

	for name, err := range map[string]error{
		"page too small":      doc.SetPageSize(Cm(0.5), Cm(20)),
		"page too large":      doc.SetPageSize(Cm(20), Inch(23)),
		"page for no text":    doc.SetPageSize(Cm(7), Cm(20)),
		"unknown orientation": doc.SetPageOrientation(Orientation(2)),
		"negative margin":     doc.SetPageMargins(-1, 0, 0, 0),
		"margins for no text": doc.SetPageMargins(Cm(2), Cm(14), Cm(2), Cm(14)),
		"header past margin":  doc.SetHeaderDistance(Cm(4)),
		"negative footer":     doc.SetFooterDistance(-1),
		"no column":           doc.SetColumns(0, 0),
		"too many columns":    doc.SetColumns(46, 0),
		"negative gap":        doc.SetColumns(2, -1),
		"columns too narrow":  doc.SetColumns(30, Cm(1)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if w, _ := doc.PageSize(); w != Inch(11) {
		t.Error("a failed setter changed the page")
	}
}

func TestHeadersFooters(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	if _, ok := doc.Header(AllPages); ok {
		t.Error("a new document has a header")
	}
	h, err := doc.AddHeader(AllPages)
	check(t, err)
	h.AddParagraph("title")
	tb, err := h.AddTable(1, 2)
	check(t, err)
	c, _ := tb.Cell(1, 1)
	c.AddParagraph("in a cell")
	got, ok := doc.Header(AllPages)
	if !ok || len(got.Paragraphs()) != 1 || got.Paragraphs()[0].Text() != "title" || len(got.Tables()) != 1 {
		t.Errorf("Header() = %v, %v", got, ok)
	}
	f, err := doc.AddFooter(EvenPages)
	check(t, err)
	p := f.AddParagraph("page ")
	if r, err := p.AddPageNumber(); err != nil || r.Field() != PageNumberField || r.Text() != "" {
		t.Errorf("page number %v %q, %v", r.Field(), r.Text(), err)
	}
	p.AddText(" of ")
	if r, err := p.AddPageCount(); err != nil || r.Field() != PageCountField {
		t.Errorf("page count %v, %v", r.Field(), err)
	}
	if p.Text() != "page  of " || p.Runs()[0].Field() != NoField {
		t.Errorf("Text() = %q", p.Text())
	}
	if _, ok := doc.Footer(EvenPages); !ok {
		t.Error("no footer of the even pages")
	}
	if _, ok := doc.Footer(AllPages); ok {
		t.Error("a footer of all pages")
	}
	again, _ := doc.AddHeader(AllPages)
	if len(again.Paragraphs()) != 0 {
		t.Error("AddHeader kept the header it replaces")
	}
	doc.RemoveHeader(AllPages)
	doc.RemoveFooter(EvenPages)
	doc.RemoveHeader(HeaderKind(7))
	if _, ok := doc.Header(AllPages); ok {
		t.Error("RemoveHeader left the header")
	}
	if _, ok := doc.Footer(EvenPages); ok {
		t.Error("RemoveFooter left the footer")
	}
	if _, err := doc.AddHeader(HeaderKind(3)); err == nil {
		t.Error("a header of an unknown kind")
	}
	if _, err := doc.AddFooter(-1); err == nil {
		t.Error("a footer of an unknown kind")
	}
	if _, ok := doc.Header(HeaderKind(3)); ok {
		t.Error("a header of an unknown kind found")
	}
	for k, want := range map[HeaderKind]string{AllPages: "all pages", FirstPage: "first page", EvenPages: "even pages", 4: "HeaderKind(4)"} {
		if k.String() != want {
			t.Errorf("%d: %q", int(k), k.String())
		}
	}
	for f, want := range map[Field]string{NoField: "no field", PageNumberField: "page number", PageCountField: "page count", 9: "Field(9)"} {
		if f.String() != want {
			t.Errorf("%d: %q", int(f), f.String())
		}
	}
}

func TestBreaksAndWatermark(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("x")
	if _, set := p.BreakBefore(); set {
		t.Error("a new paragraph sets a break")
	}
	check(t, p.SetBreakBefore(ColumnBreak))
	if b, set := p.BreakBefore(); b != ColumnBreak || !set {
		t.Errorf("BreakBefore() = %v, %v", b, set)
	}
	style, _ := doc.ParagraphStyle("Heading 1")
	check(t, style.SetBreakBefore(PageBreak))
	if b, _ := style.BreakBefore(); b != PageBreak {
		t.Errorf("style break %v", b)
	}
	if p.SetBreakBefore(Break(3)) == nil || Break(3).String() != "Break(3)" || NoBreak.String() != "no break" {
		t.Error("unknown break")
	}

	if _, ok := doc.Watermark(); ok {
		t.Error("a new document has a watermark")
	}
	check(t, doc.SetWatermark("DRAFT"))
	if w, ok := doc.Watermark(); w != "DRAFT" || !ok {
		t.Errorf("Watermark() = %q, %v", w, ok)
	}
	for _, bad := range []string{"", "  ", "two\nlines"} {
		if doc.SetWatermark(bad) == nil {
			t.Errorf("watermark %q", bad)
		}
	}
	doc.RemoveWatermark()
	if _, ok := doc.Watermark(); ok {
		t.Error("RemoveWatermark left it")
	}
}

// pageDocument returns a document of all D6 writes: a Letter page in
// landscape, margins, two columns, a header and a footer of all pages, of
// the first page and of the even pages, page numbers, breaks and a
// watermark.
func pageDocument(t *testing.T, format Format) *Document {
	t.Helper()

	doc, _ := NewDocument(format)
	check(t, doc.SetPageSize(Inch(11), Inch(8.5)))
	check(t, doc.SetPageMargins(Cm(3), Cm(2), Cm(2.5), Cm(2)))
	check(t, doc.SetHeaderDistance(Cm(1)))
	check(t, doc.SetColumns(2, Cm(1)))
	check(t, doc.SetWatermark("CONFIDENTIAL"))
	h, _ := doc.AddHeader(AllPages)
	h.AddParagraph("all")
	f, _ := doc.AddFooter(AllPages)
	p := f.AddParagraph("page ")
	number, err := p.AddPageNumber()
	check(t, err)
	number.SetBold(true)
	p.AddText(" of ")
	_, err = p.AddPageCount()
	check(t, err)
	first, _ := doc.AddHeader(FirstPage)
	_, err = first.AddTable(1, 1)
	check(t, err)
	even, _ := doc.AddFooter(EvenPages)
	even.AddParagraph("even")
	check(t, doc.AddParagraph("column").SetBreakBefore(ColumnBreak))
	check(t, doc.AddParagraph("page").SetBreakBefore(PageBreak))
	return doc
}

func TestPageWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Docx: {
			"word/document.xml": {
				`<w:p><w:r><w:br w:type="column"/></w:r><w:r><w:t>column</w:t></w:r></w:p><w:p><w:pPr><w:pageBreakBefore/></w:pPr><w:r><w:t>page</w:t></w:r></w:p>`,
				`<w:sectPr><w:headerReference w:type="default" r:id="rIdheader1"/><w:headerReference w:type="first" r:id="rIdheader2"/><w:headerReference w:type="even" r:id="rIdheader3"/>` +
					`<w:footerReference w:type="default" r:id="rIdfooter1"/><w:footerReference w:type="even" r:id="rIdfooter2"/>` +
					`<w:pgSz w:w="15840" w:h="12240" w:orient="landscape"/><w:pgMar w:top="1701" w:right="1134" w:bottom="1417" w:left="1134" w:header="567" w:footer="709" w:gutter="0"/>` +
					`<w:cols w:space="567" w:num="2"/><w:titlePg/></w:sectPr></w:body>`,
			},
			"word/_rels/document.xml.rels": {
				`<Relationship Id="rIdheader1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/>`,
				`<Relationship Id="rIdfooter2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer2.xml"/>`,
				`<Relationship Id="rIdSettings" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings" Target="settings.xml"/>`,
			},
			"[Content_Types].xml": {
				`<Override PartName="/word/header1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/>`,
				`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>`,
				`<Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/>`,
			},
			"word/settings.xml": {`<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:evenAndOddHeaders/>` + docxCompat + docxColors + `</w:settings>`},
			"word/header1.xml": {
				`xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" xmlns:w10="urn:schemas-microsoft-com:office:word"><w:p><w:r><w:rPr><w:noProof/></w:rPr><w:pict><v:shapetype id="_x0000_t136"`,
				`<v:shape id="PowerPlusWaterMarkObject1" o:spid="_x0000_s2049" type="#_x0000_t136" style="position:absolute;margin-left:0;margin-top:0;width:` +
					`516.01pt;height:129pt;rotation:315;z-index:-251657216;mso-position-horizontal:center;mso-position-horizontal-relative:margin;mso-position-vertical:center;mso-position-vertical-relative:margin" ` +
					`o:allowincell="f" fillcolor="silver" stroked="f"><v:fill opacity=".5"/><v:textpath style="font-family:&quot;Calibri&quot;;font-size:1pt" string="CONFIDENTIAL"/>` +
					`<w10:wrap anchorx="margin" anchory="margin"/></v:shape></w:pict></w:r><w:r><w:t>all</w:t></w:r></w:p></w:hdr>`,
			},
			"word/header2.xml": {`<w:tc><w:tcPr><w:tcW w:w="9360" w:type="dxa"/><w:tcBorders>`, `PowerPlusWaterMarkObject2`},
			"word/header3.xml": {`<w:p><w:r><w:rPr><w:noProof/></w:rPr><w:pict>`, `PowerPlusWaterMarkObject3`, `</w:pict></w:r></w:p></w:hdr>`},
			"word/footer1.xml": {
				`<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
					`<w:p><w:r><w:t xml:space="preserve">page </w:t></w:r><w:fldSimple w:instr=" PAGE "><w:r><w:rPr><w:b/><w:bCs/></w:rPr><w:t>1</w:t></w:r></w:fldSimple>` +
					`<w:r><w:t xml:space="preserve"> of </w:t></w:r><w:fldSimple w:instr=" NUMPAGES "><w:r><w:t>1</w:t></w:r></w:fldSimple></w:p></w:ftr>`,
			},
		},
		Odt: {
			"content.xml": {
				`<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:break-before="column"/></style:style>` +
					`<style:style style:name="P2" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:break-before="page"/></style:style>`,
				`<text:p text:style-name="P1">column</text:p><text:p text:style-name="P2">page</text:p>`,
			},
			"styles.xml": {
				`<style:style style:name="MT1" style:family="text"><style:text-properties fo:font-weight="bold" style:font-weight-asian="bold" style:font-weight-complex="bold"/></style:style>`,
				`<style:style style:name="Mwatermark" style:family="graphic"><style:graphic-properties draw:stroke="none" draw:fill="solid" draw:fill-color="#c0c0c0" draw:opacity="50%" ` +
					`draw:auto-grow-height="false" draw:auto-grow-width="false" fo:min-height="4.5509cm" fo:min-width="18.2038cm"`,
				`<style:page-layout style:name="Mpm1"><style:page-layout-properties fo:page-width="27.94cm" fo:page-height="21.59cm" style:print-orientation="landscape" ` +
					`fo:margin-top="1cm" fo:margin-bottom="1.25cm" fo:margin-left="2cm" fo:margin-right="2cm"><style:columns fo:column-count="2" fo:column-gap="1cm"/></style:page-layout-properties>` +
					`<style:header-style><style:header-footer-properties fo:min-height="2cm" fo:margin-bottom="1.9cm" style:dynamic-spacing="true"/></style:header-style>` +
					`<style:footer-style><style:header-footer-properties fo:min-height="1.25cm" fo:margin-top="1.15cm" style:dynamic-spacing="true"/></style:footer-style></style:page-layout>`,
				`<style:master-page style:name="Standard" style:page-layout-name="Mpm1"><style:header><text:p text:style-name="Standard"><draw:custom-shape text:anchor-type="char" draw:z-index="0" ` +
					`draw:name="PowerPlusWaterMarkObject1" draw:style-name="Mwatermark" svg:width="18.2038cm" svg:height="4.5509cm" draw:transform="rotate (0.7853981633974483) translate (3.925cm 12.872cm)">`,
				`<text:p text:style-name="MPwatermark">CONFIDENTIAL</text:p><draw:enhanced-geometry`,
				`</draw:custom-shape>all</text:p></style:header><style:header-left><text:p text:style-name="Standard"><draw:custom-shape`,
				`PowerPlusWaterMarkObject2`, `</draw:custom-shape></text:p></style:header-left><style:header-first><text:p text:style-name="Standard"><draw:custom-shape`,
				`PowerPlusWaterMarkObject3`, `</draw:custom-shape></text:p><table:table table:name="MTable1"`, `</table:table><text:p text:style-name="Standard"/></style:header-first>`,
				`<style:footer><text:p text:style-name="Standard">page<text:s/><text:span text:style-name="MT1"><text:page-number text:select-page="current">1</text:page-number></text:span> of<text:s/><text:page-count>1</text:page-count></text:p></style:footer>` +
					`<style:footer-left><text:p text:style-name="Standard">even</text:p></style:footer-left><style:footer-first><text:p text:style-name="Standard"/></style:footer-first></style:master-page>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		check(t, pageDocument(t, format).Write(&b))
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

// TestDefaultPageWritten checks that a document that sets no page has A4
// pages with margins of 2.5 cm, without headers.
func TestDefaultPageWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format][2]string{
		Docx: {"word/document.xml", `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1417" w:right="1417" w:bottom="1417" w:left="1417" w:header="709" w:footer="709" w:gutter="0"/><w:cols w:space="709"/></w:sectPr>`},
		Odt: {"styles.xml", `<style:page-layout style:name="Mpm1"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm" style:print-orientation="portrait" ` +
			`fo:margin-top="2.5cm" fo:margin-bottom="2.5cm" fo:margin-left="2.5cm" fo:margin-right="2.5cm"/><style:header-style/><style:footer-style/></style:page-layout></office:automatic-styles>` +
			`<office:master-styles><style:master-page style:name="Standard" style:page-layout-name="Mpm1"/></office:master-styles>`},
	}
	for format, want := range wants {
		doc, _ := NewDocument(format)
		var b bytes.Buffer
		check(t, doc.Write(&b))
		got, names := readZip(t, b.Bytes())
		if !strings.Contains(string(got[want[0]]), want[1]) {
			t.Errorf("%v: %s lacks\n%s\nin\n%s", format, want[0], want[1], got[want[0]])
		}
		for _, n := range names {
			if strings.Contains(n, "header") || strings.Contains(n, "footer") {
				t.Errorf("%v: %s without headers", format, n)
			}
		}
	}
}
