package kells

import (
	"fmt"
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

// SetBackgroundColor fills the background of the slide with c, in place
// of the white of its master or of the background it has.
func (s *Slide) SetBackgroundColor(c Color) { setFillColor(&s.model.Background, c) }

// BackgroundColor returns the color of the background of the slide, the
// first of a gradient, the foreground of a pattern, and false when it has
// none of its own or a picture.
func (s *Slide) BackgroundColor() (Color, bool) { return fillColorOf(&s.model.Background) }

// SetBackgroundGradient fills the background of the slide with g, in place
// of the white of its master or of the background it has. It fails as
// Shape.SetGradient does.
func (s *Slide) SetBackgroundGradient(g Gradient) error { return setGradient(&s.model.Background, g) }

// BackgroundGradient returns the gradient of the background of the slide,
// and false when it has none.
func (s *Slide) BackgroundGradient() (Gradient, bool) { return gradientOf(&s.model.Background) }

// SetBackgroundPattern fills the background of the slide with the pattern
// p, its pixels in foreground over background, in place of the white of
// its master or of the background it has. It fails for a pattern kells
// does not know.
func (s *Slide) SetBackgroundPattern(p Pattern, foreground, background Color) error {
	if p < Percent5Pattern || p > ZigZagPattern {
		return fmt.Errorf("kells: unknown pattern %d", p)
	}
	setPattern(&s.model.Background, p, foreground, background)
	return nil
}

// BackgroundPattern returns the pattern of the background of the slide,
// its foreground and its background colors, and false when it has none.
func (s *Slide) BackgroundPattern() (p Pattern, foreground, background Color, ok bool) {
	return patternOf(&s.model.Background)
}

// SetBackgroundPicture fills the background of the slide with picture, a
// PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT, stretched over the
// slide, or tiled at its own size from the top left corner, in place of
// the white of its master or of the background it has. It fails for data
// that is no such picture.
func (s *Slide) SetBackgroundPicture(picture []byte, tiled bool) error {
	return setFillPicture(&s.model.Background, picture, tiled)
}

// BackgroundPicture returns the picture of the background of the slide,
// whether it is tiled, and false when it has none.
func (s *Slide) BackgroundPicture() (picture []byte, tiled, ok bool) {
	return fillPictureOf(&s.model.Background)
}

// RemoveBackground gives the slide the background of its master back:
// white.
func (s *Slide) RemoveBackground() { s.model.Background = model.Filling{} }
