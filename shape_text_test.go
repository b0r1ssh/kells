package kells

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// checkTexts checks the text of shapes: want gives that of each paragraph,
// its alignment and the color of its first run, "-" for what is unset.
func checkTexts(t *testing.T, name string, shapes []*Shape, want ...string) {
	t.Helper()
	var got []string
	for _, sh := range shapes {
		for _, p := range sh.model.Paragraphs {
			align, color := "-", "-"
			if a := p.Format.Align; a.Set {
				align = []string{"left", "center", "right", "justify"}[a.Value]
			}
			if len(p.Runs) > 0 && p.Runs[0].Format.Color.Set {
				color = p.Runs[0].Format.Color.Value.Hex()
			}
			got = append(got, fmt.Sprintf("%s: %s %s", p.Text(), align, color))
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestReadShapeText checks that the text of a shape of pptx or xlsx that
// sets no alignment nor color reads with those it shows: of the list style
// of the shape, of its style, of the default text style of the
// presentation, in the colors of the master, or else left and in the color
// of text. That of a shape of kells, centered and white by its list style,
// stays unset.
func TestReadShapeText(t *testing.T) {
	t.Parallel()

	paragraph := func(level int, text string) string {
		return fmt.Sprintf(`<a:p><a:pPr lvl="%d"/><a:r><a:t>%s</a:t></a:r></a:p>`, level, text)
	}
	listLevel := func(level int, align, color string) string {
		return fmt.Sprintf(`<a:lvl%dpPr algn="%s"><a:defRPr><a:solidFill>%s</a:solidFill></a:defRPr></a:lvl%[1]dpPr>`, level, align, color)
	}
	const red, white, text = `<a:srgbClr val="FF0000"/>`, `<a:srgbClr val="FFFFFF"/>`, `<a:schemeClr val="tx1"/>`
	body := func(list, paragraphs string) string {
		return `<a:bodyPr/><a:lstStyle>` + list + `</a:lstStyle>` + paragraphs
	}
	own := body(listLevel(1, "r", red), paragraph(0, "own")+paragraph(1, "below")+
		`<a:p><a:pPr algn="just"/><a:r><a:rPr><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill></a:rPr><a:t>set</a:t></a:r></a:p>`)
	empty := body("", `<a:p><a:endParaRPr/></a:p>`) // a shape without text
	const style = `<a:lnRef idx="0"/><a:fillRef idx="0"/><a:effectRef idx="0"/><a:fontRef idx="minor"><a:srgbClr val="4472C4"/></a:fontRef>`

	pres, _ := NewPresentation(Pptx)
	sh := pres.AddSlide().AddShape(Rectangle, Rect{Width: Cm(5), Height: Cm(3)})
	addParagraph(t, sh, "kells")
	check(t, addParagraph(t, sh, "deeper").SetLevel(2))
	shape := func(style, body string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="9" name=""/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:prstGeom prst="rect"/></p:spPr>` + style + `<p:txBody>` + body + `</p:txBody></p:sp>`
	}
	parts := written(t, pres)
	edit(t, parts, "ppt/slides/slide1.xml", `</p:spTree>`, shape("", body("", paragraph(0, "plain")+paragraph(2, "third")))+shape("", own)+shape("", empty)+
		shape(`<p:style>`+style+`</p:style>`, body("", paragraph(0, "styled")))+`</p:spTree>`)
	slides := func(name string, want ...string) {
		src := source(t, parts)
		read, err := ReadPresentation(src, src.Size())
		check(t, err)
		shapes := read.Slides()[0].Shapes()
		checkTexts(t, name, shapes, want...)
		if v, _ := shapes[1].VerticalAlignment(); v != AlignTop {
			t.Errorf("%s: a text of no anchor sits at %v, want the top", name, v)
		}
	}
	slides("pptx", "kells: - -", "deeper: center FFFFFF", "plain: left 000000", "third: left 000000", "own: right FF0000", "below: left 000000", "set: justify 00FF00", "styled: left 4472C4")
	edit(t, parts, "ppt/presentation.xml", `</p:presentation>`, `<p:defaultTextStyle><a:defPPr/>`+listLevel(1, "just", text)+listLevel(2, "ctr", white)+`</p:defaultTextStyle></p:presentation>`)
	edit(t, parts, "ppt/slideMasters/slideMaster1.xml", `tx1="dk1"`, `tx1="accent2"`)
	slides("pptx of a default text style", "kells: - -", "deeper: center FFFFFF", "plain: justify ED7D31", "third: left ED7D31", "own: right FF0000", "below: - -", "set: justify 00FF00", "styled: justify 4472C4")

	wb, _ := NewWorkbook(Xlsx)
	sheet, _ := wb.AddSheet("S")
	sh, err := sheet.AddShape(Rectangle, "B2:C4")
	check(t, err)
	addParagraph(t, sh, "kells")
	parts = written(t, wb)
	shape = func(style, body string) string {
		return `<xdr:absoluteAnchor><xdr:pos x="0" y="0"/><xdr:ext cx="9" cy="9"/><xdr:sp><xdr:nvSpPr><xdr:cNvPr id="9" name=""/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr><a:prstGeom prst="rect"/></xdr:spPr>` +
			style + `<xdr:txBody>` + body + `</xdr:txBody></xdr:sp><xdr:clientData/></xdr:absoluteAnchor>`
	}
	edit(t, parts, "xl/drawings/drawing1.xml", `</xdr:wsDr>`, shape("", body("", paragraph(0, "plain")))+shape("", own)+shape("", empty)+
		shape(`<xdr:style>`+style+`</xdr:style>`, body("", paragraph(0, "styled")))+`</xdr:wsDr>`)
	src := source(t, parts)
	read, err := ReadWorkbook(src, src.Size())
	check(t, err)
	checkTexts(t, "xlsx", read.Sheets()[0].Shapes(),
		"kells: center FFFFFF", "plain: left 000000", "own: right FF0000", "below: left 000000", "set: justify 00FF00", "styled: left 4472C4")
}

// source returns the file of parts.
func source(t *testing.T, parts map[string][]byte) *bytes.Reader {
	t.Helper()
	return bytes.NewReader(rebuild(t, parts, slices.Sorted(maps.Keys(parts))))
}

// TestReadDocumentShapeText checks that the text of a shape of a document
// that sets no alignment nor color reads with those it shows: of its
// styles, of the style of the shape, or else left and automatic, black, or
// white on a dark fill.
func TestReadDocumentShapeText(t *testing.T) {
	t.Parallel()

	paragraph := func(style, char, text string) string {
		return `<w:p><w:pPr><w:pStyle w:val="` + style + `"/></w:pPr><w:r><w:rPr><w:rStyle w:val="` + char + `"/></w:rPr><w:t>` + text + `</w:t></w:r></w:p>`
	}
	texts := `<w:txbxContent>` + paragraph("", "", "plain") + paragraph("Q", "", "quote") + paragraph("L", "", "loop") + paragraph("", "S", "strong") + `</w:txbxContent>`
	shape := func(fill, style string) string {
		return `<w:p><w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"><wp:extent cx="900000" cy="900000"/>` +
			`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">` +
			`<wps:wsp xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:cNvSpPr/><wps:spPr><a:prstGeom prst="rect"/><a:solidFill><a:srgbClr val="` + fill + `"/></a:solidFill></wps:spPr>` +
			style + `<wps:txbx>` + texts + `</wps:txbx><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	}
	const (
		styles = `<w:style w:type="paragraph" w:styleId="B"><w:name w:val="Base"/><w:pPr><w:jc w:val="right"/></w:pPr><w:rPr><w:color w:val="112233"/></w:rPr></w:style>` +
			`<w:style w:type="paragraph" w:styleId="Q"><w:name w:val="Quote"/><w:basedOn w:val="B"/></w:style>` +
			`<w:style w:type="paragraph" w:styleId="L"><w:name w:val="Loop"/><w:basedOn w:val="L"/></w:style>` +
			`<w:style w:type="character" w:styleId="S"><w:name w:val="Strong"/><w:rPr><w:color w:val="445566"/></w:rPr></w:style>`
		style = `<wps:style><a:lnRef idx="0"/><a:fillRef idx="0"/><a:effectRef idx="0"/><a:fontRef idx="minor"><a:srgbClr val="FFEEDD"/></a:fontRef></wps:style>`
		vml   = `<w:p><w:r><w:pict><v:rect xmlns:v="urn:schemas-microsoft-com:vml" style="width:72pt;height:36pt"><v:textbox>`
	)
	shapes := func(doc *Document) []*Shape {
		var all []*Shape
		for _, p := range doc.Paragraphs() {
			all = append(all, p.Shapes()...)
		}
		return all
	}
	src := minimalDocx(t, shape("FFFFFF", "")+shape("1F497D", "")+shape("FFFFFF", style)+vml+texts+`</v:textbox></v:rect></w:pict></w:r></w:p>`, styles, "")
	doc, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	want := []string{
		"plain: left 000000", "quote: right 112233", "loop: left 000000", "strong: left 445566",
		"plain: left -", "quote: right 112233", "loop: left -", "strong: left 445566",
		"plain: left FFEEDD", "quote: right 112233", "loop: left FFEEDD", "strong: left 445566",
		"plain: left 000000", "quote: right 112233", "loop: left 000000", "strong: left 445566",
	}
	checkTexts(t, "docx", shapes(doc), want...)
	for i := range want {
		want[i] = strings.Replace(want[i], " -", " FFFFFF", 1) // as writers write what is unset
	}
	checkTexts(t, "docx read again", shapes(reread(t, doc)), want...)
}

// TestReadODFShapeText checks that the text of a shape of ODF that sets no
// alignment nor color reads with those it shows: of its graphic style, or
// else left and automatic, black, or white on a dark fill or page.
func TestReadODFShapeText(t *testing.T) {
	t.Parallel()

	style := func(name, fill, props string) string {
		return `<style:style style:name="` + name + `" style:family="graphic" style:parent-style-name="named"><style:graphic-properties draw:fill="solid" draw:fill-color="` + fill + `"/>` + props + `</style:style>`
	}
	const (
		center = `<style:paragraph-properties fo:text-align="center"/>`
		end    = `<style:paragraph-properties fo:text-align="end"/>`
		blue   = `<style:text-properties fo:color="#0000C0"/>`
		auto   = `<style:text-properties fo:color="#0000C0" style:use-window-font-color="true"/>`
		none   = `<style:style style:name="none" style:family="graphic"><style:graphic-properties draw:fill="none"/></style:style>`
	)
	styles := style("light", "#FFFFFF", "") + style("dark", "#1F497D", "") + style("blue", "#FFFFFF", center+blue) + style("auto", "#FFFFFF", end+auto) + none +
		`<style:style style:name="night" style:family="drawing-page"><style:drawing-page-properties draw:fill="solid" draw:fill-color="#101040"/></style:style>`
	var drawings strings.Builder
	for _, name := range []string{"light", "dark", "blue", "auto", "none"} {
		drawings.WriteString(`<draw:custom-shape draw:style-name="` + name + `" svg:width="5cm" svg:height="3cm"><text:p>` + name + `</text:p><draw:enhanced-geometry draw:type="rectangle"/></draw:custom-shape>`)
	}
	const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" ` +
		`xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" ` +
		`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"`
	source := func(kind, body string) *bytes.Reader {
		return bytes.NewReader(buildZip(t, "mimetype", "application/vnd.oasis.opendocument."+kind,
			"styles.xml", `<office:document-styles `+ns+`><office:styles><style:default-style style:family="graphic">`+blue+`</style:default-style>`+
				`<style:style style:name="named" style:family="graphic"><style:text-properties style:use-window-font-color="true"/></style:style></office:styles></office:document-styles>`,
			"content.xml", `<office:document-content `+ns+`><office:automatic-styles>`+styles+`</office:automatic-styles><office:body><office:`+kind+`>`+
				body+`</office:`+kind+`></office:body></office:document-content>`))
	}
	want := []string{"light: left 000000", "dark: left -", "blue: - 0000C0", "auto: right 000000", "none: left 0000C0"}

	src := source("text", `<text:p>`+drawings.String()+`</text:p>`)
	doc, err := ReadDocument(src, src.Size())
	check(t, err)
	checkTexts(t, "odt", doc.Paragraphs()[0].Shapes(), want...)

	src = source("presentation", `<draw:page draw:style-name="night">`+drawings.String()+`</draw:page>`)
	pres, err := ReadPresentation(src, src.Size())
	check(t, err)
	checkTexts(t, "odp", pres.Slides()[0].Shapes(), want...)

	src = source("spreadsheet", `<table:table table:name="S"><table:shapes>`+drawings.String()+`</table:shapes></table:table>`)
	wb, err := ReadWorkbook(src, src.Size())
	check(t, err)
	checkTexts(t, "ods", wb.Sheets()[0].Shapes(), want...)
}

// TestReadCutShapeText checks that a file of ODF cut in the text of a shape is
// said to be damaged.
func TestReadCutShapeText(t *testing.T) {
	t.Parallel()

	frame := Rect{Width: Cm(4), Height: Cm(2)}
	pres, _ := NewPresentation(Odp)
	addParagraph(t, pres.AddSlide().AddShape(Rectangle, frame), "cut here")
	doc, _ := NewDocument(Odt)
	sh, err := doc.AddParagraph("").AddShape(Rectangle, frame)
	check(t, err)
	addParagraph(t, sh, "cut here")
	book, _ := NewWorkbook(Ods)
	sheet, _ := book.AddSheet("Cut")
	sh, err = sheet.AddShape(Rectangle, "B2:D6")
	check(t, err)
	addParagraph(t, sh, "cut here")
	for name, f := range map[string]File{"cut.odp": pres, "cut.odt": doc, "cut.ods": book} {
		parts := written(t, f)
		content, _, found := bytes.Cut(parts["content.xml"], []byte("here"))
		if !found {
			t.Fatalf("%s: no text in the shape", name)
		}
		parts["content.xml"] = content
		path := filepath.Join(t.TempDir(), name)
		check(t, os.WriteFile(path, rebuild(t, parts, slices.Sorted(maps.Keys(parts))), 0o600))
		if _, err := Open(path); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v, want ErrCorrupt", name, err)
		}
	}
}
