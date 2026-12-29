package kells

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/cfb"
)

// propertySet returns a property set in Windows-1252, whose properties
// are strings and dates, by identifier. The names of custom properties, a
// dictionary, are given at 0.
func propertySet(props map[uint32]any) []byte {
	le := binary.LittleEndian
	var ids, body []byte
	head := 8 + 8*(len(props)+1)
	add := func(id uint32, value []byte) {
		ids = le.AppendUint32(le.AppendUint32(ids, id), uint32(head+len(body)))
		body = append(body, value...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	add(1, []byte{0x02, 0, 0, 0, 0xE4, 0x04}) // VT_I2: the code page, 1252
	for id := range uint32(32) {
		switch v := props[id].(type) {
		case string:
			add(id, append(le.AppendUint32([]byte{0x1E, 0, 0, 0}, uint32(len(v)+1)), v+"\x00"...))
		case time.Time:
			add(id, le.AppendUint64([]byte{0x40, 0, 0, 0}, uint64(v.UnixNano()/100+116444736000000000)))
		case []string: // a dictionary: the names of properties 2, 3…
			d := le.AppendUint32(nil, uint32(len(v)))
			for i, name := range v {
				d = le.AppendUint32(le.AppendUint32(d, uint32(2+i)), uint32(len(name)+1))
				d = append(d, name+"\x00"...)
			}
			add(id, d)
		}
	}
	set := le.AppendUint32(le.AppendUint32(nil, uint32(head+len(body))), uint32(len(props)+1))
	return append(append(set, ids...), body...)
}

// propertyStream returns a stream of the property sets, each after its
// FMTID.
func propertyStream(sets ...any) []byte {
	le := binary.LittleEndian
	n := len(sets) / 2
	b := []byte{0xFE, 0xFF, 0, 0, 0x06, 0, 0x02, 0}
	b = append(b, make([]byte, 16)...)
	b = le.AppendUint32(b, uint32(n))
	var body []byte
	for i := 0; i < len(sets); i += 2 {
		b = append(b, sets[i].(string)...)
		b = le.AppendUint32(b, uint32(28+20*n+len(body)))
		body = append(body, sets[i+1].([]byte)...)
	}
	return append(b, body...)
}

// The FMTIDs of the property sets, as stored.
const (
	fmtidSummary    = "\xE0\x85\x9F\xF2\xF9\x4F\x68\x10\xAB\x91\x08\x00\x2B\x27\xB3\xD9"
	fmtidDocSummary = "\x02\xD5\xCD\xD5\x9C\x2E\x1B\x10\x93\x97\x08\x00\x2B\x2C\xF9\xAE"
	fmtidUser       = "\x05\xD5\xCD\xD5\x9C\x2E\x1B\x10\x93\x97\x08\x00\x2B\x2C\xF9\xAE"
)

// legacyFile returns a compound file that holds the stream of content,
// and property sets.
func legacyFile(t testing.TB, content string) []byte {
	t.Helper()
	root := cfb.NewRoot()
	check(t, root.AddStream(content, make([]byte, 64)))
	check(t, root.AddStream("\x05SummaryInformation", propertyStream(fmtidSummary, propertySet(map[uint32]any{
		2: "Q3 report", 4: "Boris", 5: "sales; 2026", 8: "Claire", 9: "7",
		12: fullProperties.Created, 13: fullProperties.Modified, 18: "Microsoft Office Word",
	}))))
	check(t, root.AddStream("\x05DocumentSummaryInformation", propertyStream(
		fmtidDocSummary, propertySet(map[uint32]any{2: "Finance", 15: "ACME"}),
		fmtidUser, propertySet(map[uint32]any{0: []string{"Client"}, 2: "ACME & Co"}),
	)))
	var b bytes.Buffer
	_, err := root.WriteTo(&b)
	check(t, err)
	return b.Bytes()
}

func TestMetadataLegacy(t *testing.T) {
	t.Parallel()

	want := Properties{
		Title:          "Q3 report",
		Author:         "Boris",
		Keywords:       []string{"sales", "2026"},
		Category:       "Finance",
		Company:        "ACME",
		Created:        fullProperties.Created,
		Modified:       fullProperties.Modified,
		LastModifiedBy: "Claire",
		Revision:       7,
		Application:    "Microsoft Office Word",
	}
	dir := t.TempDir()
	for _, tt := range []struct {
		content string
		want    Format
	}{
		{"WordDocument", Doc},
		{"PowerPoint Document", Ppt},
		{"Workbook", Xls},
		{"Book", Xls}, // Excel 5 and 95
	} {
		// Named as another format: the format comes from the content.
		path := filepath.Join(dir, strings.ReplaceAll(tt.content, " ", "")+".docx")
		check(t, os.WriteFile(path, legacyFile(t, tt.content), 0o644))
		md, err := Metadata(path)
		if err != nil {
			t.Errorf("%s: %v", tt.content, err)
			continue
		}
		if md.Format != tt.want || !reflect.DeepEqual(md.Properties, want) {
			t.Errorf("%s: %v, %+v\nwant %v, %+v", tt.content, md.Format, md.Properties, tt.want, want)
		}
		if c := md.CustomProperties; len(c) != 1 || c[0] != (CustomProperty{"Client", "ACME & Co"}) {
			t.Errorf("%s: custom properties %+v", tt.content, c)
		}
	}
}

// TestLegacyNotRead checks the compound files kells does not read: a
// legacy binary file whose stream is damaged, and a compound file of
// another program.
func TestLegacyNotRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "book.xls")
	check(t, os.WriteFile(path, legacyFile(t, "Workbook"), 0o644))
	if _, err := Open(path); !errors.Is(err, ErrCorrupt) {
		t.Errorf("Open of a damaged xls file: %v, want ErrCorrupt", err)
	}
	if _, err := OpenWorkbook(path); !errors.Is(err, ErrCorrupt) {
		t.Errorf("OpenWorkbook of a damaged xls file: %v, want ErrCorrupt", err)
	}

	// A compound file of another program.
	root := cfb.NewRoot()
	check(t, root.AddStream("Contents", []byte("drawing")))
	var b bytes.Buffer
	_, err := root.WriteTo(&b)
	check(t, err)
	other := filepath.Join(dir, "drawing.doc")
	check(t, os.WriteFile(other, b.Bytes(), 0o644))
	if _, err := Metadata(other); !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "not an office file") {
		t.Errorf("Metadata of another compound file: %v", err)
	}
	if _, err := Open(other); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Open of another compound file: %v", err)
	}
}

