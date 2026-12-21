package kells

import (
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// The names of the paragraph styles that every document kells makes has,
// which Word and LibreOffice both build in, for Paragraph.SetStyle,
// Document.ParagraphStyle and the like. A document read has the styles its
// file defines, these most often among them. kells builds in no character
// style: AddCharacterStyle adds one.
const (
	StyleNormal   = "Normal" // the style of paragraphs that set none
	StyleTitle    = "Title"
	StyleSubtitle = "Subtitle"
	StyleHeading1 = "Heading 1"
	StyleHeading2 = "Heading 2"
	StyleHeading3 = "Heading 3"
	StyleHeading4 = "Heading 4"
	StyleHeading5 = "Heading 5"
	StyleHeading6 = "Heading 6"
	StyleHeading7 = "Heading 7"
	StyleHeading8 = "Heading 8"
	StyleHeading9 = "Heading 9"
)

// ParagraphStyle is a named style of paragraphs, such as Normal, Heading 1
// or one AddParagraphStyle adds: it has the setters and getters of both
// paragraph formatting (SetAlignment, SetSpacing...) and text formatting
// (SetFont, SetBold...), which its paragraphs inherit.
type ParagraphStyle struct {
	paragraphFormatting
	runFormatting
	doc   *model.Document
	model *model.Style
}

// CharacterStyle is a named style of text, which AddCharacterStyle adds: it
// has the setters and getters of text formatting (SetFont, SetBold...),
// which the runs of the style inherit.
type CharacterStyle struct {
	runFormatting
	doc   *model.Document
	model *model.Style
}

func wrapParagraphStyle(s *model.Style, doc *model.Document) *ParagraphStyle {
	return &ParagraphStyle{
		paragraphFormatting: paragraphFormatting{format: func() *model.ParagraphFormat { return &s.Paragraph }},
		runFormatting:       runFormatting{format: func() *model.RunFormat { return &s.Run }},
		doc:                 doc, model: s,
	}
}

func wrapCharacterStyle(s *model.Style, doc *model.Document) *CharacterStyle {
	return &CharacterStyle{
		runFormatting: runFormatting{format: func() *model.RunFormat { return &s.Run }},
		doc:           doc, model: s,
	}
}

// Name returns the name of the style.
func (s *ParagraphStyle) Name() string { return s.model.Name }

// Name returns the name of the style.
func (s *CharacterStyle) Name() string { return s.model.Name }

// BasedOn returns the name of the style this one inherits from, "" for
// none.
func (s *ParagraphStyle) BasedOn() string { return s.model.BasedOn }

// BasedOn returns the name of the style this one inherits from, "" for
// none.
func (s *CharacterStyle) BasedOn() string { return s.model.BasedOn }

// SetBasedOn makes the style inherit what it does not set from the
// paragraph style called name, or, when name is "", from the defaults of
// the document alone. It fails when there is no such style, or when that
// style inherits from this one.
func (s *ParagraphStyle) SetBasedOn(name string) error {
	return setBasedOn(s.doc, s.model, name)
}

// SetBasedOn makes the style inherit what it does not set from the
// character style called name, or, when name is "", from the paragraph.
// It fails when there is no such style, or when that style inherits from
// this one.
func (s *CharacterStyle) SetBasedOn(name string) error {
	return setBasedOn(s.doc, s.model, name)
}

func setBasedOn(doc *model.Document, s *model.Style, name string) error {
	if name == "" {
		s.BasedOn = ""
		return nil
	}
	base := doc.Style(name, s.Kind)
	if base == nil {
		return fmt.Errorf("kells: style %q: no style %q of its kind to base it on", s.Name, name)
	}
	b := base
	for range len(doc.Styles) { // no loop of BasedOn exists to run forever
		if b == s {
			return fmt.Errorf("kells: style %q: %q inherits from it", s.Name, name)
		}
		if b = doc.Style(b.BasedOn, s.Kind); b == nil {
			break
		}
	}
	s.BasedOn = base.Name
	return nil
}

// NextStyle returns the name of the style of the paragraph that office
// suites add after one of this style, when Enter is pressed at its end:
// the name of this style when it sets none.
func (s *ParagraphStyle) NextStyle() string {
	if s.model.Next == "" {
		return s.model.Name
	}
	return s.model.Next
}

// SetNextStyle sets the style of the paragraph that office suites add
// after one of this style, as headings are followed by Normal; "" stands
// for this style. It fails when there is no such paragraph style.
func (s *ParagraphStyle) SetNextStyle(name string) error {
	if name == "" {
		s.model.Next = ""
		return nil
	}
	next := s.doc.Style(name, model.ParagraphStyle)
	if next == nil {
		return fmt.Errorf("kells: style %q: no paragraph style %q", s.model.Name, name)
	}
	s.model.Next = next.Name
	return nil
}

// HeadingLevel returns the level of the paragraphs of the style as
// headings, 1 to 9, which the style sets or inherits; 0 when they are no
// headings.
func (s *ParagraphStyle) HeadingLevel() int { return s.doc.OutlineLevel(s.model.Name) }

// SetHeadingLevel makes the paragraphs of the style headings of level, 1
// to 9, which tables of contents and the navigation of office suites list;
// 0 leaves the level to the style it is based on.
func (s *ParagraphStyle) SetHeadingLevel(level int) error {
	if level < 0 || level > 9 {
		return fmt.Errorf("kells: style %q: heading level %d out of the range of 0 to 9", s.model.Name, level)
	}
	s.model.Outline = level
	return nil
}

// AddHeading adds a heading of text at the end of the document, of level 1
// to 9, of the style Heading 1 to Heading 9: a level under 1 counts as 1,
// over 9 as 9.
func (d *Document) AddHeading(text string, level int) *Paragraph {
	p := d.AddParagraph(text)
	p.model.Style = model.HeadingStyle(min(max(level, 1), 9))
	return p
}

// AddParagraphStyle adds a paragraph style called name, based on Normal,
// to the document. It fails when name is empty or holds a control
// character, or when the document has a style of that name, whatever the
// case.
func (d *Document) AddParagraphStyle(name string) (*ParagraphStyle, error) {
	s, err := d.addStyle(name, model.ParagraphStyle)
	if err != nil {
		return nil, err
	}
	s.BasedOn = model.NormalStyle
	return wrapParagraphStyle(s, &d.model), nil
}

// AddCharacterStyle adds a character style called name to the document.
// It fails when name is empty or holds a control character, or when the
// document has a style of that name, whatever the case.
func (d *Document) AddCharacterStyle(name string) (*CharacterStyle, error) {
	s, err := d.addStyle(name, model.CharacterStyle)
	if err != nil {
		return nil, err
	}
	return wrapCharacterStyle(s, &d.model), nil
}

func (d *Document) addStyle(name string, kind model.StyleKind) (*model.Style, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("kells: style without a name")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7F {
			return nil, fmt.Errorf("kells: style name %q holds a control character", name)
		}
	}
	if d.model.Style(name, model.ParagraphStyle) != nil || d.model.Style(name, model.CharacterStyle) != nil {
		return nil, fmt.Errorf("kells: the document has a style %q", name)
	}
	s := &model.Style{Name: name, Kind: kind}
	d.model.Styles = append(d.model.Styles, s)
	return s, nil
}

