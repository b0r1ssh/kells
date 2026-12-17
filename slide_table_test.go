package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestSlideTables(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	tb, err := s.AddTable(Rect{X: Cm(1), Y: Cm(2), Width: Cm(12), Height: Cm(4)}, 2, 3)
	check(t, err)
	if tb.Rows() != 2 || tb.Columns() != 3 {
		t.Errorf("a table of %d by %d", tb.Rows(), tb.Columns())
	}
	sh := s.Shapes()[0]
	if sh.Kind() != TableFrame || sh.Kind().String() != "table" {
		t.Errorf("kind %v", sh.Kind())
	}
	again, ok := sh.Table()
	if !ok || again.Rows() != 2 {
		t.Error("Shape.Table() lost the table")
	}
	if _, ok := s.AddShape(Rectangle, Rect{}).Table(); ok {
		t.Error("a rectangle holds a table")
	}

	// The table of a slide has the API of those of documents.
	c, _ := again.Cell(1, 1)
	p := c.AddParagraph("text")
	if p.SetList(NewDocumentList(t), 1) == nil {
		t.Error("a paragraph of a slide became a list item")
	}
	c.SetFillColor(RGB(0x44, 0x72, 0xC4))
	check(t, again.MergeCells(1, 1, 1, 2))
	if rows, cols := tb.CellSpan(1, 1); rows != 1 || cols != 2 {
		t.Errorf("CellSpan(1, 1) = %d, %d", rows, cols)
	}
	if text, _ := tb.Cell(1, 1); text.Text() != "text" {
		t.Error("the cell lost its text")
	}

	// Widths of their own set the width of the frame.
	check(t, tb.SetColumnWidths(Cm(2), Cm(3), Cm(4)))
	if f := sh.Frame(); f.Width != Cm(9) || f.Height != Cm(4) {
		t.Errorf("frame %+v", f)
	}

	for name, err := range map[string]error{
		"no rows":    func() error { _, err := s.AddTable(Rect{}, 0, 2); return err }(),
		"64 columns": func() error { _, err := s.AddTable(Rect{}, 1, 64); return err }(),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// NewDocumentList returns a list of another document.
func NewDocumentList(t *testing.T) *List {
	t.Helper()
	doc, _ := NewDocument(Docx)
	return doc.AddBulletList()
}

// slideTablesPresentation returns a presentation with a table of every
// kind P4 writes: merged cells, a fill, a dashed border, a link, alt text.
func slideTablesPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres, _ := NewPresentation(format)
	s := pres.AddSlide()
	tb, err := s.AddTable(Rect{X: Cm(1), Y: Cm(1), Width: Cm(6), Height: Cm(2)}, 2, 2)
	check(t, err)
	check(t, tb.MergeCells(1, 1, 1, 2))
	c, _ := tb.Cell(1, 1)
	c.AddParagraph("").AddLink("head", "https://example.com/t")
	c.SetFillColor(RGB(0x44, 0x72, 0xC4))
	c2, _ := tb.Cell(2, 2)
	check(t, c2.SetBorder(BorderBottom, BorderDashed, RGB(0, 0, 0xC0)))
	s.Shapes()[0].SetAltText("alt")
	return pres
}

func TestSlideTablesWritten(t *testing.T) {
	t.Parallel()

	thin := func(name string) string {
		return `<a:` + name + ` w="6350"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:` + name + `>`
	}
	grid := thin("lnL") + thin("lnR") + thin("lnT") + thin("lnB")
	wants := map[Format]map[string][]string{
		Pptx: {
			"ppt/slides/slide1.xml": {
				`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="Table 1" descr="alt"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>` +
					`<p:xfrm><a:off x="360000" y="360000"/><a:ext cx="2160000" cy="720000"/></p:xfrm>` +
					`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr/><a:tblGrid><a:gridCol w="1080000"/><a:gridCol w="1080000"/></a:tblGrid>` +
					`<a:tr h="360000"><a:tc gridSpan="2"><a:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr u="sng"><a:solidFill><a:srgbClr val="0563C1"/></a:solidFill><a:hlinkClick r:id="rId2"/></a:rPr><a:t>head</a:t></a:r></a:p></a:txBody>` +
					`<a:tcPr>` + grid + `<a:solidFill><a:srgbClr val="4472C4"/></a:solidFill></a:tcPr></a:tc>` +
					`<a:tc hMerge="1"><a:txBody><a:bodyPr/><a:lstStyle/><a:p/></a:txBody><a:tcPr>` + grid + `</a:tcPr></a:tc></a:tr>`,
				`<a:lnB w="6350"><a:solidFill><a:srgbClr val="0000C0"/></a:solidFill><a:prstDash val="dash"/></a:lnB>`,
			},
			"ppt/slides/_rels/slide1.xml.rels": {`Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/t" TargetMode="External"`},
		},
		Odp: {
			"content.xml": {
				`xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"`,
				`<style:style style:name="co1" style:family="table-column"><style:table-column-properties style:column-width="3cm" style:use-optimal-column-width="false"/></style:style>` +
					`<style:style style:name="ro1" style:family="table-row"><style:table-row-properties style:row-height="1cm" style:use-optimal-row-height="false"/></style:style>` +
					`<style:style style:name="ce1" style:family="table-cell"><loext:graphic-properties draw:fill="solid" draw:fill-color="#4472C4" draw:textarea-vertical-align="top" fo:padding-top="0.127cm" fo:padding-bottom="0.127cm" fo:padding-left="0.254cm" fo:padding-right="0.254cm"/>` +
					// Impress keeps half of a shared line in each cell.
					`<style:paragraph-properties fo:border-top="0.25pt solid #000000" fo:border-left="0.25pt solid #000000" fo:border-bottom="0.25pt solid #000000" fo:border-right="0.25pt solid #000000"/></style:style>`,
				`fo:border-bottom="0.25pt dashed #0000C0"`,
				`<draw:frame draw:style-name="gr1" svg:x="1cm" svg:y="1cm" svg:width="6cm" svg:height="2cm"><table:table><table:table-column table:style-name="co1"/><table:table-column table:style-name="co1"/>` +
					`<table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce1" table:number-columns-spanned="2"><text:p><text:span text:style-name="T1"><text:a xlink:type="simple" xlink:href="https://example.com/t">head</text:a></text:span></text:p></table:table-cell><table:covered-table-cell/></table:table-row>` +
					`<table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce2"/><table:table-cell table:style-name="ce3"/></table:table-row></table:table><svg:desc>alt</svg:desc></draw:frame>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := slideTablesPresentation(t, format).Write(&b); err != nil {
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