// TestOpenXls checks a .xls file read: by each function that reads
// workbooks, kept read-only, and saved as xlsx with what it holds.
func TestOpenXls(t *testing.T) {
	t.Parallel()

	const path = "internal/xls/testdata/values.xls"
	b, err := os.ReadFile(path)
	check(t, err)
	f, err := Open(path)
	check(t, err)
	book, ok := f.(*Workbook)
	if !ok || book.Format() != Xls {
		t.Fatalf("Open gave a %T of format %v", f, f.Format())
	}
	if _, err := OpenWorkbook(path); err != nil {
		t.Errorf("OpenWorkbook: %v", err)
	}
	if _, err := ReadWorkbook(bytes.NewReader(b), int64(len(b))); err != nil {
		t.Errorf("ReadWorkbook: %v", err)
	}
	if _, err := OpenPresentation(path); err == nil {
		t.Errorf("OpenPresentation read a workbook")
	}
	if enc, err := IsEncrypted(path); enc || err != nil {
		t.Errorf("IsEncrypted = %v, %v", enc, err)
	}
	texts := func(wb *Workbook) []string {
		out := make([]string, 0, 6*len(wb.Sheets()))
		for _, sh := range wb.Sheets() {
			for _, ref := range []string{"A1", "B1", "E1", "B2", "C2", "B3"} {
				text, _ := sh.CellText(ref)
				out = append(out, text)
			}
		}
		return out
	}
	want := texts(book)
	if len(want) != 18 || want[0] != "Café" || want[5] != "日本語" {
		t.Fatalf("texts %q", want)
	}

	// kells does not write .xls files, but saves what it read in the
	// formats it writes.
	dir := t.TempDir()
	if err := book.Save(filepath.Join(dir, "same.xls")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("saved as xls: %v", err)
	}
	xlsx := filepath.Join(dir, "values.xlsx")
	check(t, book.Save(xlsx))
	again, err := OpenWorkbook(xlsx)
	check(t, err)
	if got := texts(again); !reflect.DeepEqual(got, want) {
		t.Errorf("saved as xlsx\n%q\nwant\n%q", got, want)
	}
	if p := again.Properties(); p.Title != "Values of kells" {
		t.Errorf("saved as xlsx of properties %+v", p)
	}
	if sh, ok := again.Sheet("Hidden"); !ok || !sh.Hidden() {
		t.Errorf("the hidden sheet saved as xlsx: %v", ok)
	}
}

