package kells

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// unit is a length that docx, in twips, and odt, in centimeters to four
// decimals, both write exactly: 0.0635 cm, 36 twips.
const unit = Length(22860)

// readableDocument returns a document of all that the steps D1 to D3 write,
// and the breaks of D6, in lengths both formats write exactly.
func readableDocument(t *testing.T, format Format) *Document {
	t.Helper()

	doc, _ := NewDocument(format)
	quote, err := doc.AddParagraphStyle("Quote Block")
	check(t, err)
	check(t, quote.SetBasedOn("Normal"))
	check(t, quote.SetNextStyle("Normal"))
	quote.SetItalic(true)
	check(t, quote.SetSpacing(10*unit, 20*unit))
	emphasis, err := doc.AddCharacterStyle("Strong Emphasis")
	check(t, err)
	emphasis.SetBold(true)
	emphasis.SetColor(RGB(0xC0, 0, 0))

	doc.AddHeading("Heading", 1)
	p := doc.AddParagraph("plain ")
	r := p.AddText("formatted")
	r.SetFont("Georgia")
	r.SetEastAsianFont("MS Mincho")
	r.SetComplexScriptFont("Arial")
	check(t, r.SetSize(Pt(13)))
	r.SetBold(true)
	r.SetItalic(true)
	r.SetStrikethrough(true)
	r.SetSmallCaps(true)
	check(t, r.SetUnderline(UnderlineDouble))
	r.SetColor(RGB(0x12, 0x34, 0x56))
	r.SetHighlight(RGB(0xFF, 0xFF, 0))
	check(t, r.SetLetterSpacing(2*unit))
	check(t, r.SetLanguage("fr-FR"))
	p.AddText(" ").SetSuperscript(true)
	check(t, p.AddText("styled").SetStyle("Strong Emphasis"))
	p.AddLink(" link", "https://example.com/a?b=c")
	p.AddText(" caps").SetAllCaps(true)
	check(t, p.SetAlignment(AlignJustify))
	p.SetIndentation(20*unit, 10*unit, -5*unit)
	check(t, p.SetLineSpacingMultiple(1.15))
	p.SetKeepWithNext(true)
	p.SetKeepLinesTogether(false)
	p.SetRightToLeft(false)

	q := doc.AddParagraph("  two spaces, a tab\tand a\nline break  ")
	check(t, q.SetStyle("Quote Block"))
	check(t, q.SetLineSpacingExact(30*unit))
	check(t, doc.AddParagraph("at least").SetLineSpacingAtLeast(15*unit))
	check(t, doc.AddParagraph("new page").SetBreakBefore(PageBreak))
	check(t, doc.AddParagraph("new column").SetBreakBefore(ColumnBreak))

	bullets := doc.AddBulletList()
	check(t, bullets.SetPictureBullet(1, testPNG(t, 4, 4)))
	bullets.AddItem("picture bullet", 1)
	bullets.AddItem("second level", 2)
	numbers := doc.AddNumberedList()
	check(t, numbers.SetNumbering(2, NumberLowerRoman, "%1.%2)"))
	numbers.AddItem("one", 1)
	numbers.AddItem("one.i", 2)
	check(t, numbers.AddItem("restarted", 1).SetNumberingRestart(4))
	doc.AddParagraph("after the lists")
	bullets.AddItem("the bullets go on", 1)
	return doc
}

// mergeRuns returns the runs of ps with those of the same formatting,
// style and target that follow each other merged, as odt writes them.
func mergeRuns(blocks []model.Block) {
	model.BlockParagraphs(blocks, func(p *model.Paragraph) {
		var runs []model.Run
		for _, r := range p.Runs {
			if n := len(runs); n > 0 && runs[n-1].Format == r.Format && runs[n-1].Style == r.Style && runs[n-1].Link == r.Link && r.Shape == nil && runs[n-1].Shape == nil {
				runs[n-1].Text += r.Text
				continue
			}
			runs = append(runs, r)
		}
		p.Runs = runs
	})
}

