package doc

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
)

// readWith reads the file of c with password, as kells reads it: its
// model, and whether it needs password.
func readWith(c *cfb.Reader, password string) (*model.Document, bool, error) {
	src := &codec.Source{CFB: c, Password: password}
	m, err := Codec{}.Read(src)
	return m, src.Protected, err
}

// The files of testdata are documents kells wrote as docx, which
// LibreOffice saved as Word 97 documents. text.doc holds
// headings, formats of text and paragraphs, lists, a link, a page break,
// styles of the user and fields of pages; tables.doc a table of merged
// cells, borders and a fill, and pictures in the line of the text and
// floating; bullets.doc a list of a picture bullet; page.doc a page setup,
// headers and footers, their fields and picture, and a watermark;
// password.doc text.doc of the password "kells", encrypted with RC4;
// shapes.doc rectangles, an ellipse, a text box and a line floating from
// their paragraph, a rectangle from the page, and an ellipse in the line
// of the text.

// readTextDoc reads testdata/text.doc.
func readTextDoc(t testing.TB) *model.Document { return readTestdata(t, "text.doc") }

// readTestdata reads the .doc file name of testdata.
func readTestdata(t testing.TB, name string) *model.Document {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := readBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// readBytes reads the .doc file b.
func readBytes(b []byte) (*model.Document, error) {
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	d, _, err := readWith(c, "")
	return d, err
}

// paragraphs returns the paragraphs of the body of d.
func paragraphs(d *model.Document) []*model.Paragraph { return blockParagraphs(d.Body...) }

// blockParagraphs returns the blocks, all paragraphs.
func blockParagraphs(blocks ...model.Block) []*model.Paragraph {
	ps := make([]*model.Paragraph, 0, len(blocks))
	for _, b := range blocks {
		ps = append(ps, b.(*model.Paragraph))
	}
	return ps
}

// run returns the run of the paragraphs of d whose text is text.
func run(t *testing.T, d *model.Document, text string) *model.Run {
	t.Helper()
	for _, p := range paragraphs(d) {
		for _, r := range p.Runs {
			if r.Text == text {
				return r
			}
		}
	}
	t.Fatalf("no run %q", text)
	return &model.Run{}
}

func TestReadText(t *testing.T) {
	t.Parallel()

	d := readTextDoc(t)
	texts := make([]string, 0, len(d.Body))
	for _, p := range paragraphs(d) {
		texts = append(texts, p.Text())
	}
	want := []string{
		"Café au lait",
		"plain bold italic red double struck Arial 14 x2 small caps highlighted spaced",
		"centered\ttab\nline",
		"indented and spaced",
		"exact lines",
		"kells site",
		"first bullet", "second level", "one", "two",
		"new page", "styled quote", "strong text",
		"Page  of ", // the fields of the number and the count of pages
	}
	if !reflect.DeepEqual(texts, want) {
		t.Errorf("paragraphs\n%q\nwant\n%q", texts, want)
	}
	if d.Meta.Title != "Text of kells" || d.Meta.Author != "kells" {
		t.Errorf("properties %+v", d.Meta)
	}
}

func TestReadFormats(t *testing.T) {
	t.Parallel()

	d := readTextDoc(t)
	for _, tt := range []struct {
		text string
		want model.RunFormat
	}{
		{"plain ", model.RunFormat{}},
		{"bold", model.RunFormat{Bold: model.Some(true)}},
		{"italic red", model.RunFormat{Italic: model.Some(true), Color: model.Some(model.Color(0xFF0000))}},
		{"double", model.RunFormat{Underline: model.Some(model.UnderlineDouble)}},
		{"struck", model.RunFormat{Strike: model.Some(true)}},
		{"Arial 14", model.RunFormat{Font: "Arial", Size: model.Some(int64(14 * model.Point))}},
		{"2", model.RunFormat{VertAlign: model.Some(model.Superscript)}},
		{"small caps", model.RunFormat{SmallCaps: model.Some(true)}},
		{"highlighted", model.RunFormat{Highlight: model.Some(model.Color(0xFFFF00))}},
		{"spaced", model.RunFormat{LetterSpacing: model.Some(int64(2 * model.Point))}},
	} {
		if got := run(t, d, tt.text).Format; got != tt.want {
			t.Errorf("%q of format\n%+v\nwant\n%+v", tt.text, got, tt.want)
		}
	}

	ps := paragraphs(d)
	if f := ps[2].Format; f.Align != model.Some(model.AlignCenter) {
		t.Errorf("centered paragraph of format %+v", f)
	}
	twips := func(v int64) model.Opt[int64] { return model.Some(v * model.Twip) }
	want := model.ParagraphFormat{
		IndentLeft: twips(1134), IndentRight: twips(567), FirstLine: twips(283), // 2, 1 and 0.5 cm
		SpaceBefore: twips(240), SpaceAfter: twips(120),
		LineSpacing:  model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: 1.5}),
		KeepWithNext: model.Some(true),
	}
	if f := ps[3].Format; f != want {
		t.Errorf("indented paragraph of format\n%+v\nwant\n%+v", f, want)
	}
	if ls := ps[4].Format.LineSpacing; ls != model.Some(model.LineSpacing{Rule: model.LineExact, Height: 18 * model.Point}) {
		t.Errorf("exact lines of spacing %+v", ls)
	}
	if b := ps[10].Format.BreakBefore; b != model.Some(model.PageBreak) {
		t.Errorf("new page of break %+v", b)
	}
}