// TestOpenXlsFormats checks a .xls file of formats saved as xlsx: its
// fonts, fills, alignments and number formats are read back.
func TestOpenXlsFormats(t *testing.T) {
	t.Parallel()

	book, err := OpenWorkbook("internal/xls/testdata/formats.xls")
	check(t, err)
	xlsx := filepath.Join(t.TempDir(), "formats.xlsx")
	check(t, book.Save(xlsx))
	again, err := OpenWorkbook(xlsx)
	check(t, err)
	sh := again.Sheets()[0]
	at := func(ref string) *Range {
		r, err := sh.Range(ref)
		check(t, err)
		return r
	}
	if on, _ := at("A1").Bold(); !on {
		t.Error("A1 is not bold")
	}
	if c, ok := at("A6").FontColor(); !ok || c != RGB(0xFF, 0, 0) {
		t.Errorf("A6 of the color %v, %v", c, ok)
	}
	if c, ok := at("B1").FillColor(); !ok || c != RGB(0xFF, 0xFF, 0) {
		t.Errorf("B1 filled with %v, %v", c, ok)
	}
	if a, ok := at("B3").Alignment(); !ok || a != AlignCenter {
		t.Errorf("B3 aligned %v, %v", a, ok)
	}
	if f := at("C1").NumberFormat(); f != "[$-409]0.00%" {
		t.Errorf("C1 of the number format %q", f)
	}
	if c, ok := at("D1").FillColor(); !ok || c != RGB(0, 0xFF, 0) {
		t.Errorf("the blank D1 filled with %v, %v", c, ok)
	}
}

// TestOpenXlsLayout checks a .xls file of layout and formulas saved as
// xlsx: its widths, heights, hidden rows and columns, merged cells, tab,
// hyperlink, formulas, shared and array formulas, and names are read back.
func TestOpenXlsLayout(t *testing.T) {
	t.Parallel()

	book, err := OpenWorkbook("internal/xls/testdata/layout.xls")
	check(t, err)
	xlsx := filepath.Join(t.TempDir(), "layout.xlsx")
	check(t, book.Save(xlsx))
	again, err := OpenWorkbook(xlsx)
	check(t, err)
	lay, ok1 := again.Sheet("Layout")
	my, ok2 := again.Sheet("My Sheet")
	if !ok1 || !ok2 {
		t.Fatalf("sheets %v %v", ok1, ok2)
	}
	if got := lay.MergedCells(); !reflect.DeepEqual(got, []string{"A5:C6"}) {
		t.Errorf("merged cells %q", got)
	}
	was, _ := book.Sheet("Layout")
	wantW, _ := was.ColumnWidth("B")
	if w, ok := lay.ColumnWidth("B"); !ok || w != wantW || w < Cm(4) || w > Cm(5) {
		t.Errorf("width of B %v, %v, want %v", w, ok, wantW)
	}
	if h, ok := lay.RowHeight(2); !ok || h != Pt(28.35) {
		t.Errorf("height of row 2 %v, %v", h, ok)
	}
	if !lay.ColumnHidden("C") || !lay.RowHidden(3) {
		t.Errorf("hidden column C %v, row 3 %v", lay.ColumnHidden("C"), lay.RowHidden(3))
	}
	if c, ok := lay.TabColor(); !ok || c != RGB(0xFF, 0, 0) {
		t.Errorf("tab %v, %v", c, ok)
	}
	if c, err := lay.Cell("A10"); err != nil || c.Text != "kells" || c.Link != "https://example.com/kells" {
		t.Errorf("hyperlink %+v, %v", c, err)
	}
	for ref, want := range map[string]string{"B2": "A2*10", "D1": "Layout!B1*2", "D3": "Total*2"} {
		if f, ok := my.CellFormula(ref); !ok || f != want {
			t.Errorf("formula of %s %q, %v, want %q", ref, f, ok, want)
		}
	}
	if rng, f, ok := my.ArrayFormula("C1"); !ok || rng != "C1:C2" || f != "A1:A2*2" {
		t.Errorf("array formula %q %q %v", rng, f, ok)
	}
	names := make([]string, 0, len(again.model.Names))
	for _, n := range again.model.Names {
		scope := ""
		if n.Sheet != nil {
			scope = n.Sheet.Name + "/"
		}
		names = append(names, scope+n.Name+"="+n.Formula)
	}
	if want := []string{"Total='My Sheet'!$A$3", "Layout/Local=Layout!$A$1"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names %q", names)
	}
}

