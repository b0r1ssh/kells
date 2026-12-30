package model

import (
	"cmp"
	"strconv"
	"strings"
)

// StyleKind is the kind of a named style.
type StyleKind int

// The kinds of styles.
const (
	ParagraphStyle StyleKind = iota + 1
	CharacterStyle
)

// Style is a named style of paragraphs or of text. It refers to other
// styles by their names.
type Style struct {
	Name    string
	Kind    StyleKind
	BasedOn string // the style it inherits from, "" for none
	Next    string // the style of the paragraph after one of this style, "" for this one
	Outline int    // the level of the headings of this style, 1 to 9; 0 for none
	// Paragraph and Run are the formats the style sets; a character style
	// sets no paragraph format.
	Paragraph ParagraphFormat
	Run       RunFormat
}

// Style returns the style of d called name, whatever the case, and of kind
// kind, nil when it has none.
func (d *Document) Style(name string, kind StyleKind) *Style {
	for _, s := range d.Styles {
		if s.Kind == kind && strings.EqualFold(s.Name, name) {
			return s
		}
	}
	return nil
}

// HasStyle reports whether d has a style called name, whatever the case and
// the kind: Word has one style of a name.
func (d *Document) HasStyle(name string) bool {
	return d.File.HasStyle(name) || d.Style(name, ParagraphStyle) != nil || d.Style(name, CharacterStyle) != nil
}

// StyleKey names a style of a document.
type StyleKey struct {
	Kind StyleKind
	Name string
}

// StyleIndex are the styles of a document by their kind and name.
type StyleIndex map[StyleKey]*Style

// IndexStyles returns the index of the styles of d, the first of those of
// the same name.
func (d *Document) IndexStyles() StyleIndex {
	index := make(StyleIndex, len(d.Styles))
	for _, s := range d.Styles {
		if k := (StyleKey{s.Kind, s.Name}); index[k] == nil {
			index[k] = s
		}
	}
	return index
}

// maxBasedOn is how many styles a style takes formats from through BasedOn,
// more than Word lets: a loop of them ends there.
const maxBasedOn = 50

// inherited returns what get finds in the style of index called name and of
// kind kind, or in the first of those it is based on that sets it.
func inherited[T comparable](index StyleIndex, kind StyleKind, name string, get func(s *Style) Opt[T]) Opt[T] {
	for range maxBasedOn {
		s := index[StyleKey{kind, name}]
		if s == nil {
			break
		}
		if v := get(s); v.Set {
			return v
		}
		name = s.BasedOn
	}
	return Opt[T]{}
}

// Formats returns the formats that the style of index called name and of kind
// kind sets, with what those it is based on do.
func (index StyleIndex) Formats(kind StyleKind, name string) (ParagraphFormat, RunFormat) {
	var paragraph ParagraphFormat
	var run RunFormat
	for range maxBasedOn {
		s := index[StyleKey{kind, name}]
		if s == nil {
			break
		}
		paragraph, run, name = s.Paragraph.Overlay(paragraph), s.Run.Overlay(run), s.BasedOn
	}
	return paragraph, run
}

// Hides reports whether r, a run of the paragraph p, is hidden: by its
// format, or else by its styles.
func (index StyleIndex) Hides(p *Paragraph, r *Run) bool {
	hidden := func(s *Style) Opt[bool] { return s.Run.Hidden }
	styled := inherited(index, ParagraphStyle, cmp.Or(p.Style, NormalStyle), hidden)
	return over(over(styled, inherited(index, CharacterStyle, r.Style, hidden)), r.Format.Hidden).Value
}

// OutlineLevel returns the heading level of the paragraph style called
// name, that of the style it is based on when it sets none, 0 when it is
// no heading.
func (d *Document) OutlineLevel(name string) int {
	for range len(d.Styles) + 1 { // a loop of BasedOn ends here
		s := d.Style(name, ParagraphStyle)
		if s == nil {
			return 0
		}
		if s.Outline > 0 {
			return s.Outline
		}
		name = s.BasedOn
	}
	return 0
}

// The names of the styles every document has, which Word and LibreOffice
// both build in.
const (
	NormalStyle   = "Normal"
	TitleStyle    = "Title"
	SubtitleStyle = "Subtitle"
)

// HeadingStyle returns the name of the style of the headings of level,
// from 1 to 9: "Heading 1".
func HeadingStyle(level int) string { return "Heading " + strconv.Itoa(level) }

// The defaults of a new document, the same in Word and LibreOffice: its text
// in the font of the body of its theme, Calibri, and 11 points, which
// LibreOffice shows with Carlito, of the same size; 6 points after each
// paragraph, and lines spaced by 1.1.
var (
	DocumentTheme = Theme{
		Colors: DefaultTheme.Colors,
		Fonts:  [ThemeFonts]string{HeadingFont: "Calibri", BodyFont: "Calibri"},
	}
	DefaultRun = RunFormat{
		Font: BodyFont.Name(), EastAsianFont: BodyFont.Name(), ComplexFont: BodyFont.Name(),
		Size: Some(int64(11 * Point)),
	}
	DefaultParagraph = ParagraphFormat{
		SpaceBefore: Some(int64(0)),
		SpaceAfter:  Some(int64(6 * Point)),
		LineSpacing: Some(LineSpacing{Rule: LineMultiple, Multiple: 1.1}),
	}
)

// BuiltinStyles returns the styles of a new document: Normal, Heading 1
// to 9, Title and Subtitle, of the font of the headings of its theme but the
// first and the last.
func BuiltinStyles() []*Style {
	heading := func(size int64) RunFormat {
		font := HeadingFont.Name()
		return RunFormat{Font: font, EastAsianFont: font, ComplexFont: font, Size: Some(size), Bold: Some(true)}
	}
	styles := []*Style{{Name: NormalStyle, Kind: ParagraphStyle}}
	for level := 1; level <= 9; level++ {
		size, before := int64(11*Point), int64(12*Point)
		switch level {
		case 1:
			size, before = 16*Point, 18*Point
		case 2:
			size = 14 * Point
		case 3:
			size = 12 * Point
		}
		h := &Style{
			Name: HeadingStyle(level), Kind: ParagraphStyle, BasedOn: NormalStyle, Next: NormalStyle, Outline: level,
			Paragraph: ParagraphFormat{
				SpaceBefore: Some(before), SpaceAfter: Some(int64(6 * Point)),
				KeepWithNext: Some(true), KeepTogether: Some(true),
			},
			Run: heading(size),
		}
		if level >= 4 && level%2 == 0 {
			h.Run.Italic = Some(true)
		}
		styles = append(styles, h)
	}
	return append(styles,
		&Style{
			Name: TitleStyle, Kind: ParagraphStyle, BasedOn: NormalStyle, Next: NormalStyle,
			Paragraph: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some(int64(12 * Point))},
			Run:       heading(28 * Point),
		},
		&Style{
			Name: SubtitleStyle, Kind: ParagraphStyle, BasedOn: NormalStyle, Next: NormalStyle,
			Paragraph: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some(int64(12 * Point))},
			Run: RunFormat{
				Size: Some(int64(15 * Point)), Color: Some(DefaultTheme.At(Text1).Changed(Lighter, Whole*35/100)),
			},
		},
	)
}
