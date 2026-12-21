package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// Run is a piece of the text of a paragraph, of one formatting: it has the
// setters and getters of text formatting (SetBold, Bold, SetSize...). The
// formatting a run does not set comes from its character style, then its
// paragraph style, then the defaults of the document. A Run is taken by
// its place in the paragraph: once runs are inserted or removed before it,
// take the runs again with Paragraph.Runs.
type Run struct {
	runFormatting
	paragraph *model.Paragraph
	index     int
	doc       *model.Document // nil for the text of a text box
}

// newRun returns run i of paragraph p of document doc.
func newRun(p *model.Paragraph, i int, doc *model.Document) *Run {
	return &Run{
		runFormatting: runFormatting{format: func() *model.RunFormat { return &p.Runs[i].Format }},
		paragraph:     p, index: i, doc: doc,
	}
}

func (r *Run) model() *model.Run { return &r.paragraph.Runs[r.index] }

// Text returns the text of the run, with its tabs ("\t") and line breaks
// ("\n").
func (r *Run) Text() string { return r.model().Text }

// Field is a value an office suite fills in, in place of the text of a
// run.
type Field int

// The fields.
const (
	NoField         Field = iota // text
	PageNumberField              // the number of the page
	PageCountField               // the number of pages of the document
)

// String returns "no field", "page number" or "page count".
func (f Field) String() string {
	switch f {
	case NoField:
		return "no field"
	case PageNumberField:
		return "page number"
	case PageCountField:
		return "page count"
	}
	return fmt.Sprintf("Field(%d)", int(f))
}

// Field returns the field the run is, which Paragraph.AddPageNumber and
// AddPageCount add, and NoField for text.
func (r *Run) Field() Field { return Field(r.model().Field) }

// Link returns the target of the hyperlink of the run, "" when it has none.
func (r *Run) Link() string { return r.model().Link }

// SetLink makes the run a hyperlink to target, a URL or a path relative to
// the file, or, when target is "", a run without hyperlink. Unlike
// Paragraph.AddLink, it leaves the formatting as it is.
func (r *Run) SetLink(target string) { r.model().Link = target }

// SetStyle gives the run the character style called name, whatever the
// case, or, when name is "", none. It fails when the document has no such
// style, and for the text of a text box, which has no styles.
func (r *Run) SetStyle(name StyleName) error {
	if name == "" {
		r.model().Style = ""
		return nil
	}
	if r.doc == nil {
		return fmt.Errorf("kells: the text of a text box has no styles")
	}
	s := r.doc.Style(string(name), model.CharacterStyle)
	if s == nil {
		return fmt.Errorf("kells: no character style %q", name)
	}
	r.model().Style = s.Name
	return nil
}

// Style returns the name of the character style of the run, "" for none.
func (r *Run) Style() StyleName { return StyleName(r.model().Style) }