// TestOpenXlsPassword checks .xls files encrypted with RC4: with a
// password, saved again with it as xlsx; with the default password of
// Excel, which opens and is saved without one.
func TestOpenXlsPassword(t *testing.T) {
	t.Parallel()

	const path, def = "internal/xls/testdata/password.xls", "internal/xls/testdata/default.xls"
	for _, p := range []string{path, def} {
		if enc, err := IsEncrypted(p); !enc || err != nil {
			t.Errorf("IsEncrypted(%s) = %v, %v", p, enc, err)
		}
	}
	if _, err := OpenWorkbook(path); !errors.Is(err, ErrPassword) {
		t.Errorf("opened without its password: %v", err)
	}
	if _, err := Open(path, WithPassword("other")); !errors.Is(err, ErrPassword) {
		t.Errorf("opened with another password: %v", err)
	}
	book, err := OpenWorkbook(path, WithPassword("kells"))
	check(t, err)
	sh := book.Sheets()[0]
	if text, _ := sh.CellText("A1"); text != "Café" {
		t.Errorf("A1 %q", text)
	}
	if md, err := Metadata(path, WithPassword("kells")); err != nil || md.Format != Xls || md.Properties.Title != "Values of kells" {
		t.Errorf("metadata %+v, %v", md, err)
	}
	dir := t.TempDir()
	xlsx := filepath.Join(dir, "password.xlsx")
	check(t, book.Save(xlsx))
	if enc, err := IsEncrypted(xlsx); !enc || err != nil {
		t.Errorf("saved as xlsx: encrypted %v, %v", enc, err)
	}
	if _, err := OpenWorkbook(xlsx, WithPassword("kells")); err != nil {
		t.Errorf("saved as xlsx, read with its password: %v", err)
	}

	plainBook, err := OpenWorkbook(def)
	check(t, err)
	plain := filepath.Join(dir, "default.xlsx")
	check(t, plainBook.Save(plain))
	if enc, err := IsEncrypted(plain); enc || err != nil {
		t.Errorf("of the default password, saved as xlsx: encrypted %v, %v", enc, err)
	}
}

// TestOpenDoc checks a .doc file read: by each function that reads
// documents, kept read-only, and saved as docx with what it holds.
func TestOpenDoc(t *testing.T) {
	t.Parallel()

	const path = "internal/doc/testdata/text.doc"
	b, err := os.ReadFile(path)
	check(t, err)
	f, err := Open(path)
	check(t, err)
	d, ok := f.(*Document)
	if !ok || d.Format() != Doc {
		t.Fatalf("Open gave a %T of format %v", f, f.Format())
	}
	if _, err := OpenDocument(path); err != nil {
		t.Errorf("OpenDocument: %v", err)
	}
	if _, err := ReadDocument(bytes.NewReader(b), int64(len(b))); err != nil {
		t.Errorf("ReadDocument: %v", err)
	}
	if _, err := OpenWorkbook(path); err == nil {
		t.Errorf("OpenWorkbook read a document")
	}
	if ps := d.Paragraphs(); len(ps) != 14 || ps[0].Text() != "Café au lait" {
		t.Errorf("%d paragraphs, the first %q", len(ps), ps[0].Text())
	}

	// kells does not write .doc files, but saves what it read in the
	// formats it writes.
	dir := t.TempDir()
	if err := d.Save(filepath.Join(dir, "same.doc")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("saved as doc: %v", err)
	}
	if err := d.Write(&bytes.Buffer{}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("written as doc: %v", err)
	}
	docx := filepath.Join(dir, "text.docx")
	check(t, d.Save(docx))
	again, err := OpenDocument(docx)
	check(t, err)
	texts, want := make([]string, 0, len(again.Paragraphs())), make([]string, 0, len(d.Paragraphs()))
	for _, p := range again.Paragraphs() {
		texts = append(texts, p.Text())
	}
	for _, p := range d.Paragraphs() {
		want = append(want, p.Text())
	}
	if !reflect.DeepEqual(texts, want) {
		t.Errorf("saved as docx\n%q\nwant\n%q", texts, want)
	}
	if p := again.Properties(); p.Title != "Text of kells" {
		t.Errorf("saved as docx of properties %+v", p)
	}
}

