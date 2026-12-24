package kells

import (
	"bytes"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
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
	return wrapParagraph(p, nil)
}

// NotesParagraphs returns the paragraphs of the notes of the speaker of the
// slide, in order.
func (s *Slide) NotesParagraphs() []*Paragraph {
	ps := make([]*Paragraph, len(s.model.Notes))
	for i, p := range s.model.Notes {
		ps[i] = wrapParagraph(p, nil)
	}
	return ps
}

// SetHidden hides the slide, which the slide show then skips, or shows it.
func (s *Slide) SetHidden(hidden bool) { s.model.Hidden = hidden }

// Hidden returns whether the slide show skips the slide.
func (s *Slide) Hidden() bool { return s.model.Hidden }

// SetBackgroundColor fills the background of the slide with c, in place of
// the white of its master or of the picture it has.
func (s *Slide) SetBackgroundColor(c Color) {
	s.model.BackgroundColor, s.model.BackgroundPicture = model.Some(model.Color(c.rgb())), nil
}

// BackgroundColor returns the color of the background of the slide, and
// false when it has none of its own.
func (s *Slide) BackgroundColor() (Color, bool) { return color(s.model.BackgroundColor) }

// SetBackgroundPicture fills the background of the slide with picture, a
// PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT stretched over the
// slide, in place of the white of its master or of the color it has. It
// fails for data that is no such picture.
func (s *Slide) SetBackgroundPicture(picture []byte) error {
	pic, err := decodePicture(picture)
	if err != nil {
		return err
	}
	s.model.BackgroundColor, s.model.BackgroundPicture = model.Opt[model.Color]{}, pic
	return nil
}

// BackgroundPicture returns the picture of the background of the slide, and
// false when it has none.
func (s *Slide) BackgroundPicture() ([]byte, bool) {
	if s.model.BackgroundPicture == nil {
		return nil, false
	}
	return bytes.Clone(s.model.BackgroundPicture.Data), true
}

// RemoveBackground gives the slide the background of its master back:
// white.
func (s *Slide) RemoveBackground() {
	s.model.BackgroundColor, s.model.BackgroundPicture = model.Opt[model.Color]{}, nil
}
