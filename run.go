package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// Run is a piece of the text of a paragraph, of one formatting. The
// formatting a run does not set comes from its paragraph and the defaults
// of the document.
type Run struct {
	paragraph *model.Paragraph
	index     int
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

// SetFont sets the font of the Latin, Greek and Cyrillic text of the run,
// such as "Arial".
func (r *Run) SetFont(name string) { r.model().Format.Font = name }

// SetEastAsianFont sets the font of the Chinese, Japanese and Korean text
// of the run, such as "MS Mincho".
func (r *Run) SetEastAsianFont(name string) { r.model().Format.EastAsianFont = name }

// SetComplexScriptFont sets the font of the text of the run in the scripts
// of complex layout, such as Arabic, Hebrew, Hindi or Thai.
func (r *Run) SetComplexScriptFont(name string) { r.model().Format.ComplexFont = name }

// SetSize sets the size of the font of the run, such as kells.Pt(12),
// from above 0 to 1638 points. Word keeps it to the half point.
func (r *Run) SetSize(size Length) error {
	if size <= 0 || size > Pt(1638) {
		return fmt.Errorf("kells: font size %v out of the range above 0 to 1638 points", size)
	}
	r.model().Format.Size = model.Some(int64(size))
	return nil
}

// SetBold makes the text of the run bold, or not bold.
func (r *Run) SetBold(on bool) { r.model().Format.Bold = model.Some(on) }

// SetItalic makes the text of the run italic, or not italic.
func (r *Run) SetItalic(on bool) { r.model().Format.Italic = model.Some(on) }

// SetStrikethrough draws a line through the text of the run, or none.
func (r *Run) SetStrikethrough(on bool) { r.model().Format.Strike = model.Some(on) }

// SetAllCaps shows the letters of the run as capitals, or as they are. The
// text keeps its case.
func (r *Run) SetAllCaps(on bool) { r.model().Format.Caps = model.Some(on) }

// SetSmallCaps shows the lowercase letters of the run as small capitals, or
// as they are. The text keeps its case.
func (r *Run) SetSmallCaps(on bool) { r.model().Format.SmallCaps = model.Some(on) }

// Underline is the kind of line under the text of a run.
type Underline int

// The kinds of underline. UnderlineNone removes one the run would inherit.
const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineThick
	UnderlineDotted
	UnderlineDashed
	UnderlineWavy
)

// SetUnderline draws a line of kind u under the text of the run.
func (r *Run) SetUnderline(u Underline) error {
	if u < UnderlineNone || u > UnderlineWavy {
		return fmt.Errorf("kells: unknown underline %d", u)
	}
	r.model().Format.Underline = model.Some(model.Underline(u))
	return nil
}

// SetColor sets the color of the text of the run.
func (r *Run) SetColor(c Color) { r.model().Format.Color = model.Some(model.Color(c.rgb())) }

// SetHighlight colors the background of the text of the run, as a
// highlighter does. Word highlights in its 16 colors; another color shades
// the text instead, which looks the same.
func (r *Run) SetHighlight(c Color) { r.model().Format.Highlight = model.Some(model.Color(c.rgb())) }

// SetSuperscript raises the text of the run above the line, smaller, or
// puts it back on the line.
func (r *Run) SetSuperscript(on bool) { r.setVertAlign(on, model.Superscript) }

// SetSubscript lowers the text of the run below the line, smaller, or puts
// it back on the line.
func (r *Run) SetSubscript(on bool) { r.setVertAlign(on, model.Subscript) }

func (r *Run) setVertAlign(on bool, v model.VertAlign) {
	if !on {
		v = model.Baseline
	}
	r.model().Format.VertAlign = model.Some(v)
}

// SetLetterSpacing widens the space between the characters of the run by
// spacing, or narrows it when spacing is negative; 0 keeps that of the
// font. It ranges from -1584 to 1584 points.
func (r *Run) SetLetterSpacing(spacing Length) error {
	if spacing < -Pt(1584) || spacing > Pt(1584) {
		return fmt.Errorf("kells: letter spacing %v out of the range of ±1584 points", spacing)
	}
	r.model().Format.LetterSpacing = model.Some(int64(spacing))
	return nil
}

// SetLanguage sets the language of the text of the run, which spelling
// and hyphenation follow: a BCP 47 tag such as "fr-FR", or "" for that of
// the document.
func (r *Run) SetLanguage(tag string) error {
	if tag != "" && !languageTag.MatchString(tag) {
		return fmt.Errorf("kells: language %q is not a BCP 47 tag, such as \"fr-FR\"", tag)
	}
	r.model().Format.Language = tag
	return nil
}