// TestOpenPpt checks a .ppt file read: by each function that reads
// presentations, kept read-only, and saved as pptx with what it holds.
func TestOpenPpt(t *testing.T) {
	t.Parallel()

	const path = "internal/ppt/testdata/text.ppt"
	b, err := os.ReadFile(path)
	check(t, err)
	f, err := Open(path)
	check(t, err)
	pres, ok := f.(*Presentation)
	if !ok || pres.Format() != Ppt {
		t.Fatalf("Open gave a %T of format %v", f, f.Format())
	}
	if _, err := OpenPresentation(path); err != nil {
		t.Errorf("OpenPresentation: %v", err)
	}
	if _, err := ReadPresentation(bytes.NewReader(b), int64(len(b))); err != nil {
		t.Errorf("ReadPresentation: %v", err)
	}
	if _, err := OpenDocument(path); err == nil {
		t.Errorf("OpenDocument read a presentation")
	}
	texts := func(pres *Presentation) []string {
		var out []string
		for _, s := range pres.Slides() {
			for _, sh := range s.Shapes() {
				out = append(out, sh.Text())
			}
		}
		return out
	}
	want := texts(pres)
	if len(pres.Slides()) != 2 || len(want) != 8 || want[1] != "Box" {
		t.Fatalf("%d slides, texts %q", len(pres.Slides()), want)
	}

	// kells does not write .ppt files, but saves what it read in the
	// formats it writes.
	dir := t.TempDir()
	if err := pres.Save(filepath.Join(dir, "same.ppt")); !errors.Is(err, ErrUnsupported) {
		t.Errorf("saved as ppt: %v", err)
	}
	pptx := filepath.Join(dir, "text.pptx")
	check(t, pres.Save(pptx))
	again, err := OpenPresentation(pptx)
	check(t, err)
	if got := texts(again); !reflect.DeepEqual(got, want) {
		t.Errorf("saved as pptx\n%q\nwant\n%q", got, want)
	}
	if w, h := again.SlideSize(); w != 10080625 || h != 5670550 { // 28 by 15.75 cm, in master units
		t.Errorf("saved as pptx of slides %v × %v", w, h)
	}
	if p := again.Properties(); p.Title != "Slides of kells" {
		t.Errorf("saved as pptx of properties %+v", p)
	}
}

// TestOpenPptTables checks a .ppt file of a table and pictures saved as
// pptx: the table keeps its cells and merges, the pictures their bytes.
func TestOpenPptTables(t *testing.T) {
	t.Parallel()

	pres, err := OpenPresentation("internal/ppt/testdata/tables.ppt")
	check(t, err)
	pptx := filepath.Join(t.TempDir(), "tables.pptx")
	check(t, pres.Save(pptx))
	again, err := OpenPresentation(pptx)
	check(t, err)
	shapes := again.Slides()[0].Shapes()
	if len(shapes) != 3 || shapes[0].Kind() != TableFrame {
		t.Fatalf("%d shapes", len(shapes))
	}
	tbl, ok := shapes[0].Table()
	if !ok || tbl.Rows() != 3 || tbl.Columns() != 3 {
		t.Fatalf("table %v", ok)
	}
	if rows, cols := tbl.CellSpan(1, 1); rows != 1 || cols != 2 {
		t.Errorf("A1 spans %d by %d, want 1 by 2", rows, cols)
	}
	for _, sh := range shapes[1:] {
		if b, ok := sh.Picture(); !ok || len(b) == 0 {
			t.Errorf("picture saved as pptx of %d bytes", len(b))
		}
	}
}

