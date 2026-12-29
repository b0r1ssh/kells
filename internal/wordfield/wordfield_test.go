package wordfield

import (
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestCode(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		code, link string
	}{
		{` HYPERLINK "https://example.com/a b" `, "https://example.com/a b"},
		{`HYPERLINK "file.doc" \l "part 2" \o "tip"`, "file.doc#part 2"},
		{`hyperlink \t "_blank" "https://example.com"`, "https://example.com"},
		{`HYPERLINK "say \"hi\""`, `say "hi"`},
		{`HYPERLINK \l "only"`, "#only"},
		{` PAGE `, ""},
		{``, ""},
	} {
		if got := Link(tt.code); got != tt.link {
			t.Errorf("%q links to %q, want %q", tt.code, got, tt.link)
		}
	}
	for code, want := range map[string]model.Field{
		" PAGE \\* MERGEFORMAT ": model.PageNumber, "numpages": model.PageCount, " DATE ": model.NoField, "  ": model.NoField,
	} {
		if got := Kind(code); got != want {
			t.Errorf("%q is the field %d, want %d", code, got, want)
		}
	}
	for code, want := range map[string]string{
		` INCLUDEPICTURE "C:\\pics\\a b.png" \* MERGEFORMAT \d `: `C:\pics\a b.png`,
		`INCLUDEPICTURE \c "PNG" "x.png"`:                        "x.png",
		`INCLUDEPICTURE \d`:                                      "",
		` HYPERLINK "x" `:                                        "",
	} {
		if got := Picture(code); got != want {
			t.Errorf("%q links to the picture %q, want %q", code, got, want)
		}
	}
	if name, args := split(`a "" "b c"d`); name != "A" || !slices.Equal(args, []string{"", "b c", "d"}) {
		t.Errorf("words %q, %q", name, args)
	}
}

// TestStack reads a table of contents: a field whose result holds a link,
// whose own result holds the number of a page.
func TestStack(t *testing.T) {
	t.Parallel()

	var s Stack
	if s.InCode() || !s.Visible() || s.Link() != "" || s.Picture() != "" || s.Separate() != model.NoField || s.End() != model.NoField {
		t.Error("no field, yet something of one")
	}
	begin := func(code string) model.Field {
		s.Begin()
		s.AddCode(code)
		if !s.InCode() || s.Visible() {
			t.Errorf("the instruction %q shows", code)
		}
		return s.Separate()
	}
	if k := begin(` TOC \o "1-3" `); k != model.NoField || !s.Visible() || s.Link() != "" {
		t.Errorf("a table of contents: field %d, link %q", k, s.Link())
	}
	if k := begin(`HYPERLINK \l "_Toc1"`); k != model.NoField || !s.Visible() || s.Link() != "#_Toc1" {
		t.Errorf("its entry: field %d, link %q", k, s.Link())
	}
	if k := begin("PAGE"); k != model.PageNumber || s.Visible() || s.Link() != "#_Toc1" {
		t.Errorf("its page: field %d, link %q, visible %t", k, s.Link(), s.Visible())
	}
	if k := begin("NUMPAGES"); k != model.NoField {
		t.Errorf("a field in the result of another of kells is the field %d", k)
	}
	if k := s.Separate(); k != model.NoField {
		t.Errorf("a second separator gives the field %d", k)
	}
	for range 3 {
		if k := s.End(); k != model.NoField {
			t.Errorf("the end of a result gives the field %d", k)
		}
	}
	if !s.Visible() || s.Link() != "" {
		t.Error("the link goes on after its field")
	}
	s.Begin()
	s.AddCode("NUMPAGES")
	if k := s.End(); k != model.PageCount {
		t.Errorf("a field without a result is the field %d", k)
	}
	if begin(`INCLUDEPICTURE "a.png"`); s.Picture() != "a.png" {
		t.Errorf("picture %q", s.Picture())
	}
	s.End()
	if s.End(); len(s) != 0 {
		t.Errorf("%d fields left open", len(s))
	}
	for range 2 * maxNested {
		s.Begin()
	}
	if len(s) != maxNested {
		t.Errorf("%d fields nest", len(s))
	}
}
