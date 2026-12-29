package kells

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

func TestLength(t *testing.T) {
	t.Parallel()

	if Cm(2.54) != Inch(1) || Pt(72) != Inch(1) || Mm(10) != Cm(1) || Inch(1) != 914400*EMU {
		t.Errorf("units disagree: %d %d %d %d", Cm(2.54), Inch(1), Pt(72), Mm(10))
	}
	if got := Inch(1).String(); got != "2.54cm" {
		t.Errorf("Inch(1).String() = %q", got)
	}
	if got := Pt(1).String(); got != "0.0353cm" {
		t.Errorf("Pt(1).String() = %q", got)
	}
	l := Cm(3)
	if l.Centimeters() != 3 || l.Millimeters() != 30 || math.Abs(l.Inches()-3/2.54) > 1e-12 || math.Abs(l.Points()-3/2.54*72) > 1e-9 {
		t.Errorf("Cm(3) converts to %v cm, %v mm, %v in, %v pt", l.Centimeters(), l.Millimeters(), l.Inches(), l.Points())
	}
}

func TestParagraphs(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	doc.AddParagraph("First")
	p := doc.AddParagraph("a\tb\r\nc\rd")
	doc.AddParagraph("")
	if got := p.Text(); got != "a\tb\nc\nd" {
		t.Errorf("Text() = %q", got)
	}
	paragraphs := doc.Paragraphs()
	texts := make([]string, 0, len(paragraphs))
	for _, p := range paragraphs {
		texts = append(texts, p.Text())
	}
	if got := strings.Join(texts, "|"); got != "First|a\tb\nc\nd|" {
		t.Errorf("paragraphs %q", got)
	}
}

func TestSlides(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Odp)
	first := pres.AddSlide()
	second := pres.AddSlide()
	frame := Rect{X: Cm(2), Y: -Cm(1), Width: Cm(20), Height: -Cm(3)}
	box := second.AddTextBox(frame, "Title\r\n\tIndented\n")
	box.AddParagraph("line\nbreak")
	if n := len(pres.Slides()); n != 2 || len(first.Shapes()) != 0 || len(second.Shapes()) != 1 {
		t.Fatalf("%d slides, text boxes %d and %d", n, len(first.Shapes()), len(second.Shapes()))
	}
	got := pres.Slides()[1].Shapes()[0]
	if f := got.Frame(); f != (Rect{X: Cm(2), Y: -Cm(1), Width: Cm(20), Height: 0}) {
		t.Errorf("frame %+v", f)
	}
	if text := got.Text(); text != "Title\n\tIndented\n\nline\nbreak" {
		t.Errorf("text %q", text)
	}
	if ps := got.Paragraphs(); len(ps) != 4 || ps[3].Text() != "line\nbreak" {
		t.Errorf("%d paragraphs", len(ps))
	}
}

func TestSheetNames(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	if _, err := book.AddSheet("Data"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "  ", "DATA", "a:b", `a\b`, "a/b", "a?b", "a*b", "a[b", "a]b", "'quoted", "quoted'", "history",
		strings.Repeat("x", 32), "tab\there", strings.Repeat("😀", 16)} {
		if _, err := book.AddSheet(name); err == nil {
			t.Errorf("AddSheet(%q) succeeded", name)
		}
	}
	for _, name := range []string{strings.Repeat("x", 31), "Résumé 2026", "it's", strings.Repeat("😀", 15)} {
		if _, err := book.AddSheet(name); err != nil {
			t.Errorf("AddSheet(%q): %v", name, err)
		}
	}
	if s, ok := book.Sheet("data"); !ok || s.Name() != "Data" {
		t.Errorf("Sheet(data) = %v, %v", s, ok)
	}
	if _, ok := book.Sheet("missing"); ok {
		t.Error("Sheet(missing) found")
	}
	if n := len(book.Sheets()); n != 5 {
		t.Errorf("%d sheets", n)
	}
}