func TestReadStyles(t *testing.T) {
	t.Parallel()

	d := readTextDoc(t)
	normal := d.Style(model.NormalStyle, model.ParagraphStyle)
	if normal == nil || normal.Run.Font != "+mn-lt" || normal.Run.Size != model.Some(int64(11*model.Point)) ||
		normal.Paragraph.SpaceAfter != model.Some(int64(6*model.Point)) {
		t.Fatalf("Normal %+v", normal)
	}
	h1 := d.Style(model.HeadingStyle(1), model.ParagraphStyle)
	if h1 == nil || h1.Outline != 1 || h1.BasedOn != model.NormalStyle || h1.Next != model.NormalStyle ||
		h1.Run.Bold != model.Some(true) || h1.Run.Size != model.Some(int64(16*model.Point)) {
		t.Errorf("Heading 1 %+v", h1)
	}
	if title := d.Style(model.TitleStyle, model.ParagraphStyle); title == nil || title.Paragraph.Align != model.Some(model.AlignCenter) {
		t.Errorf("Title %+v", title)
	}
	quote := d.Style("Quote kells", model.ParagraphStyle)
	if quote == nil || quote.Run.Italic != model.Some(true) || quote.Paragraph.IndentLeft != model.Some(int64(567*model.Twip)) {
		t.Errorf("Quote kells %+v", quote)
	}
	if strong := d.Style("Strong kells", model.CharacterStyle); strong == nil || strong.Run.Bold != model.Some(true) {
		t.Errorf("Strong kells %+v", strong)
	}
	if s := d.Style("Default Paragraph Font", model.CharacterStyle); s != nil {
		t.Errorf("Default Paragraph Font read: %+v", s)
	}

	ps := paragraphs(d)
	if ps[0].Style != model.HeadingStyle(1) || ps[1].Style != model.NormalStyle || ps[11].Style != "Quote kells" {
		t.Errorf("paragraphs of styles %q, %q, %q", ps[0].Style, ps[1].Style, ps[11].Style)
	}
	if r := run(t, d, "strong text"); r.Style != "Strong kells" {
		t.Errorf("strong text of style %q", r.Style)
	}
	if d.DefaultRun.Size != model.Some(int64(10*model.Point)) || d.DefaultParagraph.SpaceAfter != model.Some(int64(0)) {
		t.Errorf("defaults %+v, %+v", d.DefaultRun, d.DefaultParagraph)
	}
	// The fonts of its theme, which the format does not hold, are those of its
	// text and of its headings; the colors are those of the default one.
	th := model.DefaultTheme
	th.Fonts = [model.ThemeFonts]string{model.HeadingFont: "Calibri", model.BodyFont: "Calibri"}
	if d.Theme == nil || *d.Theme != th {
		t.Errorf("theme %+v, want %+v", d.Theme, th)
	}
}

