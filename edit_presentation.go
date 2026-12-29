package kells

import (
	"fmt"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
)

// slideIndex returns the index, from 0, of the slide at position, from 1,
// or an error when the presentation has none there.
func (pres *Presentation) slideIndex(position int) (int, error) {
	if n := len(pres.model.Slides); position < 1 || position > n {
		return 0, fmt.Errorf("kells: slide %d out of 1 to %d", position, n)
	}
	return position - 1, nil
}

// InsertSlide inserts a blank slide at position, from 1, or after the last
// slide when position is the number of slides plus one; the slides from
// position on move one down. It fails for a position out of 1 to the
// number of slides plus one.
func (pres *Presentation) InsertSlide(position int) (*Slide, error) {
	if n := len(pres.model.Slides); position < 1 || position > n+1 {
		return nil, fmt.Errorf("kells: slide %d out of 1 to %d", position, n+1)
	}
	s := &model.Slide{}
	pres.model.Slides = slices.Insert(pres.model.Slides, position-1, s)
	return &Slide{model: s, pres: pres.model}, nil
}

// RemoveSlide removes the slide at position, from 1; the slides after it
// move one up. It fails for a position out of the slides.
func (pres *Presentation) RemoveSlide(position int) error {
	i, err := pres.slideIndex(position)
	if err != nil {
		return err
	}
	pres.model.Slides = slices.Delete(pres.model.Slides, i, i+1)
	return nil
}

// MoveSlide moves the slide at position from to position to, both from 1,
// the slides between them moving the other way. It fails for a position
// out of the slides.
func (pres *Presentation) MoveSlide(from, to int) error {
	i, err := pres.slideIndex(from)
	if err != nil {
		return err
	}
	j, err := pres.slideIndex(to)
	if err != nil {
		return err
	}
	s := pres.model.Slides[i]
	pres.model.Slides = slices.Insert(slices.Delete(pres.model.Slides, i, i+1), j, s)
	return nil
}

// DuplicateSlide inserts a copy of the slide at position, from 1, right
// after it, and returns the copy: its layout, its shapes with their text,
// tables and pictures, its notes and its background, which change apart
// from those of the slide. It fails for a position out of the slides.
func (pres *Presentation) DuplicateSlide(position int) (*Slide, error) {
	i, err := pres.slideIndex(position)
	if err != nil {
		return nil, err
	}
	c := pres.model.Slides[i].Clone()
	pres.model.Slides = slices.Insert(pres.model.Slides, i+1, c)
	return &Slide{model: c, pres: pres.model}, nil
}

// SetLayout gives the slide layout l and its placeholders, as office
// suites change the layout of a slide: placeholders the layout has keep
// their text and go where it puts them; a subtitle becomes content and
// content a subtitle when the layout has one in place of the other; the
// others become text boxes of their text, left out when empty; and the
// placeholders the slide lacks are added, empty. It fails for a layout
// kells does not know.
func (s *Slide) SetLayout(l Layout) error {
	if l < BlankLayout || l > TitleContentLayout {
		return fmt.Errorf("kells: unknown %v", l)
	}
	ml := model.Layout(l)
	roles := ml.Placeholders()
	has := func(ph model.Placeholder) bool { return slices.Contains(roles, ph) }
	placed := map[model.Placeholder]bool{}
	shapes := make([]*model.Shape, 0, len(s.model.Shapes)+len(roles))
	for _, sh := range s.model.Shapes {
		ph := sh.Placeholder
		if ph == model.NoPlaceholder {
			shapes = append(shapes, sh)
			continue
		}
		switch {
		case has(ph):
		case ph == model.SubtitlePlaceholder && has(model.ContentPlaceholder):
			ph = model.ContentPlaceholder
		case ph == model.ContentPlaceholder && has(model.SubtitlePlaceholder):
			ph = model.SubtitlePlaceholder
		default:
			ph = model.NoPlaceholder
		}
		if ph == model.NoPlaceholder || placed[ph] {
			sh.Placeholder = model.NoPlaceholder
			if len(sh.Paragraphs) > 0 {
				shapes = append(shapes, sh)
			}
			continue
		}
		placed[ph] = true
		sh.Placeholder, sh.Frame = ph, s.pres.PlaceholderFrame(ml, ph)
		if ph != model.ContentPlaceholder {
			for _, p := range sh.Paragraphs {
				p.ListLevel = 0
			}
		}
		shapes = append(shapes, sh)
	}
	var added []*model.Shape
	for _, ph := range roles {
		if !placed[ph] {
			added = append(added, &model.Shape{Kind: model.TextBoxShape, Placeholder: ph, Frame: s.pres.PlaceholderFrame(ml, ph)})
		}
	}
	s.model.Shapes = append(added, shapes...)
	s.model.Layout, s.model.Original = ml, nil
	return nil
}