func TestCells(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Ods)
	sheet, _ := book.AddSheet("Data")
	set := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	set(sheet.SetCellText("C1", "third"))
	set(sheet.SetCellText("A1", "first"))
	set(sheet.SetCellNumber("b1", 46.5))
	set(sheet.SetCellText("A3", "two\r\nlines"))
	set(sheet.SetCellNumber("A2", 1))
	set(sheet.SetCellNumber("A2", -2)) // replaces
	set(sheet.SetCellText("XFD1048576", "corner"))

	for ref, want := range map[string]Cell{
		"A1": {Type: TextCell, Text: "first"}, "B1": {Type: NumberCell, Number: 46.5}, "C1": {Type: TextCell, Text: "third"},
		"A2": {Type: NumberCell, Number: -2}, "A3": {Type: TextCell, Text: "two\nlines"}, "D9": {Type: EmptyCell},
		"xfd1048576": {Type: TextCell, Text: "corner"},
	} {
		got, err := sheet.Cell(ref)
		if err != nil || got != want {
			t.Errorf("Cell(%s) = %+v, %v, want %+v", ref, got, err, want)
		}
	}
	if text, err := sheet.CellText("B1"); err != nil || text != "46.5" {
		t.Errorf("CellText(B1) = %q, %v", text, err)
	}
	// The model keeps rows and cells in order, whatever the order they
	// were set in.
	rows := sheet.model.Rows
	if len(rows) != 4 || rows[0].Index != 0 || rows[1].Index != 1 || rows[2].Index != 2 || rows[3].Index != 1<<20-1 {
		t.Fatalf("rows %+v", rows)
	}
	if c := rows[0].Cells; len(c) != 3 || c[0].Col != 0 || c[1].Col != 1 || c[2].Col != 2 {
		t.Errorf("cells of row 1 %+v", c)
	}

	for _, ref := range []string{"", "A", "1", "A0", "A01", "XFE1", "A1048577", "$A$1", "AAAA1", "A1B", "A 1", "É1", "A-1"} {
		if err := sheet.SetCellText(ref, "x"); err == nil {
			t.Errorf("SetCellText(%q) succeeded", ref)
		}
		if _, err := sheet.Cell(ref); err == nil {
			t.Errorf("Cell(%q) succeeded", ref)
		}
	}
	for _, n := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if err := sheet.SetCellNumber("A1", n); err == nil {
			t.Errorf("SetCellNumber(%v) succeeded", n)
		}
	}
	if err := sheet.SetCellText("A1", strings.Repeat("x", 32768)); err == nil {
		t.Error("text of 32768 characters accepted")
	}
	if err := sheet.SetCellText("A1", strings.Repeat("x", 32767)); err != nil {
		t.Error(err)
	}
}

// addContent fills f with content of its kind, for the tests of what the
// writers write.
func addContent(t *testing.T, f File) {
	t.Helper()
	switch f := f.(type) {
	case *Document:
		f.AddParagraph("").AddLink("link", "https://example.com")
		f.AddParagraph("Hello  world, \ttab")
		f.AddParagraph("line\nbreak ")
		f.AddParagraph("")
		f.AddParagraph(" lead & <tags>")
	case *Presentation:
		f.AddSlide()
		s := f.AddSlide()
		s.AddTextBox(Rect{X: Cm(2), Y: Cm(1.5), Width: Cm(20), Height: Cm(3)}, "Title\nsecond  line")
		s.AddTextBox(Rect{Width: Inch(1), Height: Inch(1)}, "")
		s.AddTextBox(Rect{Width: Inch(1), Height: Inch(1)}, "").Paragraphs()[0].AddLink("link", "https://example.com")
	case *Workbook:
		data, err := f.AddSheet("Data")
		if err != nil {
			t.Fatal(err)
		}
		check(t, data.SetCellText("A1", "Region"))
		check(t, data.SetCellNumber("B1", 46.5))
		check(t, data.SetCellText("A2", "Region"))
		check(t, data.SetCellText("D4", " spaced  text\nline"))
		check(t, data.SetCellNumber("AA10", -1e-7))
		if _, err := f.AddSheet("Empty"); err != nil {
			t.Fatal(err)
		}
	}
}