// TestOpenPptNotes checks a .ppt file of notes, a hidden slide,
// backgrounds and layouts saved as pptx: they are read back.
func TestOpenPptNotes(t *testing.T) {
	t.Parallel()

	pres, err := OpenPresentation("internal/ppt/testdata/notes.ppt")
	check(t, err)
	pptx := filepath.Join(t.TempDir(), "notes.pptx")
	check(t, pres.Save(pptx))
	again, err := OpenPresentation(pptx)
	check(t, err)
	if h, b := again.ThemeFonts(); h != "Arial" || b != "Arial" {
		t.Errorf("fonts %q %q", h, b)
	}
	slides := again.Slides()
	if len(slides) != 3 {
		t.Fatalf("%d slides", len(slides))
	}
	title, _ := slides[0].Title()
	subtitle, _ := slides[0].Subtitle()
	if slides[0].Layout().Kind() != TitleLayout || title != "Kells" || subtitle != "Notes and layouts" || slides[0].Notes() != "Say hello\nThen go on" {
		t.Errorf("title slide %v %q %q, notes %q", slides[0].Layout().Kind(), title, subtitle, slides[0].Notes())
	}
	if c, ok := slides[1].BackgroundColor(); !slides[1].Hidden() || !ok || c != RGB(0xCC, 0, 0) {
		t.Errorf("hidden slide %v, background %v %v", slides[1].Hidden(), c, ok)
	}
	if b, _, ok := slides[2].BackgroundPicture(); !ok || len(b) == 0 {
		t.Errorf("background picture of %d bytes", len(b))
	}
}

// TestOpenDocTables checks a .doc file of a table and pictures saved as
// docx: the table keeps its cells and merges, the pictures their bytes.
func TestOpenDocTables(t *testing.T) {
	t.Parallel()

	d, err := OpenDocument("internal/doc/testdata/tables.doc")
	check(t, err)
	docx := filepath.Join(t.TempDir(), "tables.docx")
	check(t, d.Save(docx))
	again, err := OpenDocument(docx)
	check(t, err)
	tables := again.Tables()
	if len(tables) != 1 || tables[0].Rows() != 3 || tables[0].Columns() != 3 {
		t.Fatalf("tables %d", len(tables))
	}
	if rows, cols := tables[0].CellSpan(1, 1); rows != 1 || cols != 2 {
		t.Errorf("A1 spans %d by %d, want 1 by 2", rows, cols)
	}
	if rows, cols := tables[0].CellSpan(2, 3); rows != 2 || cols != 1 {
		t.Errorf("C2 spans %d by %d, want 2 by 1", rows, cols)
	}
	pictures := 0
	for _, p := range again.Paragraphs() {
		for _, sh := range p.Shapes() {
			if b, ok := sh.Picture(); ok && len(b) > 0 {
				pictures++
			}
		}
	}
	if pictures != 4 {
		t.Errorf("%d pictures saved as docx, want 4", pictures)
	}
}

// TestOpenDocPage checks a .doc file of a page setup, headers, footers
// and a watermark saved as docx: they are read back.
func TestOpenDocPage(t *testing.T) {
	t.Parallel()

	d, err := OpenDocument("internal/doc/testdata/page.doc")
	check(t, err)
	docx := filepath.Join(t.TempDir(), "page.docx")
	check(t, d.Save(docx))
	again, err := OpenDocument(docx)
	check(t, err)
	if w, ok := again.Watermark(); !ok || w != "DRAFT" {
		t.Errorf("watermark %q, %v", w, ok)
	}
	if n, gap := again.Columns(); n != 2 || gap != Length(566*635) { // 566 twips
		t.Errorf("%d columns, gap %v", n, gap)
	}
	for _, kind := range []HeaderKind{AllPages, FirstPage} {
		h, ok := again.Header(kind)
		if !ok || len(h.Paragraphs()) == 0 {
			t.Errorf("no header of kind %v", kind)
		}
	}
	if f, ok := again.Footer(AllPages); !ok || f.Paragraphs()[0].Text() != "Page  of " {
		t.Errorf("footer %v", ok)
	}
}