func TestReadLists(t *testing.T) {
	t.Parallel()

	ps := paragraphs(readTextDoc(t))
	bullets, numbers := ps[6].List, ps[8].List
	switch {
	case bullets == nil || numbers == nil || bullets == numbers:
		t.Fatalf("lists %p and %p", bullets, numbers)
	case ps[7].List != bullets || ps[9].List != numbers:
		t.Errorf("items out of their lists")
	case ps[6].ListLevel != 0 || ps[7].ListLevel != 1 || ps[9].ListLevel != 0:
		t.Errorf("levels %d, %d, %d", ps[6].ListLevel, ps[7].ListLevel, ps[9].ListLevel)
	case ps[5].List != nil || ps[10].List != nil:
		t.Errorf("paragraphs out of lists in one")
	}
	lv := numbers.Levels[0]
	if lv.Style != model.NumDecimal || lv.Text != "%1." || lv.Start != 1 || lv.Indent != 720*model.Twip || lv.Hanging != 360*model.Twip {
		t.Errorf("numbered level %+v", lv)
	}
	if lv := bullets.Levels[0]; lv.Style != model.NumBullet || lv.Text != "\uF0B7" || lv.Font != "Symbol" {
		t.Errorf("bullet level %+v", lv)
	}
	if lv := bullets.Levels[1]; lv.Style != model.NumBullet || lv.Text != "◦" {
		t.Errorf("bullet level %+v", lv)
	}
}

func TestReadLinksAndFields(t *testing.T) {
	t.Parallel()

	d := readTextDoc(t)
	if r := run(t, d, "kells site"); r.Link != "https://example.com/kells" {
		t.Errorf("link %q", r.Link)
	}
	last := paragraphs(d)[13]
	var fields []model.Field
	for _, r := range last.Runs {
		if r.Field != model.NoField {
			fields = append(fields, r.Field)
		}
	}
	if !reflect.DeepEqual(fields, []model.Field{model.PageNumber, model.PageCount}) {
		t.Errorf("fields %v", fields)
	}
}

// compound returns a compound file of the streams, by name.
func compound(t testing.TB, streams ...any) []byte {
	t.Helper()
	root := cfb.NewRoot()
	for i := 0; i < len(streams); i += 2 {
		if err := root.AddStream(streams[i].(string), streams[i+1].([]byte)); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if _, err := root.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// fibOf returns a FIB of nFib and of the flags of FibBase, of nothing
// else.
func fibOf(nFib, flags uint16) []byte {
	b := make([]byte, 64)
	le.PutUint16(b, 0xA5EC)
	le.PutUint16(b[2:], nFib)
	le.PutUint16(b[10:], flags)
	return b
}

func TestReadErrors(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		file []byte
		want error
	}{
		{"no WordDocument", compound(t, "Contents", []byte{0}), errs.ErrCorrupt},
		{"no FIB", compound(t, "WordDocument", make([]byte, 64)), errs.ErrCorrupt},
		{"Word 6", compound(t, "WordDocument", fibOf(0x65, 0)), errs.ErrUnsupported},
		{"Word 95 of its own FIB", compound(t, "WordDocument", append([]byte{0xDC, 0xA5}, make([]byte, 62)...)), errs.ErrUnsupported},
		{"encrypted, of no password", compound(t, "WordDocument", fibOf(nFibWord97, 0x0100)), errs.ErrPassword},
	} {
		if _, err := readBytes(tt.file); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}

	// Without the stream that says where its text is.
	b, err := os.ReadFile("testdata/text.doc")
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	main, err := stream(c, "WordDocument")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readBytes(compound(t, "WordDocument", main)); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("no table stream: %v, want %v", err, errs.ErrCorrupt)
	}

	// A FIB that names nothing: an empty document.
	d, err := readBytes(compound(t, "WordDocument", fibOf(nFibWord97, 0)))
	if err != nil || len(d.Body) != 0 {
		t.Errorf("an empty FIB: %v, %d blocks", err, len(d.Body))
	}
}

// FuzzRead fuzzes the .doc files Read reads: it may not panic, whatever
// the file.
func FuzzRead(f *testing.F) {
	for _, name := range []string{"text.doc", "tables.doc", "bullets.doc", "page.doc", "password.doc", "shapes.doc"} {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Add(compound(f, "WordDocument", fibOf(nFibWord97, 0)))
	f.Add(styledFile(f))
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return
		}
		_, _, _ = readWith(c, "kells") // the password of password.doc; errors are expected: only panics and hangs fail
	})
}