// quantize rounds the lengths of d that odt writes in centimeters, to the
// micrometre, as odt keeps them: to 36 EMU.
func quantize(d *model.Document) {
	q := func(o *model.Opt[int64]) {
		if o.Set {
			o.Value = int64(math.Round(float64(o.Value)/36)) * 36
		}
	}
	para := func(f *model.ParagraphFormat) {
		for _, o := range []*model.Opt[int64]{&f.IndentLeft, &f.IndentRight, &f.FirstLine, &f.SpaceBefore, &f.SpaceAfter} {
			q(o)
		}
		if ls := &f.LineSpacing; ls.Set && ls.Value.Rule != model.LineMultiple {
			h := model.Some(ls.Value.Height)
			q(&h)
			ls.Value.Height = h.Value
		}
	}
	para(&d.DefaultParagraph)
	q(&d.DefaultRun.LetterSpacing)
	for _, s := range d.Styles {
		para(&s.Paragraph)
		q(&s.Run.LetterSpacing)
	}
	for _, l := range d.Lists {
		for i := range l.Levels {
			for _, v := range []*int64{&l.Levels[i].Indent, &l.Levels[i].Hanging} {
				o := model.Some(*v)
				q(&o)
				*v = o.Value
			}
		}
	}
	model.BlockParagraphs(d.Body, func(p *model.Paragraph) {
		para(&p.Format)
		for i := range p.Runs {
			q(&p.Runs[i].Format.LetterSpacing)
		}
	})
}

func TestReadDocumentRoundTrip(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		written := readableDocument(t, format)
		var b bytes.Buffer
		check(t, written.Write(&b))
		read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		if read.Format() != format {
			t.Errorf("%v: read as %v", format, read.Format())
		}
		want, got := *written.model, *read.model
		mergeRuns(want.Body)
		mergeRuns(got.Body)
		if format == Odt {
			quantize(&want)
		}
		for _, c := range []struct {
			name      string
			want, got any
		}{
			{"default run", want.DefaultRun, got.DefaultRun},
			{"default paragraph", want.DefaultParagraph, got.DefaultParagraph},
			{"styles", want.Styles, got.Styles},
			{"lists", want.Lists, got.Lists},
			{"body", want.Body, got.Body},
		} {
			if !reflect.DeepEqual(c.want, c.got) {
				t.Errorf("%v: the %s read differ:\n got %s\nwant %s", format, c.name, dump(c.got), dump(c.want))
			}
		}
		if got.Meta.Title != want.Meta.Title || !got.Meta.Created.Equal(want.Meta.Created) {
			t.Errorf("%v: properties %+v, want %+v", format, got.Meta, want.Meta)
		}
	}
}

// dump returns v as text, paragraphs and styles one a line.
func dump(v any) string {
	var b strings.Builder
	switch v := v.(type) {
	case []model.Block:
		for _, blk := range v {
			if p, ok := blk.(*model.Paragraph); ok {
				b.WriteString("\n  " + strings.ReplaceAll(strings.ReplaceAll(dumpOne(*p), "\n", "\\n"), "\t", "\\t"))
				if p.List != nil {
					b.WriteString(" [list]")
				}
			}
		}
	case []*model.Style:
		for _, s := range v {
			b.WriteString("\n  " + dumpOne(*s))
		}
	case []*model.List:
		for _, l := range v {
			b.WriteString("\n  " + dumpOne(*l))
		}
	default:
		return dumpOne(v)
	}
	return b.String()
}

func dumpOne(v any) string { return strings.ReplaceAll(fmt.Sprintf("%+v", v), "\n", "\\n") }

