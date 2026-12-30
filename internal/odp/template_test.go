package odp

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestTemplateOf checks that the parts of a template look like those of the
// style they stand for, however many rows and columns its bands have.
func TestTemplateOf(t *testing.T) {
	t.Parallel()

	s := &model.TableStyle{Name: "House"}
	for i := range s.Parts {
		s.Parts[i].Fill = model.FillOf(model.Some(model.Color(i + 1)))
	}
	for part, size := range map[model.TablePart]int{model.OddRows: 3, model.EvenRows: 2, model.OddColumns: 1, model.EvenColumns: 4} {
		s.Parts[part].Band = size
	}
	tt := templateOf(s, model.TableStyles{s}.Index())
	for part, e := range templateElements {
		if got, want := tt.looks[part].Fill, s.Parts[e.part].Fill.Value; !tt.has[part] || got != want {
			t.Errorf("%s: %+v, want %+v", e.name, got, want)
		}
	}

	// The bands of a style that leaves out the first row and the first column
	// start there, as those of its template.
	for _, part := range []model.TablePart{model.HeaderRow, model.FirstColumn} {
		s.Undefined[part], s.Parts[part] = true, model.PartFormat{}
	}
	tt = templateOf(s, model.TableStyles{s}.Index())
	for part, want := range map[templatePart]model.TablePart{evenRows: model.OddRows, oddRows: model.EvenRows, evenColumns: model.OddColumns, oddColumns: model.EvenColumns} {
		if got := tt.looks[part].Fill; !tt.has[part] || got != s.Parts[want].Fill.Value {
			t.Errorf("without ends, %s: %+v, want %+v", templateElements[part].name, got, s.Parts[want].Fill.Value)
		}
	}
	if tt.has[firstRow] || tt.has[firstColumn] || !tt.has[lastRow] {
		t.Errorf("a template without a first row and a first column has the parts %v", tt.has)
	}
}

// A table style of the font of the body, which its cells name, sets none.
func TestFontOfTableStyle(t *testing.T) {
	t.Parallel()

	s := &model.TableStyle{Name: "House"}
	s.Parts[model.WholeTable].Run.Font, s.Parts[model.HeaderRow].Run.Font = "Arial", "Georgia"
	p := &model.Presentation{Slides: []*model.Slide{{Shapes: []*model.Shape{{Kind: model.TableShape, Frame: model.Rect{Width: 3600000, Height: 720000},
		Table: &model.Table{Style: "House", Look: model.TableLook{HeaderRow: true}, Cells: [][]model.TableCell{{{}}, {{}}}}}}}}}
	p.TableStyles = model.TableStyles{s}
	parts := partsOf(t, p)
	for _, tt := range []struct{ font, body, header string }{{"Arial", "Arial", "Georgia"}, {"Calibri", "", "Georgia"}} {
		parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], "Arial", tt.font)
		got := presentationOf(t, parts).TableStyles[0]
		if body, header := got.Parts[model.WholeTable].Run.Font, got.Parts[model.HeaderRow].Run.Font; body != tt.body || header != tt.header {
			t.Errorf("a style of %s reads as of %q, its header row of %q", tt.font, body, header)
		}
	}
}
