package opc

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// otherOriginal is what a file of another package keeps.
type otherOriginal struct{}

func (otherOriginal) OriginalFormat() string { return "docx" }

func TestOriginalOf(t *testing.T) {
	t.Parallel()

	var none *Original
	kept := &Original{Format: "docx"}
	for i, c := range []struct {
		o    model.Original
		want *Original
	}{
		{nil, nil}, {none, nil}, {model.Original(none), nil}, {kept, kept}, {&Original{Format: "pptx"}, nil}, {otherOriginal{}, nil},
	} {
		if got := OriginalOf(c.o, "docx"); got != c.want {
			t.Errorf("%d: %v, want %v", i, got, c.want)
		}
	}
	if none.OriginalFormat() != "" || kept.OriginalFormat() != "docx" {
		t.Errorf("formats %q and %q", none.OriginalFormat(), kept.OriginalFormat())
	}
}
