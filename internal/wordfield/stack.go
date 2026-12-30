package wordfield

import (
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// maxNested bounds the nesting of fields.
const maxNested = 64

// field is a field read: its instruction until its separator, then its
// result.
type field struct {
	code    strings.Builder
	result  bool
	link    string      // the target of a HYPERLINK field
	picture string      // the picture an INCLUDEPICTURE field links to
	kind    model.Field // a field of kells, which stands for its result
}

// Stack holds the fields around the text read, the innermost last: a field
// is its instruction, then its result after its separator, if it has one,
// and either may hold others.
type Stack []*field

// Begin starts a field.
func (s *Stack) Begin() {
	if len(*s) < maxNested {
		*s = append(*s, &field{})
	}
}

// InCode reports whether the text read is the instruction of a field.
func (s Stack) InCode() bool { return len(s) > 0 && !s[len(s)-1].result }

// AddCode adds text to the instruction of the innermost field, when InCode.
func (s Stack) AddCode(text string) {
	if s.InCode() {
		s[len(s)-1].code.WriteString(text)
	}
}

// Separate starts the result of the innermost field, and returns the field
// of kells that stands for it, NoField for none.
func (s Stack) Separate() model.Field {
	if !s.InCode() {
		return model.NoField
	}
	f := s[len(s)-1]
	code := f.code.String()
	f.result, f.kind, f.link, f.picture = true, Kind(code), Link(code), Picture(code)
	if !s[:len(s)-1].Visible() {
		return model.NoField
	}
	return f.kind
}

// End ends the innermost field, and returns the field of kells that stands
// for it when it has no result, NoField for none.
func (s *Stack) End() model.Field {
	if len(*s) == 0 {
		return model.NoField
	}
	f := (*s)[len(*s)-1]
	*s = (*s)[:len(*s)-1]
	if f.result || !s.Visible() {
		return model.NoField
	}
	return Kind(f.code.String())
}

// Visible reports whether the text read shows: it is in no instruction, nor
// in the result of a field of kells, which stands for it.
func (s Stack) Visible() bool {
	return !slices.ContainsFunc(s, func(f *field) bool { return !f.result || f.kind != model.NoField })
}

// Link returns the target of the innermost HYPERLINK field, "" for none.
func (s Stack) Link() string {
	for _, f := range slices.Backward(s) {
		if f.link != "" {
			return f.link
		}
	}
	return ""
}

// Picture returns the picture the innermost field links to, that of an
// INCLUDEPICTURE, "" for none.
func (s Stack) Picture() string {
	if len(s) == 0 {
		return ""
	}
	return s[len(s)-1].picture
}
