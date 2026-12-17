package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// Run is a piece of the text of a paragraph, of one formatting: it has the
// setters and getters of text formatting (SetBold, Bold, SetSize...). The
// formatting a run does not set comes from its character style, then its
// paragraph style, then the defaults of the document.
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

// Link returns the target of the hyperlink of the run, "" when it has none.
func (r *Run) Link() string { return r.model().Link }

// SetLink makes the run a hyperlink to target, a URL or a path relative to
// the file, or, when target is "", a run without hyperlink. Unlike
// Paragraph.AddLink, it leaves the formatting as it is.
func (r *Run) SetLink(target string) { r.model().Link = target }

// SetStyle gives the run the character style called name, whatever the
// case, or, when name is "", none. It fails when the document has no such
// style, and for the text of a text box, which has no styles.
func (r *Run) SetStyle(name string) error {
	if name == "" {
		r.model().Style = ""
		return nil
	}
	if r.doc == nil {
		return fmt.Errorf("kells: the text of a text box has no styles")
	}
	s := r.doc.Style(name, model.CharacterStyle)
	if s == nil {
		return fmt.Errorf("kells: no character style %q", name)
	}
	r.model().Style = s.Name
	return nil
}

// Style returns the name of the character style of the run, "" for none.
func (r *Run) Style() string { return r.model().Style }