// TestOpenDocPassword checks a .doc file protected by a password: read
// with it, refused without it, and saved as docx with the same password.
func TestOpenDocPassword(t *testing.T) {
	t.Parallel()

	const path = "internal/doc/testdata/password.doc"
	if enc, err := IsEncrypted(path); !enc || err != nil {
		t.Errorf("IsEncrypted = %v, %v", enc, err)
	}
	if enc, err := IsEncrypted("internal/doc/testdata/text.doc"); enc || err != nil {
		t.Errorf("IsEncrypted of a plain .doc file = %v, %v", enc, err)
	}
	if _, err := OpenDocument(path); !errors.Is(err, ErrPassword) {
		t.Errorf("opened without its password: %v", err)
	}
	if _, err := Open(path, WithPassword("other")); !errors.Is(err, ErrPassword) {
		t.Errorf("opened with another password: %v", err)
	}
	d, err := OpenDocument(path, WithPassword("kells"))
	check(t, err)
	if ps := d.Paragraphs(); len(ps) != 14 || ps[0].Text() != "Café au lait" {
		t.Errorf("%d paragraphs", len(ps))
	}
	if md, err := Metadata(path, WithPassword("kells")); err != nil || md.Format != Doc || md.Properties.Title != "Text of kells" {
		t.Errorf("metadata %+v, %v", md, err)
	}
	docx := filepath.Join(t.TempDir(), "password.docx")
	check(t, d.Save(docx))
	if enc, err := IsEncrypted(docx); !enc || err != nil {
		t.Errorf("saved as docx: encrypted %v, %v", enc, err)
	}
	if _, err := OpenDocument(docx, WithPassword("kells")); err != nil {
		t.Errorf("saved as docx, read with its password: %v", err)
	}
}

// TestOpenPptPassword checks .ppt files encrypted by PowerPoint: with a
// password, saved again with it as pptx; with the default password of a
// file protected from changes alone, which opens and is saved without one.
func TestOpenPptPassword(t *testing.T) {
	t.Parallel()

	const path, readonly = "internal/ppt/testdata/password.ppt", "internal/ppt/testdata/readonly.ppt"
	for _, p := range []string{path, readonly} {
		if enc, err := IsEncrypted(p); !enc || err != nil {
			t.Errorf("IsEncrypted(%s) = %v, %v", p, enc, err)
		}
	}
	if enc, err := IsEncrypted("internal/ppt/testdata/text.ppt"); enc || err != nil {
		t.Errorf("IsEncrypted of a plain .ppt file = %v, %v", enc, err)
	}
	if _, err := OpenPresentation(path); !errors.Is(err, ErrPassword) {
		t.Errorf("opened without its password: %v", err)
	}
	if _, err := Open(path, WithPassword("other")); !errors.Is(err, ErrPassword) {
		t.Errorf("opened with another password: %v", err)
	}
	pres, err := OpenPresentation(path, WithPassword("kells"))
	check(t, err)
	if shapes := pres.Slides()[0].Shapes(); len(shapes) != 2 || shapes[0].Text() != "Secret" {
		t.Errorf("%d shapes", len(shapes))
	}
	if md, err := Metadata(path, WithPassword("kells")); err != nil || md.Format != Ppt || md.Properties.Title != "Notes of kells" {
		t.Errorf("metadata %+v, %v", md, err)
	}
	if md, err := Metadata(path); err != nil || md.Properties.Title != "Slides of kells" {
		t.Errorf("metadata without the password %+v, %v", md, err)
	}
	dir := t.TempDir()
	pptx := filepath.Join(dir, "password.pptx")
	check(t, pres.Save(pptx))
	if enc, err := IsEncrypted(pptx); !enc || err != nil {
		t.Errorf("saved as pptx: encrypted %v, %v", enc, err)
	}
	if _, err := OpenPresentation(pptx, WithPassword("kells")); err != nil {
		t.Errorf("saved as pptx, read with its password: %v", err)
	}

	ro, err := OpenPresentation(readonly)
	check(t, err)
	plain := filepath.Join(dir, "readonly.pptx")
	check(t, ro.Save(plain))
	if enc, err := IsEncrypted(plain); enc || err != nil {
		t.Errorf("protected from changes, saved as pptx: encrypted %v, %v", enc, err)
	}
}
