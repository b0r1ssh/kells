package kells

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
)

// Layout is the layout of a slide: the placeholders it starts with, as in
// PowerPoint, whose text takes the formatting of the master.
type Layout int

// The layouts.
const (
	BlankLayout        Layout = iota // no placeholder, as AddSlide makes slides
	TitleLayout                      // a title and a subtitle, centered
	TitleContentLayout               // a title, and content of bulleted paragraphs
)

// String returns "blank", "title" or "title and content".
func (l Layout) String() string {
	switch l {
	case BlankLayout:
		return "blank"
	case TitleLayout:
		return "title"
	case TitleContentLayout:
		return "title and content"
	}
	return fmt.Sprintf("Layout(%d)", int(l))
}

// Placeholder is the role of a placeholder of a slide.
type Placeholder int

// The placeholders. A title has the font of the headings of the theme, 44
// points, 60 on a slide of the title layout; a subtitle 24 points,
// centered; content 28 points with bullets at its first level, smaller at
// the next ones.
const (
	NoPlaceholder Placeholder = iota // a shape of its own
	TitlePlaceholder
	SubtitlePlaceholder
	ContentPlaceholder
)

// String returns "no placeholder", "title", "subtitle" or "content".
func (ph Placeholder) String() string {
	switch ph {
	case NoPlaceholder:
		return "no placeholder"
	case TitlePlaceholder:
		return "title"
	case SubtitlePlaceholder:
		return "subtitle"
	case ContentPlaceholder:
		return "content"
	}
	return fmt.Sprintf("Placeholder(%d)", int(ph))
}

// AddSlideWithLayout adds a slide of layout l at the end of the
// presentation, with the empty placeholders of l, which office suites show
// with a prompt until they hold text. It fails for a layout kells does not
// know.
func (pres *Presentation) AddSlideWithLayout(l Layout) (*Slide, error) {
	if l < BlankLayout || l > TitleContentLayout {
		return nil, fmt.Errorf("kells: unknown %v", l)
	}
	s := pres.AddSlide()
	s.model.Layout = model.Layout(l)
	for _, ph := range s.model.Layout.Placeholders() {
		s.model.Shapes = append(s.model.Shapes, &model.Shape{
			Kind: model.TextBoxShape, Placeholder: ph, Frame: pres.model.PlaceholderFrame(s.model.Layout, ph),
		})
	}
	return s, nil
}

// Layout returns the layout of the slide.
func (s *Slide) Layout() Layout { return Layout(s.model.Layout) }

// Placeholder returns the placeholder ph of the slide, a text box to
// format or move, and false when its layout has none.
func (s *Slide) Placeholder(ph Placeholder) (*Shape, bool) {
	for _, sh := range s.model.Shapes {
		if sh.Placeholder != model.NoPlaceholder && sh.Placeholder == model.Placeholder(ph) {
			return &Shape{model: sh, in: &s.model.Shapes, pres: s.pres}, true
		}
	}
	return nil, false
}

// Placeholder returns the role of the shape in the layout of its slide,
// NoPlaceholder for a shape of its own.
func (sh *Shape) Placeholder() Placeholder { return Placeholder(sh.model.Placeholder) }

// setPlaceholder sets the text of placeholder ph to text, one paragraph per
// line.
func (s *Slide) setPlaceholder(ph Placeholder, text string) error {
	sh, ok := s.Placeholder(ph)
	if !ok {
		return fmt.Errorf("kells: a slide of the %v layout has no %v", s.Layout(), ph)
	}
	sh.model.Paragraphs = nil
	for line := range strings.SplitSeq(normalizeNewlines(text), "\n") {
		sh.model.Paragraphs = append(sh.model.Paragraphs, newParagraph(line))
	}
	return nil
}

// placeholderText returns the text of placeholder ph, one line per
// paragraph, and false when the slide has none.
func (s *Slide) placeholderText(ph Placeholder) (string, bool) {
	sh, ok := s.Placeholder(ph)
	if !ok {
		return "", false
	}
	lines := make([]string, len(sh.model.Paragraphs))
	for i, p := range sh.model.Paragraphs {
		lines[i] = p.Text()
	}
	return strings.Join(lines, "\n"), true
}