// ParagraphStyle returns the paragraph style called name, whatever the
// case, and whether the document has one.
func (d *Document) ParagraphStyle(name string) (*ParagraphStyle, bool) {
	s := d.model.Style(name, model.ParagraphStyle)
	if s == nil {
		return nil, false
	}
	return wrapParagraphStyle(s, &d.model), true
}

// CharacterStyle returns the character style called name, whatever the
// case, and whether the document has one.
func (d *Document) CharacterStyle(name string) (*CharacterStyle, bool) {
	s := d.model.Style(name, model.CharacterStyle)
	if s == nil {
		return nil, false
	}
	return wrapCharacterStyle(s, &d.model), true
}

// ParagraphStyles returns the paragraph styles of the document, Normal,
// Heading 1 to 9, Title and Subtitle first.
func (d *Document) ParagraphStyles() []*ParagraphStyle {
	var styles []*ParagraphStyle
	for _, s := range d.model.Styles {
		if s.Kind == model.ParagraphStyle {
			styles = append(styles, wrapParagraphStyle(s, &d.model))
		}
	}
	return styles
}

// CharacterStyles returns the character styles of the document.
func (d *Document) CharacterStyles() []*CharacterStyle {
	var styles []*CharacterStyle
	for _, s := range d.model.Styles {
		if s.Kind == model.CharacterStyle {
			styles = append(styles, wrapCharacterStyle(s, &d.model))
		}
	}
	return styles
}