func TestOpen(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	doc := readableDocument(t, Docx)
	check(t, doc.SetProperties(Properties{Title: "Opened"}))
	path := filepath.Join(dir, "report.odt") // a docx named odt
	var b bytes.Buffer
	check(t, doc.Write(&b))
	check(t, os.WriteFile(path, b.Bytes(), 0o600))

	f, err := Open(path)
	check(t, err)
	d, ok := f.(*Document)
	if !ok || f.Format() != Docx || d.Properties().Title != "Opened" {
		t.Fatalf("Open() = %T %v", f, f.Format())
	}
	if got := d.Paragraphs()[0].Text(); got != "Heading" {
		t.Errorf("first paragraph %q", got)
	}
	d2, err := OpenDocument(path)
	check(t, err)
	if len(d2.Paragraphs()) != len(d.Paragraphs()) {
		t.Error("OpenDocument read other paragraphs than Open")
	}
	// What is read saves again, in either format.
	for _, ext := range []string{"docx", "odt"} {
		check(t, d.Save(filepath.Join(dir, "again."+ext)))
		again, err := OpenDocument(filepath.Join(dir, "again."+ext))
		check(t, err)
		if len(again.Paragraphs()) != len(d.Paragraphs()) || again.Paragraphs()[1].Text() != d.Paragraphs()[1].Text() {
			t.Errorf("%s: saved again, read back other paragraphs", ext)
		}
	}

	pres, _ := NewPresentation(Pptx)
	pres.AddSlide()
	var pb bytes.Buffer
	check(t, pres.Write(&pb))
	check(t, os.WriteFile(filepath.Join(dir, "slides.odp"), pb.Bytes(), 0o600)) // a pptx named odp
	book, _ := NewWorkbook(Xlsx)
	check(t, book.Save(filepath.Join(dir, "book.xlsx")))
	check(t, os.WriteFile(filepath.Join(dir, "text.txt"), []byte("not an office file"), 0o600))
	for name, err := range map[string]error{
		"presentation as a document": func() error { _, err := OpenDocument(filepath.Join(dir, "slides.odp")); return err }(),
		"document as a presentation": func() error { _, err := OpenPresentation(path); return err }(),
		"text file":                  func() error { _, err := Open(filepath.Join(dir, "text.txt")); return err }(),
		"missing file":               func() error { _, err := OpenDocument(filepath.Join(dir, "none.docx")); return err }(),
		"cut short":                  func() error { _, err := ReadDocument(bytes.NewReader(b.Bytes()[:100]), 100); return err }(),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	f, err = Open(filepath.Join(dir, "slides.odp"))
	check(t, err)
	if p, ok := f.(*Presentation); !ok || p.Format() != Pptx || len(p.Slides()) != 1 {
		t.Errorf("Open of a presentation: %T %v", f, f.Format())
	}
	f, err = Open(filepath.Join(dir, "book.xlsx"))
	check(t, err)
	if b, ok := f.(*Workbook); !ok || b.Format() != Xlsx {
		t.Errorf("Open of a workbook: %T %v", f, f.Format())
	}
	if _, err := OpenWorkbook(path); err == nil {
		t.Error("a document opened as a workbook")
	}
}

// objectsDocument returns a document of the tables of D4 and the pictures
// of D5: merged cells, borders, fills, fixed and spread widths; pictures in
// the line, anchored with each wrap, outlined, described and linked.
func objectsDocument(t *testing.T, format Format) *Document {
	t.Helper()

	doc, _ := NewDocument(format)
	doc.AddParagraph("before the tables")
	spread, err := doc.AddTable(3, 3)
	check(t, err)
	check(t, spread.MergeCells(1, 1, 2, 2))
	c, _ := spread.Cell(1, 1)
	c.AddParagraph("merged ").AddText("bold").SetBold(true)
	c.SetFillColor(RGB(0xDD, 0xEB, 0xF7))
	c, _ = spread.Cell(3, 3)
	check(t, c.SetBorder(BorderBottom, BorderDouble, RGB(0xC0, 0, 0)))
	check(t, c.SetBorder(BorderRight, BorderThick, RGB(0, 0, 0xC0)))
	c, _ = spread.Cell(3, 1)
	check(t, c.SetBorder(BorderLeft, BorderDashed, RGB(0, 0x80, 0)))
	c.AddParagraph("two")
	c.AddParagraph("paragraphs")
	fixed, err := doc.AddTable(2, 2) // right after the other
	check(t, err)
	check(t, fixed.SetColumnWidths(Cm(3), Cm(2)))
	check(t, fixed.MergeCells(1, 2, 2, 1))
	c, _ = fixed.Cell(1, 1)
	check(t, c.SetBorder(BorderTop, BorderDotted, RGB(0x80, 0x80, 0x80)))
	c.AddParagraph("").AddLink("link", "https://example.com/cell")

	p := doc.AddParagraph("pictures ")
	inline, err := p.AddPicture(Rect{}, testPNG(t, 20, 10))
	check(t, err)
	inline.SetAltText("inline")
	p.AddText(" between ")
	for i, wrap := range []Wrap{WrapSquare, WrapTopBottom, WrapInFront, WrapBehind} {
		pic, err := p.AddPicture(Rect{X: Cm(1 + float64(i)), Y: Cm(0.5), Width: Cm(2), Height: Cm(1)}, testPNG(t, 4, 2))
		check(t, err)
		check(t, pic.SetWrap(wrap))
		if wrap == WrapSquare {
			check(t, pic.SetOutline(RGB(0x12, 0x34, 0x56), Pt(1.5)))
		}
	}
	_, err = doc.AddParagraph("linked ").AddLinkedPicture(Rect{Width: Cm(2), Height: Cm(1)}, "https://example.com/photo.png")
	check(t, err)
	last, err := doc.AddTable(1, 1) // ends the body
	check(t, err)
	c, _ = last.Cell(1, 1)
	c.AddParagraph("last")
	return doc
}

// TestReadTablesAndPictures checks that the tables and pictures of a
// document read back as they were written: written again, what is read
// writes the same XML.
func TestReadTablesAndPictures(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		part := map[Format]string{Docx: "word/document.xml", Odt: "content.xml"}[format]
		var first bytes.Buffer
		check(t, objectsDocument(t, format).Write(&first))
		read, err := ReadDocument(bytes.NewReader(first.Bytes()), int64(first.Len()))
		check(t, err)
		var again bytes.Buffer
		check(t, read.Write(&again))
		want, _ := readZip(t, first.Bytes())
		got, _ := readZip(t, again.Bytes())
		if !bytes.Equal(want[part], got[part]) {
			t.Errorf("%v: %s written again differs:\n got %s\nwant %s", format, part, got[part], want[part])
		}
		tables := read.Tables()
		if len(tables) != 3 || len(read.Paragraphs()) != 3 {
			t.Fatalf("%v: %d tables, %d paragraphs", format, len(tables), len(read.Paragraphs()))
		}
		c, _ := tables[0].Cell(1, 1)
		if fill, _ := c.FillColor(); fill != RGB(0xDD, 0xEB, 0xF7) || c.Paragraphs()[0].Text() != "merged bold" {
			t.Errorf("%v: merged cell %v %q", format, fill, c.Paragraphs()[0].Text())
		}
		shapes := read.Paragraphs()[1].Shapes()
		if len(shapes) != 5 || shapes[0].AltText() != "inline" || shapes[0].Wrap() != WrapInline || shapes[4].Wrap() != WrapBehind {
			t.Fatalf("%v: %d pictures", format, len(shapes))
		}
		if data, ok := shapes[0].Picture(); !ok || !bytes.Equal(data, testPNG(t, 20, 10)) {
			t.Errorf("%v: the picture read differs", format)
		}
		if color, width, ok := shapes[1].Outline(); !ok || color != RGB(0x12, 0x34, 0x56) || width != Pt(1.5) {
			t.Errorf("%v: outline %v %v %v", format, color, width, ok)
		}
		if link, ok := read.Paragraphs()[2].Shapes()[0].PictureLink(); !ok || link != "https://example.com/photo.png" {
			t.Errorf("%v: link %q", format, link)
		}
	}
}

