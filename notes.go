package kells

import (
	"strings"
)

// SetNotes sets the notes of the speaker of the slide, which the one who
// presents sees with it, not the audience: one paragraph per line of text,
// in place of the notes it has; "" removes them. In text, "\t" is a tab,
// and "\n", "\r\n" or "\r" starts a new paragraph.
func (s *Slide) SetNotes(text string) {
	s.model.Notes = nil
	if text == "" {
		return
	}
	for line := range strings.SplitSeq(normalizeNewlines(text), "\n") {
		s.model.Notes = append(s.model.Notes, newParagraph(line))
	}
}

// Notes returns the text of the notes of the speaker of the slide, one line
// per paragraph, "" when it has none.
func (s *Slide) Notes() string {
	lines := make([]string, len(s.model.Notes))
	for i, p := range s.model.Notes {
		lines[i] = p.Text()
	}
	return strings.Join(lines, "\n")
}

// AddNotesParagraph adds a paragraph of text at the end of the notes of the
// speaker of the slide, and returns it, to be formatted as the paragraphs
// of text boxes. In text, "\t" is a tab, and "\n", "\r\n" or "\r" a line
// break.
func (s *Slide) AddNotesParagraph(text string) *Paragraph {
	p := newParagraph(text)
	s.model.Notes = append(s.model.Notes, p)
	return themed{file: &s.pres.File}.paragraph(p, nil)
}

// NotesParagraphs returns the paragraphs of the notes of the speaker of the
// slide, in order.
func (s *Slide) NotesParagraphs() []*Paragraph {
	ps := make([]*Paragraph, len(s.model.Notes))
	for i, p := range s.model.Notes {
		ps[i] = themed{file: &s.pres.File}.paragraph(p, nil)
	}
	return ps
}

// SetHidden hides the slide, which the slide show then skips, or shows it.
func (s *Slide) SetHidden(hidden bool) { s.model.Hidden = hidden }

// Hidden returns whether the slide show skips the slide.
func (s *Slide) Hidden() bool { return s.model.Hidden }
