package doc

import (
	"reflect"
	"testing"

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
	if s.page.Width != 12240*model.Twip || s.page.Margins.Value.Left != 1800*model.Twip || s.page.Columns != 1 || s.titlePage {
		t.Errorf("defaults %+v", s)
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