// TestReadTextBoxInCell checks that the text of a text box in a cell of a
// table, or of a table the cell holds, stays in its box alone, however
// often the document is read and written again.
func TestReadTextBoxInCell(t *testing.T) {
	t.Parallel()

	boxed := func(text, box string) string {
		return `<w:p><w:r><w:t>` + text + `</w:t></w:r><w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
			`<wp:extent cx="1000000" cy="500000"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">` +
			`<wps:wsp xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:cNvSpPr txBox="1"/><wps:spPr/><wps:txbx><w:txbxContent>` +
			`<w:p><w:r><w:t>` + box + `</w:t></w:r></w:p></w:txbxContent></wps:txbx><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	}
	table := func(cell string) string { return `<w:tbl><w:tr><w:tc>` + cell + `</w:tc></w:tr></w:tbl>` }
	src := minimalDocx(t, table(boxed("outer", "in the first box")+table(boxed("inner", "in the second box"))), "", "")
	for _, format := range []Format{Docx, Odt} {
		doc, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
		check(t, err)
		doc.format = format
		for trip := range 3 {
			c, err := doc.Tables()[0].Cell(1, 1)
			check(t, err)
			ps := c.Paragraphs()
			if len(ps) != 2 || ps[0].Text() != "outer" || ps[1].Text() != "inner" {
				t.Fatalf("%v, trip %d: cell of %q", format, trip, c.Text())
			}
			for i, want := range []string{"in the first box", "in the second box"} {
				if shapes := ps[i].Shapes(); len(shapes) != 1 || len(shapes[0].Paragraphs()) != 1 || shapes[0].Paragraphs()[0].Text() != want {
					t.Errorf("%v, trip %d: paragraph %d holds %d shapes, want the box %q", format, trip, i, len(shapes), want)
				}
			}
			doc = reread(t, doc)
		}
	}
}

// TestReadLongTable checks that a table reads whole whatever its rows, a
// merged range going down them, and that a row repeated many times, which
// the file holds once, adds a bounded number of them.
func TestReadLongTable(t *testing.T) {
	t.Parallel()

	const rows = 1500
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		table, err := doc.AddTable(rows, 2)
		check(t, err)
		check(t, table.MergeCells(2, 1, rows-1, 1))
		c, _ := table.Cell(rows, 2)
		c.AddParagraph("last")
		read := reread(t, doc).Tables()[0]
		if read.Rows() != rows {
			t.Fatalf("%v: %d rows, want %d", format, read.Rows(), rows)
		}
		if c, _ := read.Cell(rows, 2); c.Text() != "last" {
			t.Errorf("%v: the last cell holds %q", format, c.Text())
		}
		if got, want := read.model.Merges, table.model.Merges; !slices.Equal(got, want) {
			t.Errorf("%v: merged ranges %v, want %v", format, got, want)
		}
	}

	doc, _ := NewDocument(Odt)
	table, err := doc.AddTable(2, 1)
	check(t, err)
	c, _ := table.Cell(2, 1)
	c.AddParagraph("after the repeated row")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "content.xml", "<table:table-row>", `<table:table-row table:number-rows-repeated="1000000">`)
	src := rebuild(t, parts, names)
	doc, err = ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	read := doc.Tables()[0]
	if n := read.Rows(); n < 3 || n > 2000 {
		t.Errorf("a repeated row gives a table of %d rows", n)
	}
	if c, _ := read.Cell(read.Rows(), 1); c.Text() != "after the repeated row" {
		t.Errorf("the last row holds %q", c.Text())
	}
}

// readablePage returns a document of all D6 writes, as pageDocument, in
// lengths both formats write exactly.
func readablePage(t *testing.T, format Format) *Document {
	t.Helper()

	doc, _ := NewDocument(format)
	check(t, doc.SetPageSize(Inch(11), Inch(8.5)))
	check(t, doc.SetPageMargins(50*unit, 40*unit, 45*unit, 40*unit))
	check(t, doc.SetHeaderDistance(20*unit))
	check(t, doc.SetFooterDistance(25*unit))
	check(t, doc.SetColumns(2, 20*unit))
	check(t, doc.SetWatermark("CONFIDENTIAL"))
	h, _ := doc.AddHeader(AllPages)
	h.AddParagraph("all")
	f, _ := doc.AddFooter(AllPages)
	p := f.AddParagraph("page ")
	p.AddPageNumber().SetBold(true)
	p.AddText(" of ")
	p.AddPageCount()
	first, _ := doc.AddHeader(FirstPage)
	_, err := first.AddTable(1, 1)
	check(t, err)
	even, _ := doc.AddFooter(EvenPages)
	even.AddParagraph("even")
	check(t, doc.AddParagraph("column").SetBreakBefore(ColumnBreak))
	check(t, doc.AddParagraph("page").SetBreakBefore(PageBreak))
	return doc
}

// TestReadPage checks that the page setup, headers, footers, fields and
// watermark of a document read back as they were written: written again,
// what is read writes the same parts.
func TestReadPage(t *testing.T) {
	t.Parallel()

	parts := map[Format][]string{
		Docx: {"word/document.xml", "word/header1.xml", "word/header2.xml", "word/header3.xml", "word/footer1.xml", "word/footer2.xml", "word/settings.xml"},
		Odt:  {"content.xml", "styles.xml"},
	}
	for format, names := range parts {
		written := readablePage(t, format)
		var first bytes.Buffer
		check(t, written.Write(&first))
		read, err := ReadDocument(bytes.NewReader(first.Bytes()), int64(first.Len()))
		check(t, err)
		var again bytes.Buffer
		check(t, read.Write(&again))
		want, _ := readZip(t, first.Bytes())
		got, _ := readZip(t, again.Bytes())
		for _, n := range names {
			if len(want[n]) == 0 {
				t.Errorf("%v: no %s written", format, n)
			}
			if !bytes.Equal(want[n], got[n]) {
				t.Errorf("%v: %s written again differs:\n got %s\nwant %s", format, n, got[n], want[n])
			}
		}
		if pw, pg := written.model.Page.Resolved(), read.model.Page.Resolved(); pw != pg {
			t.Errorf("%v: page %+v, want %+v", format, pg, pw)
		}
		if w, ok := read.Watermark(); !ok || w != "CONFIDENTIAL" {
			t.Errorf("%v: watermark %q", format, w)
		}
		f, ok := read.Footer(AllPages)
		if !ok || len(f.Paragraphs()) != 1 {
			t.Fatalf("%v: no footer of all pages", format)
		}
		runs := f.Paragraphs()[0].Runs()
		if len(runs) != 4 || runs[1].Field() != PageNumberField || runs[3].Field() != PageCountField || runs[2].Text() != " of " {
			t.Errorf("%v: footer runs %d", format, len(runs))
		}
		if bold, _ := runs[1].Bold(); !bold {
			t.Errorf("%v: the page number lost its formatting", format)
		}
		if _, ok := read.Header(FirstPage); !ok {
			t.Errorf("%v: no header of the first page", format)
		}
		if h, _ := read.Header(AllPages); h == nil || h.Paragraphs()[0].Text() != "all" {
			t.Errorf("%v: header of all pages", format)
		}
		if b, _ := read.Paragraphs()[0].BreakBefore(); b != ColumnBreak {
			t.Errorf("%v: break %v", format, b)
		}
	}
}

const testTheme = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="T"><a:themeElements><a:clrScheme name="C"/>` +
	`<a:fontScheme name="F"><a:majorFont><a:latin typeface="Aptos Display"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>` +
	`<a:minorFont><a:latin typeface="Aptos"/><a:ea typeface=""/><a:cs typeface="Arial"/></a:minorFont></a:fontScheme></a:themeElements></a:theme>`

// TestReadThemeFonts checks that the fonts runs and styles take from the
// theme, as Word names them, read as those of the theme.
func TestReadThemeFonts(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	doc.AddParagraph("text")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "word/_rels/document.xml.rels", "</Relationships>",
		`<Relationship Id="rT" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/></Relationships>`)
	edit(t, parts, "[Content_Types].xml", "</Types>",
		`<Override PartName="/word/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/></Types>`)
	edit(t, parts, "word/styles.xml", `<w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Calibri" w:cs="Calibri"/>`,
		`<w:rFonts w:ascii="Calibri" w:asciiTheme="minorHAnsi" w:hAnsiTheme="minorHAnsi" w:cstheme="minorBidi"/>`)
	edit(t, parts, "word/document.xml", "<w:t", `<w:rPr><w:rFonts w:asciiTheme="majorHAnsi" w:eastAsiaTheme="minorEastAsia" w:cs="Gautami"/></w:rPr><w:t`)
	src := rebuild(t, parts, names, "word/theme/theme1.xml", testTheme)
	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	run := read.model.Body[0].(*model.Paragraph).Runs[0].Format
	if run.Font != "Aptos Display" || run.EastAsianFont != "" || run.ComplexFont != "Gautami" {
		t.Errorf("run fonts %q, %q, %q", run.Font, run.EastAsianFont, run.ComplexFont)
	}
	if def := read.model.DefaultRun; def.Font != "Aptos" || def.ComplexFont != "Arial" || def.EastAsianFont != "" {
		t.Errorf("default fonts %q, %q, %q", def.Font, def.EastAsianFont, def.ComplexFont)
	}
}

// TestReadRunBreaks checks that the page and column breaks of runs, which
// Word writes in the text, read as paragraphs that start on a new page or
// column, and positional tabs as tabs.
func TestReadRunBreaks(t *testing.T) {
	t.Parallel()

	const (
		page   = `<w:r><w:br w:type="page"/></w:r>`
		column = `<w:r><w:br w:type="column"/></w:r>`
	)
	run := func(text string) string { return `<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r>` }
	p := func(runs ...string) string { return `<w:p>` + strings.Join(runs, "") + `</w:p>` }
	body := p(run("end of page 1"), page) + p(run("page 2")) +
		p(`<w:pPr><w:jc w:val="center"/></w:pPr>`, run("a"), column, run("b"), `<w:r><w:br w:type="page"/><w:t>c</w:t></w:r>`) +
		p(page, run("x")) +
		p(page) +
		p(run("before table"), page) +
		`<w:tbl><w:tr><w:tc>` + p(run("cell"), page) + `</w:tc></w:tr></w:tbl>` +
		p(run("left"), `<w:r><w:ptab w:relativeTo="margin" w:alignment="center" w:leader="none"/><w:t>center</w:t></w:r>`) +
		p(run("last"), page)
	src := buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="r" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`+body+`</w:body></w:document>`)
	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	type want struct {
		text     string
		brk      Break
		centered bool
	}
	wants := []want{{"end of page 1", NoBreak, false}, {"page 2", PageBreak, false}, {"a", NoBreak, true}, {"b", ColumnBreak, true},
		{"c", PageBreak, true}, {"x", PageBreak, false}, {"", PageBreak, false}, {"before table", NoBreak, false}, {"", PageBreak, false},
		{"left\tcenter", NoBreak, false}, {"last", NoBreak, false}, {"", PageBreak, false}}
	ps := read.Paragraphs()
	if len(ps) != len(wants) {
		t.Fatalf("%d paragraphs, want %d: %q", len(ps), len(wants), blockTexts(read.Blocks()))
	}
	for i, w := range wants {
		b, _ := ps[i].BreakBefore()
		a, _ := ps[i].Alignment()
		if ps[i].Text() != w.text || b != w.brk || (a == AlignCenter) != w.centered {
			t.Errorf("paragraph %d: %q, %v, %v; want %q, %v, centered %v", i, ps[i].Text(), b, a, w.text, w.brk, w.centered)
		}
	}
	cell, _ := read.Tables()[0].Cell(1, 1)
	if cps := cell.Paragraphs(); len(cps) != 2 || cps[0].Text() != "cell" {
		t.Errorf("cell paragraphs %q", cell.Text())
	} else if b, _ := cps[1].BreakBefore(); b != PageBreak {
		t.Errorf("cell break %v", b)
	}
}

// TestReadShadedText checks that the shading of text reads as its highlight
// when it has none, a pattern as the color it looks from afar.
func TestReadShadedText(t *testing.T) {
	t.Parallel()

	body := `<w:p>`
	wants := []struct {
		rPr  string
		want string // "" for none
	}{
		{`<w:shd w:val="clear" w:color="auto" w:fill="123456"/>`, "123456"},
		{`<w:shd w:val="clear" w:color="auto" w:fill="auto"/>`, ""},
		{`<w:shd w:val="nil"/>`, ""},
		{`<w:shd w:val="pct25" w:color="auto" w:fill="auto"/>`, "BFBFBF"},
		{`<w:shd w:val="pct20" w:color="FF0000" w:fill="0000FF"/>`, "3300CC"},
		{`<w:shd w:val="diagStripe" w:color="000000" w:fill="FFFFFF"/>`, "808080"},
		{`<w:highlight w:val="yellow"/><w:shd w:val="solid" w:color="FF0000"/>`, "FFFF00"},
		{`<w:shd w:val="solid" w:color="FF0000"/><w:highlight w:val="yellow"/>`, "FFFF00"},
	}
	for _, w := range wants {
		body += `<w:r><w:rPr>` + w.rPr + `</w:rPr><w:t>x</w:t></w:r><w:r><w:t>-</w:t></w:r>`
	}
	src := minimalDocx(t, body+`</w:p>`, "", "")
	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	runs := read.Paragraphs()[0].Runs()
	if len(runs) != 2*len(wants) {
		t.Fatalf("%d runs, want %d", len(runs), 2*len(wants))
	}
	for i, w := range wants {
		got := ""
		if c, ok := runs[2*i].Highlight(); ok {
			got = c.Hex()
		}
		if got != w.want {
			t.Errorf("%s: %q, want %q", w.rPr, got, w.want)
		}
	}
}

// minimalDocx returns a docx file of body, the styles and the numbering
// given, each left out when empty.
func minimalDocx(t *testing.T, body, styles, numbering string) []byte {
	t.Helper()

	const (
		ns  = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
		rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
		ct  = "application/vnd.openxmlformats-officedocument.wordprocessingml."
	)
	types := `<Override PartName="/word/document.xml" ContentType="` + ct + `document.main+xml"/>`
	rels := ""
	files := []string{"word/document.xml", `<w:document ` + ns + `><w:body>` + body + `</w:body></w:document>`}
	if styles != "" {
		types += `<Override PartName="/word/styles.xml" ContentType="` + ct + `styles+xml"/>`
		rels += `<Relationship Id="s" Type="` + rel + `styles" Target="styles.xml"/>`
		files = append(files, "word/styles.xml", `<w:styles `+ns+`>`+styles+`</w:styles>`)
	}
	if numbering != "" {
		types += `<Override PartName="/word/numbering.xml" ContentType="` + ct + `numbering+xml"/>`
		rels += `<Relationship Id="n" Type="` + rel + `numbering" Target="numbering.xml"/>`
		files = append(files, "word/numbering.xml", `<w:numbering `+ns+`>`+numbering+`</w:numbering>`)
	}
	return buildZip(t, append([]string{
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` + types + `</Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="r" Type="` + rel + `officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/_rels/document.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels + `</Relationships>`,
	}, files...)...)
}

// TestReadStyleListsAndControls checks that paragraphs numbered by their
// style read as items of its list, and that the rows and cells content
// controls hold read.
func TestReadStyleListsAndControls(t *testing.T) {
	t.Parallel()

	styles := `<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Numbered"><w:name w:val="Numbered"/><w:basedOn w:val="Normal"/><w:pPr><w:numPr><w:numId w:val="1"/></w:numPr></w:pPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Child"><w:name w:val="Child"/><w:basedOn w:val="Numbered"/></w:style>`
	numbering := `<w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:lvlText w:val="%1."/></w:lvl>` + // decimal, for no w:numFmt
		`<w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="lowerLetter"/><w:lvlText w:val="%2."/></w:lvl></w:abstractNum>` +
		`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`
	p := func(pPr, text string) string {
		return `<w:p><w:pPr>` + pPr + `</w:pPr><w:r><w:t>` + text + `</w:t></w:r></w:p>`
	}
	cell := func(text string) string { return `<w:tc>` + p("", text) + `</w:tc>` }
	control := func(inner string) string {
		return `<w:sdt><w:sdtPr><w:id w:val="1"/></w:sdtPr><w:sdtContent>` + inner + `</w:sdtContent></w:sdt>`
	}
	body := p(`<w:pStyle w:val="Numbered"/>`, "one") +
		p(`<w:pStyle w:val="Child"/><w:numPr><w:ilvl w:val="1"/></w:numPr>`, "one a") +
		p(`<w:pStyle w:val="Child"/>`, "two") +
		p(`<w:pStyle w:val="Numbered"/><w:numPr><w:numId w:val="0"/></w:numPr>`, "none") +
		`<w:tbl><w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="2000"/></w:tblGrid>` +
		control(`<w:tr>`+cell("a")+control(cell("b"))+`</w:tr>`) + control(control(`<w:tr>`+cell("c")+cell("d")+`</w:tr>`)) + `</w:tbl>`
	src := minimalDocx(t, body, styles, numbering)
	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	ps := read.Paragraphs()
	for i, want := range []int{1, 2, 1, 0} {
		_, level, ok := ps[i].List()
		if !ok {
			level = 0
		}
		if level != want {
			t.Errorf("%q: level %d, want %d", ps[i].Text(), level, want)
		}
	}
	l, _, _ := ps[0].List()
	for level, want := range []NumberStyle{NumberDecimal, NumberLowerLetter} {
		if style, _, ok := l.Numbering(level + 1); !ok || style != want {
			t.Errorf("level %d numbered as %v, %v; want %v", level+1, style, ok, want)
		}
	}
	if got := blockTexts(read.Blocks()); len(got) != 5 || got[4] != "[a|b|c|d]" {
		t.Errorf("blocks %q", got)
	}
}
