package kells

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// LayoutKind is the kind of a layout: the placeholders its slides start with, as in
// PowerPoint.
type LayoutKind int

// The kinds of layouts.
const (
	BlankLayout         LayoutKind = iota // no placeholder, as AddSlide makes slides
	TitleLayout                           // a title and a subtitle, centered
	TitleContentLayout                    // a title, and content of bulleted paragraphs
	TitleOnlyLayout                       // a title
	SectionHeaderLayout                   // a title and a text under it, for the first slide of a section
	TwoContentLayout                      // a title, and content side by side
	OtherLayout                           // other placeholders
)

// String returns "blank", "title", "title and content" and so on.
func (k LayoutKind) String() string {
	names := [...]string{"blank", "title", "title and content", "title only", "section header", "two content", "other"}
	if k < 0 || int(k) >= len(names) {
		return fmt.Sprintf("LayoutKind(%d)", int(k))
	}
	return names[k]
}

func (k LayoutKind) check() error {
	if k < BlankLayout || k > OtherLayout {
		return fmt.Errorf("kells: unknown %v", k)
	}
	return nil
}

// Placeholder is the role of a placeholder of a slide, of a layout or of a master.
type Placeholder int

// The placeholders. In the presentations kells makes, a title has the font of the
// headings of the theme, 44 points, 60 on a slide of the title layout; a subtitle 24
// points, centered; content 28 points with bullets at its first level, smaller at the
// next ones. A master has one of titles and one of content, which those of the other
// roles take after too, and may have those of the footer: the date, the footer and the
// slide number.
const (
	NoPlaceholder Placeholder = iota // a shape of its own
	TitlePlaceholder
	SubtitlePlaceholder
	ContentPlaceholder // text, or an object in its place
	TextPlaceholder    // text alone
	PicturePlaceholder
	TablePlaceholder
	ChartPlaceholder
	DiagramPlaceholder
	MediaPlaceholder // a sound or a video
	DatePlaceholder
	FooterPlaceholder
	NumberPlaceholder
)

// String returns "no placeholder", "title", "subtitle", "content" and so on.
func (ph Placeholder) String() string {
	names := [...]string{"no placeholder", "title", "subtitle", "content", "text", "picture", "table", "chart", "diagram",
		"media", "date", "footer", "slide number"}
	if ph < 0 || int(ph) >= len(names) {
		return fmt.Sprintf("Placeholder(%d)", int(ph))
	}
	return names[ph]
}

// Layout returns the first layout of kind of the first master of the presentation,
// which gets one when it has none: see Master.AddLayout. It fails for a kind kells
// does not know. Master.Layouts gives them all.
func (pres *Presentation) Layout(kind LayoutKind) (*Layout, error) {
	if err := kind.check(); err != nil {
		return nil, err
	}
	return wrapLayout(pres.model.Layout(model.LayoutKind(kind)), pres.model), nil
}

// AddSlideWithLayout adds a slide of the layout of kind that Layout returns at the end
// of the presentation, with its placeholders, empty, which office suites show with a
// prompt until they hold text. It fails for a kind kells does not know.
// Layout.AddSlide adds one of any layout.
func (pres *Presentation) AddSlideWithLayout(kind LayoutKind) (*Slide, error) {
	l, err := pres.Layout(kind)
	if err != nil {
		return nil, err
	}
	return l.AddSlide()
}

// Layout returns the layout of the slide.
func (s *Slide) Layout() *Layout {
	s.pres.Complete()
	return wrapLayout(s.model.Layout, s.pres)
}

// SetLayout gives the slide the layout l, of any master of its presentation, and its
// placeholders, as office suites change the layout of a slide: a placeholder of a role
// that l has keeps its text and goes where l puts it; one of another role becomes one
// that l has in its place, a subtitle content or content a subtitle; the others become
// text boxes that look the same, left out when empty; and those that the slide lacks
// are added, empty. The colors linked to the theme of the slide become those of the
// theme of l. It fails for a layout of another presentation, or one removed.
func (s *Slide) SetLayout(l *Layout) error {
	if l == nil || l.pres != s.pres {
		return fmt.Errorf("kells: a layout of another presentation")
	}
	if err := l.check(); err != nil {
		return err
	}
	s.pres.Complete()
	s.pres.SetLayout(s.model, l.model)
	return nil
}