// RemoveShape removes sh from the slide: a text box, a shape, a line, a
// picture, a table or a placeholder, which then shows no more. It fails
// when sh is not a shape of the slide.
func (s *Slide) RemoveShape(sh *Shape) error {
	i := -1
	if sh != nil {
		i = slices.Index(s.model.Shapes, sh.model)
	}
	if i < 0 {
		return fmt.Errorf("kells: not a shape of the slide")
	}
	s.model.Shapes = slices.Delete(s.model.Shapes, i, i+1)
	return nil
}

// insertParagraph inserts a paragraph of text in ps, before at, or after it
// when after is 1, at the level of at.
func insertParagraph(ps *[]*model.Paragraph, at *Paragraph, text string, after int, what string) (*Paragraph, error) {
	i := -1
	if at != nil {
		i = slices.Index(*ps, at.model)
	}
	if i < 0 {
		return nil, fmt.Errorf("kells: not a paragraph of the %s", what)
	}
	p := newParagraph(text)
	p.ListLevel = at.model.ListLevel
	*ps = slices.Insert(*ps, i+after, p)
	inserted := at.paragraph(p, nil)
	inserted.shape = at.shape
	return inserted, nil
}

// removeParagraph removes p from ps.
func removeParagraph(ps *[]*model.Paragraph, p *Paragraph, what string) error {
	i := -1
	if p != nil {
		i = slices.Index(*ps, p.model)
	}
	if i < 0 {
		return fmt.Errorf("kells: not a paragraph of the %s", what)
	}
	*ps = slices.Delete(*ps, i, i+1)
	return nil
}

// InsertParagraphBefore inserts a paragraph of text before at, a paragraph
// of the shape, at its level in content; and returns it, to be formatted.
// In text, "\t" is a tab, and "\n", "\r\n" or "\r" a line break. It fails
// when at is not a paragraph of the shape.
func (sh *Shape) InsertParagraphBefore(at *Paragraph, text string) (*Paragraph, error) {
	return insertParagraph(&sh.model.Paragraphs, at, text, 0, "shape")
}

// InsertParagraphAfter inserts a paragraph of text after at, a paragraph
// of the shape, as InsertParagraphBefore.
func (sh *Shape) InsertParagraphAfter(at *Paragraph, text string) (*Paragraph, error) {
	return insertParagraph(&sh.model.Paragraphs, at, text, 1, "shape")
}

// RemoveParagraph removes p from the shape. It fails when p is not a
// paragraph of the shape.
func (sh *Shape) RemoveParagraph(p *Paragraph) error {
	return removeParagraph(&sh.model.Paragraphs, p, "shape")
}

// InsertNotesParagraphBefore inserts a paragraph of text before at, a
// paragraph of the notes of the slide, and returns it, to be formatted. It
// fails when at is not a paragraph of the notes.
func (s *Slide) InsertNotesParagraphBefore(at *Paragraph, text string) (*Paragraph, error) {
	return insertParagraph(&s.model.Notes, at, text, 0, "notes")
}

// InsertNotesParagraphAfter inserts a paragraph of text after at, a
// paragraph of the notes of the slide, as InsertNotesParagraphBefore.
func (s *Slide) InsertNotesParagraphAfter(at *Paragraph, text string) (*Paragraph, error) {
	return insertParagraph(&s.model.Notes, at, text, 1, "notes")
}

// RemoveNotesParagraph removes p from the notes of the slide. It fails
// when p is not a paragraph of the notes.
func (s *Slide) RemoveNotesParagraph(p *Paragraph) error {
	return removeParagraph(&s.model.Notes, p, "notes")
}