// contentWant lists, for each format, pieces of the parts kells writes for
// the content of addContent.
var contentWant = map[Format]map[string][]string{
	Docx: {"word/document.xml": {
		`<w:p><w:r><w:t xml:space="preserve">Hello  world, </w:t><w:tab/><w:t>tab</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>line</w:t><w:br/><w:t xml:space="preserve">break </w:t></w:r></w:p>`,
		`<w:p/>`,
		`<w:t xml:space="preserve"> lead &amp; &lt;tags&gt;</w:t>`,
	}},
	Odt: {"content.xml": {
		`<text:p>Hello<text:s text:c="2"/>world,<text:s/><text:tab/>tab</text:p>`,
		`<text:p>line<text:line-break/>break<text:s/></text:p>`,
		`<text:p/>`,
		`<text:p><text:s/>lead &amp; &lt;tags&gt;</text:p>`,
	}},
	Pptx: {
		"ppt/presentation.xml":  {`<p:sldIdLst><p:sldId id="256" r:id="rId2"/><p:sldId id="257" r:id="rId3"/></p:sldIdLst>`},
		"ppt/slides/slide1.xml": {`<p:grpSpPr/></p:spTree>`},
		"ppt/slides/slide2.xml": {
			`<a:off x="720000" y="540000"/><a:ext cx="7200000" cy="1080000"/>`,
			`<a:p><a:r><a:t>Title</a:t></a:r></a:p><a:p><a:r><a:t>second  line</a:t></a:r></a:p>`,
			`<a:ext cx="914400" cy="914400"/>`, `<a:p/>`, `name="TextBox 2"`,
		},
		"ppt/slides/_rels/slide1.xml.rels": {`Target="../slideLayouts/slideLayout6.xml"`},
	},
	Odp: {
		"content.xml": {
			`<draw:page draw:name="page1" draw:master-page-name="Kells" presentation:presentation-page-layout-name="AL6T20"/>`,
			`svg:x="2cm" svg:y="1.5cm" svg:width="20cm" svg:height="3cm"><draw:text-box><text:p>Title</text:p><text:p>second<text:s text:c="2"/>line</text:p></draw:text-box>`,
			`svg:width="2.54cm" svg:height="2.54cm"><draw:text-box><text:p/></draw:text-box>`,
		},
		"styles.xml": {`<office:styles><style:default-style style:family="graphic"><style:paragraph-properties style:font-independent-line-spacing="true"/><style:text-properties style:font-name="Calibri"`, `fo:page-width="33.8667cm" fo:page-height="19.05cm"`, `<style:master-page style:name="Kells" style:page-layout-name="PM1" draw:style-name="Mdp1"><loext:theme `},
	},
	Xlsx: {
		"xl/workbook.xml":      {`<sheet name="Data" sheetId="1" r:id="rId1"/><sheet name="Empty" sheetId="2" r:id="rId2"/>`},
		"xl/sharedStrings.xml": {`count="3" uniqueCount="2"`, `<si><t>Region</t></si><si><t xml:space="preserve"> spaced  text` + "\n" + `line</t></si>`},
		"xl/worksheets/sheet1.xml": {
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1"><v>46.5</v></c></row><row r="2"><c r="A2" t="s"><v>0</v></c></row>`,
			`<row r="4"><c r="D4" t="s"><v>1</v></c></row><row r="10"><c r="AA10"><v>-1e-07</v></c></row>`,
		},
		"xl/worksheets/sheet2.xml": {`<sheetData/>`},
	},
	Ods: {"content.xml": {
		`<table:table table:name="Data"><table:table-column table:number-columns-repeated="27"/>`,
		`<table:table-row><table:table-cell office:value-type="string"><text:p>Region</text:p></table:table-cell><table:table-cell office:value-type="float" office:value="46.5"><text:p>46.5</text:p></table:table-cell></table:table-row>`,
		`<table:table-row><table:table-cell table:number-columns-repeated="3"/><table:table-cell office:value-type="string"><text:p><text:s/>spaced<text:s text:c="2"/>text</text:p><text:p>line</text:p></table:table-cell></table:table-row>`,
		`<table:table-row table:number-rows-repeated="5"><table:table-cell/></table:table-row><table:table-row><table:table-cell table:number-columns-repeated="26"/><table:table-cell office:value-type="float" office:value="-1e-07">`,
		`<table:table table:name="Empty"><table:table-column/><table:table-row><table:table-cell/></table:table-row></table:table>`,
	}},
}

func TestWrittenContent(t *testing.T) {
	t.Parallel()

	for _, f := range files(t) {
		addContent(t, f)
		var b bytes.Buffer
		if err := f.Write(&b); err != nil {
			t.Fatal(err)
		}
		parts, _ := readZip(t, b.Bytes())
		for name, wants := range contentWant[f.Format()] {
			part := string(parts[name])
			if part == "" {
				t.Errorf("%v: no %s", f.Format(), name)
				continue
			}
			for _, want := range wants {
				if !strings.Contains(part, want) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", f.Format(), name, want, part)
				}
			}
		}
	}
}

// TestDefaultSheet checks that a workbook saved without sheets gets one.
func TestDefaultSheet(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		var b bytes.Buffer
		if err := book.Write(&b); err != nil {
			t.Fatal(err)
		}
		parts, _ := readZip(t, b.Bytes())
		all := string(parts["xl/workbook.xml"]) + string(parts["content.xml"])
		if !strings.Contains(all, `name="Sheet1"`) {
			t.Errorf("%v: no default sheet", format)
		}
		if len(book.Sheets()) != 0 {
			t.Errorf("%v: writing added a sheet to the workbook", format)
		}
	}
}