// Placeholders returns the placeholders of the slide, of the layout or of the master,
// from back to front: those of its Shapes that have a role, Shape.Placeholder.
func (pg page) Placeholders() []*Shape {
	var placeholders []*Shape
	for _, sh := range *pg.shapes() {
		if sh.Placeholder != model.NoPlaceholder {
			placeholders = append(placeholders, pg.shape(sh))
		}
	}
	return placeholders
}

// Placeholder returns the first placeholder of the role ph, to format or to move, and
// false when the slide, the layout or the master has none.
func (pg page) Placeholder(ph Placeholder) (*Shape, bool) {
	for _, sh := range *pg.shapes() {
		if sh.Placeholder != model.NoPlaceholder && sh.Placeholder == model.Placeholder(ph) {
			return pg.shape(sh), true
		}
	}
	return nil, false
}

// Placeholder returns the role of the shape as a placeholder, NoPlaceholder for a
// shape of its own.
func (sh *Shape) Placeholder() Placeholder { return Placeholder(sh.model.Placeholder) }

// content returns the placeholder that holds the content of the slide: the first of
// its content, or else of its text, but for those that hold a picture or a table.
func (s *Slide) content() (*Shape, bool) {
	for _, role := range []Placeholder{ContentPlaceholder, TextPlaceholder} {
		for _, sh := range s.Placeholders() {
			if sh.Placeholder() == role && sh.Kind() == TextBox {
				return sh, true
			}
		}
	}
	return nil, false
}

// setPlaceholder sets the text of placeholder ph to text, one paragraph per
// line.
func (s *Slide) setPlaceholder(ph Placeholder, text string) error {
	sh, ok := s.Placeholder(ph)
	if !ok {
		return fmt.Errorf("kells: a slide of the layout %q without %v", s.Layout().Name(), ph)
	}
	sh.model.Paragraphs = textLines(text)
	return nil
}

// placeholderText returns the text of placeholder ph, one line per
// paragraph, and false when the slide has none.
func (s *Slide) placeholderText(ph Placeholder) (string, bool) {
	sh, ok := s.Placeholder(ph)
	if !ok {
		return "", false
	}
	return sh.Text(), true
}

// SetTitle sets the text of the title of the slide, a line per paragraph.
// It fails for a slide without title, as its layout has none.
func (s *Slide) SetTitle(text string) error { return s.setPlaceholder(TitlePlaceholder, text) }

// Title returns the text of the title of the slide, and false for a slide
// that has none.
func (s *Slide) Title() (string, bool) { return s.placeholderText(TitlePlaceholder) }

// SetSubtitle sets the text of the subtitle of the slide, a line per
// paragraph. It fails for a slide without subtitle: one of the title layout
// has one.
func (s *Slide) SetSubtitle(text string) error { return s.setPlaceholder(SubtitlePlaceholder, text) }

// Subtitle returns the text of the subtitle of the slide, and false for a
// slide that has none.
func (s *Slide) Subtitle() (string, bool) { return s.placeholderText(SubtitlePlaceholder) }

// AddContentParagraph adds a paragraph at the end of the content of the slide, that
// of its first placeholder of content, or else of text, which holds no picture nor
// table, at level 1, the first, to 9, each indented and smaller than the one before,
// with bullets; and returns it, to be formatted. It fails for a level out of 1 to 9,
// and a slide without content: one of the title and content layout has some.
func (s *Slide) AddContentParagraph(text string, level int) (*Paragraph, error) {
	sh, ok := s.content()
	if !ok {
		return nil, fmt.Errorf("kells: a slide of the layout %q without content", s.Layout().Name())
	}
	if level < 1 || level > model.ListLevels {
		return nil, fmt.Errorf("kells: content level %d out of 1 to %d", level, model.ListLevels)
	}
	p := newParagraph(text)
	p.ListLevel = level - 1
	sh.model.Paragraphs = append(sh.model.Paragraphs, p)
	return sh.paragraph(p), nil
}

// ContentParagraphs returns the paragraphs of the content of the slide, in
// order, none when it has no content.
func (s *Slide) ContentParagraphs() []*Paragraph {
	sh, ok := s.content()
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
	if l := p.model.Label; l != nil { // whose number is that of the level
		l.Text = strings.ReplaceAll(l.Text, "%"+strconv.Itoa(p.Level()), "%"+strconv.Itoa(level))
	}
	p.model.ListLevel = level - 1
	return nil
}

// Level returns the level of a paragraph of a slide, from 1, and of an item
// of a list of a document; 1 for another paragraph.
func (p *Paragraph) Level() int { return p.model.ListLevel + 1 }