// SetTitle sets the text of the title of the slide, a line per paragraph.
// It fails for a slide whose layout has no title.
func (s *Slide) SetTitle(text string) error { return s.setPlaceholder(TitlePlaceholder, text) }

// Title returns the text of the title of the slide, and false for a slide
// whose layout has none.
func (s *Slide) Title() (string, bool) { return s.placeholderText(TitlePlaceholder) }

// SetSubtitle sets the text of the subtitle of the slide, a line per
// paragraph. It fails for a slide whose layout has no subtitle: one of
// the title layout has one.
func (s *Slide) SetSubtitle(text string) error { return s.setPlaceholder(SubtitlePlaceholder, text) }

// Subtitle returns the text of the subtitle of the slide, and false for a
// slide whose layout has none.
func (s *Slide) Subtitle() (string, bool) { return s.placeholderText(SubtitlePlaceholder) }

// AddContentParagraph adds a paragraph at the end of the content of the
// slide, at level 1, the first, to 9, each indented and smaller than the
// one before, with bullets; and returns it, to be formatted. It fails for
// a level out of 1 to 9, or a slide whose layout has no content: one of
// the title and content layout has some.
func (s *Slide) AddContentParagraph(text string, level int) (*Paragraph, error) {
	sh, ok := s.Placeholder(ContentPlaceholder)
	if !ok {
		return nil, fmt.Errorf("kells: a slide of the %v layout has no content", s.Layout())
	}
	if level < 1 || level > model.ListLevels {
		return nil, fmt.Errorf("kells: content level %d out of 1 to %d", level, model.ListLevels)
	}
	p := newParagraph(text)
	p.ListLevel = level - 1
	sh.model.Paragraphs = append(sh.model.Paragraphs, p)
	return wrapParagraph(p, nil), nil
}

// ContentParagraphs returns the paragraphs of the content of the slide, in
// order, none when its layout has no content.
func (s *Slide) ContentParagraphs() []*Paragraph {
	sh, ok := s.Placeholder(ContentPlaceholder)
	if !ok {
		return nil
	}
	return sh.Paragraphs()
}

// SetLevel sets the level of a paragraph of a slide, 1 to 9, which the
// content of slides shows indented and with bullets. It fails for a level
// out of 1 to 9, and for a paragraph of a document, which SetList makes an
// item of a list at a level.
func (p *Paragraph) SetLevel(level int) error {
	if p.doc != nil {
		return fmt.Errorf("kells: a paragraph of a document has no level but in a list")
	}
	if level < 1 || level > model.ListLevels {
		return fmt.Errorf("kells: level %d out of 1 to %d", level, model.ListLevels)
	}
	p.model.ListLevel = level - 1
	return nil
}

// Level returns the level of a paragraph of a slide, from 1, and of an item
// of a list of a document; 1 for another paragraph.
func (p *Paragraph) Level() int { return p.model.ListLevel + 1 }

// SetThemeFonts sets the fonts of the theme of the presentation: that of
// the headings, which titles use, and that of the body, which the rest of
// the text uses unless it sets its own. It fails for an empty font name,
// or one with control characters.
func (pres *Presentation) SetThemeFonts(headings, body string) error {
	for _, f := range []string{headings, body} {
		if strings.TrimSpace(f) == "" || strings.IndexFunc(f, unicode.IsControl) >= 0 {
			return fmt.Errorf("kells: theme font %q empty or with control characters", f)
		}
	}
	pres.model.HeadingFont, pres.model.BodyFont = headings, body
	return nil
}

// ThemeFonts returns the fonts of the theme of the presentation: Calibri
// Light for the headings and Calibri for the body, those of PowerPoint,
// when it does not set them.
func (pres *Presentation) ThemeFonts() (headings, body string) { return pres.model.ThemeFonts() }
