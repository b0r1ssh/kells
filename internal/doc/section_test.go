package doc

import (
	"reflect"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadPage checks testdata/page.doc: its page setup, the headers and
// footers of all pages and of the first one, their fields and picture,
// and its watermark. LibreOffice writes the header of the even pages
// without saying the pages face each other, and reads it back as kells
// does: as none.
func TestReadPage(t *testing.T) {
	t.Parallel()

	d := readTestdata(t, "page.doc")
	tw := func(v int64) int64 { return v * model.Twip }
	want := model.PageSetup{
		Width: tw(11906), Height: tw(16838), // A4
		Margins:        model.Some(model.Margins{Top: tw(1134), Right: tw(850), Bottom: tw(1701), Left: tw(1417)}),
		HeaderDistance: model.Some(tw(567)), FooterDistance: model.Some(tw(454)),
		Columns: 2, ColumnGap: model.Some(tw(566)),
	}
	if d.Page != want {
		t.Errorf("page\n%+v\nwant\n%+v", d.Page, want)
	}
	if d.Watermark != "DRAFT" {
		t.Errorf("watermark %q", d.Watermark)
	}

	texts := func(hf *model.HeaderFooter) []string {
		if hf == nil {
			return nil
		}
		out := []string{}
		for _, p := range blockParagraphs(hf.Body...) {
			out = append(out, p.Text())
		}
		return out
	}
	for _, tt := range []struct {
		name string
		hf   *model.HeaderFooter
		want []string
	}{
		{"header", d.Headers[model.AllPages], []string{"Header of kells, page "}}, // without the paragraph of the watermark
		{"first header", d.Headers[model.FirstPage], []string{"First page header"}},
		{"footer", d.Footers[model.AllPages], []string{"Page  of "}},
		{"first footer", d.Footers[model.FirstPage], []string{}}, // empty, as the file says
		{"even header", d.Headers[model.EvenPages], nil},
	} {
		if got := texts(tt.hf); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s %q, want %q", tt.name, got, tt.want)
		}
	}
	var fields []model.Field
	shapes := 0
	d.HeadersFooters(func(kind model.HeaderKind, _ bool, hf *model.HeaderFooter) {
		for _, p := range blockParagraphs(hf.Body...) {
			for _, r := range p.Runs {
				if r.Field != model.NoField && kind == model.AllPages {
					fields = append(fields, r.Field)
				}
				if r.Shape != nil && r.Shape.Picture != nil {
					shapes++
				}
			}
		}
	})
	if want := []model.Field{model.PageNumber, model.PageNumber, model.PageCount}; !reflect.DeepEqual(fields, want) {
		t.Errorf("fields %v, want %v", fields, want)
	}
	if shapes != 1 {
		t.Errorf("%d pictures in the headers, want 1", shapes)
	}
	if len(paragraphs(d)) != 3 {
		t.Errorf("%d paragraphs in the body", len(paragraphs(d)))
	}
}

func TestReadSection(t *testing.T) {
	t.Parallel()

	// The defaults of [MS-DOC]: a Letter page.
	s := readSection(nil)
	if s.page.Width != 12240*model.Twip || s.page.Margins.Value.Left != 1800*model.Twip || s.page.Columns != 1 || s.titlePage || s.start != model.PageBreak {
		t.Errorf("defaults %+v", s)
	}
	for bkc, want := range []model.Break{model.NoBreak, model.ColumnBreak, model.PageBreak, model.PageBreak, model.PageBreak} {
		if got := readSection(sprm(sprmSBkc, byte(bkc))).start; got != want {
			t.Errorf("a section of bkc %d starts on %d, want %d", bkc, got, want)
		}
	}
	s = readSection(grpprl(
		sprm(sprmSDyaTop, 0x10, 0xFF), // negative: none
		sprm(sprmSCcolumns, 99, 0),    // 100 columns: Word's most
		sprm(sprmSFTitlePage, 1),
	))
	if s.page.Margins.Value.Top != 0 || s.page.Columns != 45 || !s.titlePage {
		t.Errorf("section %+v", s)
	}
}

// textOf returns a text of the characters of s, of no format.
func textOf(s string) *text { return &text{chars: utf16.Encode([]rune(s))} }

// TestSectionBreaks checks what the paragraph after the mark of a section
// starts on.
func TestSectionBreaks(t *testing.T) {
	t.Parallel()

	const chars = "one\ftwo\fthree\ffour\r"
	rd := &reader{d: &model.Document{}, text: textOf(chars), secEnds: map[int]model.Break{4: model.PageBreak, 8: model.NoBreak, 14: model.ColumnBreak}}
	got := make([]model.Break, 0, 4)
	texts := ""
	for _, p := range blockParagraphs((&story{rd: rd}).blocks(0, len(chars))...) {
		got = append(got, p.Format.BreakBefore.Value)
		texts += p.Text() + "|"
	}
	if want := []model.Break{model.NoBreak, model.PageBreak, model.NoBreak, model.ColumnBreak}; texts != "one|two|three|four|" || !slices.Equal(got, want) {
		t.Errorf("%s start on %v, want %v", texts, got, want)
	}
}

// TestOwnHeaders checks that the first page and the even pages of their own
// have empty headers when no section has any for them.
func TestOwnHeaders(t *testing.T) {
	t.Parallel()

	// The stories of the headers: six of separators, then those of the
	// section, of which the second alone, the header of all pages, has text.
	const header = "header\r\r"
	var plc []byte
	for i := range 14 {
		end := 0
		if i > 7 {
			end = len(header)
		}
		plc = le.AppendUint32(plc, uint32(end))
	}
	fib := &fib{fcLcb: make([][2]uint32, fcDop+1)}
	fib.fcLcb[fcPlcfHdd] = [2]uint32{1, uint32(len(plc))}
	fib.fcLcb[fcDop] = [2]uint32{0, 1}
	for _, tt := range []struct {
		titlePage, facing bool
	}{{false, false}, {true, false}, {false, true}, {true, true}} {
		dop := byte(0)
		if tt.facing {
			dop = 1
		}
		rd := &reader{d: &model.Document{}, text: textOf(header), fib: fib, tbl: append([]byte{dop}, plc...)}
		rd.readHeaders([]section{{titlePage: tt.titlePage}}, 0)
		if hf := rd.d.Headers[model.AllPages]; hf == nil || len(hf.Body) != 1 || hf.Body[0].(*model.Paragraph).Text() != "header" {
			t.Errorf("%+v: header %+v", tt, hf)
		}
		for kind, want := range map[model.HeaderKind]bool{model.FirstPage: tt.titlePage, model.EvenPages: tt.facing} {
			if hf := rd.d.Headers[kind]; (hf != nil) != want || hf != nil && len(hf.Body) != 0 {
				t.Errorf("%+v: header %d %+v", tt, kind, hf)
			}
		}
	}
}
