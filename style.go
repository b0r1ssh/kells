package kells

import (
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// StyleName is the name of a style of a document, as office suites show it:
// one every document has, such as StyleHeading1, or one a document defines,
// such as "Customer quote". Names are compared whatever their case.
type StyleName string

// The names of the paragraph styles that every document kells makes has,
// which Word and LibreOffice both build in. A document read has the styles
// its file defines, these most often among them. kells builds in no
// character style: AddCharacterStyle adds one.
const (
	StyleNormal   StyleName = "Normal" // the style of paragraphs that set none
	StyleTitle    StyleName = "Title"
	StyleSubtitle StyleName = "Subtitle"
	StyleHeading1 StyleName = "Heading 1"
	StyleHeading2 StyleName = "Heading 2"
	StyleHeading3 StyleName = "Heading 3"
	StyleHeading4 StyleName = "Heading 4"
	StyleHeading5 StyleName = "Heading 5"
	StyleHeading6 StyleName = "Heading 6"
	StyleHeading7 StyleName = "Heading 7"
	StyleHeading8 StyleName = "Heading 8"
	StyleHeading9 StyleName = "Heading 9"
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
		runFormatting:       runFormatting{themed: themed{file: &doc.File}, format: func() *model.RunFormat { return &s.Run }, document: true},
		doc:                 doc, model: s,
	}
}

func wrapCharacterStyle(s *model.Style, doc *model.Document) *CharacterStyle {
	return &CharacterStyle{
		runFormatting: runFormatting{themed: themed{file: &doc.File}, format: func() *model.RunFormat { return &s.Run }, document: true},
		doc:           doc, model: s,
	}
}

// Name returns the name of the style.
func (s *ParagraphStyle) Name() StyleName { return StyleName(s.model.Name) }

// Name returns the name of the style.
func (s *CharacterStyle) Name() StyleName { return StyleName(s.model.Name) }

// BasedOn returns the name of the style this one inherits from, "" for
// none.
func (s *ParagraphStyle) BasedOn() StyleName { return StyleName(s.model.BasedOn) }

// BasedOn returns the name of the style this one inherits from, "" for
// none.
func (s *CharacterStyle) BasedOn() StyleName { return StyleName(s.model.BasedOn) }

// SetBasedOn makes the style inherit what it does not set from the
// paragraph style called name, or, when name is "", from the defaults of
// the document alone. It fails when there is no such style, or when that
// style inherits from this one.
func (s *ParagraphStyle) SetBasedOn(name StyleName) error {
	return setBasedOn(s.doc, s.model, string(name))
}

// SetBasedOn makes the style inherit what it does not set from the
// character style called name, or, when name is "", from the paragraph.
// It fails when there is no such style, or when that style inherits from
// this one.
func (s *CharacterStyle) SetBasedOn(name StyleName) error {
	return setBasedOn(s.doc, s.model, string(name))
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
func (s *ParagraphStyle) NextStyle() StyleName {
	if s.model.Next == "" {
		return StyleName(s.model.Name)
	}
	return StyleName(s.model.Next)
}

// SetNextStyle sets the style of the paragraph that office suites add
// after one of this style, as headings are followed by Normal; "" stands
// for this style. It fails when there is no such paragraph style.
func (s *ParagraphStyle) SetNextStyle(name StyleName) error {
	if name == "" {
		s.model.Next = ""
		return nil
	}
	next := s.doc.Style(string(name), model.ParagraphStyle)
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
// over 9 as 9. A document read without this style gets that of a new
// document, and a style its file gives no level gets this one.
func (d *Document) AddHeading(text string, level int) *Paragraph {
	p := d.AddParagraph(text)
	p.model.Style = d.headingStyle(min(max(level, 1), 9)).Name
	return p
}

// headingStyle returns the style of the headings of level, 1 to 9, which it
// adds to a document read that lacks it, and makes one of headings when the
// file gives it no level.
func (d *Document) headingStyle(level int) *model.Style {
	name := model.HeadingStyle(level)
	s := d.model.Style(name, model.ParagraphStyle)
	if s == nil {
		s = model.BuiltinStyles()[level] // after Normal, the first
		d.model.Styles = append(d.model.Styles, s)
	}
	if d.model.OutlineLevel(name) == 0 {
		s.Outline = level
	}
	return s
}

// AddParagraphStyle adds a paragraph style called name, based on Normal,
// to the document. It fails when name is empty or holds a control
// character, or when the document has a style of that name, whatever the
// case.
func (d *Document) AddParagraphStyle(name StyleName) (*ParagraphStyle, error) {
	s, err := d.addStyle(string(name), model.ParagraphStyle)
	if err != nil {
		return nil, err
	}
	s.BasedOn = model.NormalStyle
	return wrapParagraphStyle(s, d.model), nil
}

// AddCharacterStyle adds a character style called name to the document.
// It fails when name is empty or holds a control character, or when the
// document has a style of that name, whatever the case.
func (d *Document) AddCharacterStyle(name StyleName) (*CharacterStyle, error) {
	s, err := d.addStyle(string(name), model.CharacterStyle)
	if err != nil {
		return nil, err
	}
	return wrapCharacterStyle(s, d.model), nil
}

func (d *Document) addStyle(name string, kind model.StyleKind) (*model.Style, error) {
	if err := checkNewStyle(d.model, name); err != nil {
		return nil, err
	}
	s := &model.Style{Name: name, Kind: kind}
	d.model.Styles = append(d.model.Styles, s)
	return s, nil
}

// checkNewStyle tells why m cannot take a style called name, nil when it
// can.
func checkNewStyle(m anyModel, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("kells: style without a name")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7F {
			return fmt.Errorf("kells: style name %q holds a control character", name)
		}
	}
	if m.HasStyle(name) {
		return fmt.Errorf("kells: there is a style %q already", name)
	}
	return nil
}

// ParagraphStyle returns the paragraph style called name, whatever the
// case, and whether the document has one.
func (d *Document) ParagraphStyle(name StyleName) (*ParagraphStyle, bool) {
	s := d.model.Style(string(name), model.ParagraphStyle)
	if s == nil {
		return nil, false
	}
	return wrapParagraphStyle(s, d.model), true
}

// CharacterStyle returns the character style called name, whatever the
// case, and whether the document has one.
func (d *Document) CharacterStyle(name StyleName) (*CharacterStyle, bool) {
	s := d.model.Style(string(name), model.CharacterStyle)
	if s == nil {
		return nil, false
	}
	return wrapCharacterStyle(s, d.model), true
}

// ParagraphStyles returns the paragraph styles of the document, Normal,
// Heading 1 to 9, Title and Subtitle first.
func (d *Document) ParagraphStyles() []*ParagraphStyle {
	var styles []*ParagraphStyle
	for _, s := range d.model.Styles {
		if s.Kind == model.ParagraphStyle {
			styles = append(styles, wrapParagraphStyle(s, d.model))
		}
	}
	return styles
}

// CharacterStyles returns the character styles of the document.
func (d *Document) CharacterStyles() []*CharacterStyle {
	var styles []*CharacterStyle
	for _, s := range d.model.Styles {
		if s.Kind == model.CharacterStyle {
			styles = append(styles, wrapCharacterStyle(s, d.model))
		}
	}
	return styles
}
