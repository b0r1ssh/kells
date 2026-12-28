package odp

import (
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
}
