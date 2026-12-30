package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// runFormatting holds the setters and getters of the formatting of text,
// which runs and styles share.
type runFormatting struct {
	themed
	format   func() *model.RunFormat
	document bool // whether the text is that of a document, which hides text
}

// SetFont sets the font of the Latin, Greek and Cyrillic text of the text,
// such as "Arial".
func (f runFormatting) SetFont(name string) { f.format().Font = name }

// SetThemeFont gives the Latin, Greek and Cyrillic text of the text the font
// font of the theme of the file, which SetThemeFonts changes. It fails for a
// font of the theme kells does not know.
func (f runFormatting) SetThemeFont(font ThemeFont) error {
	name, err := font.name()
	if err == nil {
		f.format().Font = name
	}
	return err
}

// SetEastAsianFont sets the font of the Chinese, Japanese and Korean text
// of the text, such as "MS Mincho".
func (f runFormatting) SetEastAsianFont(name string) { f.format().EastAsianFont = name }

// SetComplexScriptFont sets the font of the text in the scripts
// of complex layout, such as Arabic, Hebrew, Hindi or Thai.
func (f runFormatting) SetComplexScriptFont(name string) { f.format().ComplexFont = name }

// SetSize sets the size of the font of the text, such as kells.Pt(12),
// from above 0 to 1638 points. Word keeps it to the half point.
func (f runFormatting) SetSize(size Length) error {
	if size <= 0 || size > Pt(1638) {
		return fmt.Errorf("kells: font size %v out of the range above 0 to 1638 points", size)
	}
	f.format().Size = model.Some(int64(size))
	return nil
}

// SetBold makes the text bold, or not bold.
func (f runFormatting) SetBold(on bool) { f.format().Bold = model.Some(on) }

// SetItalic makes the text italic, or not italic.
func (f runFormatting) SetItalic(on bool) { f.format().Italic = model.Some(on) }

// SetStrikethrough draws a line through the text, or none.
func (f runFormatting) SetStrikethrough(on bool) { f.format().Strike = model.Some(on) }

// SetAllCaps shows the letters of the text as capitals, or as they are. The
// text keeps its case.
func (f runFormatting) SetAllCaps(on bool) { f.format().Caps = model.Some(on) }

// SetSmallCaps shows the lowercase letters of the text as small capitals, or
// as they are. The text keeps its case.
func (f runFormatting) SetSmallCaps(on bool) { f.format().SmallCaps = model.Some(on) }

// Underline is the kind of line under the text of a run.
type Underline int

// The kinds of underline. UnderlineNone removes one the text would inherit.
const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineThick
	UnderlineDotted
	UnderlineDashed
	UnderlineWavy
)

// SetUnderline draws a line of kind u under the text.
func (f runFormatting) SetUnderline(u Underline) error {
	if u < UnderlineNone || u > UnderlineWavy {
		return fmt.Errorf("kells: unknown underline %d", u)
	}
	f.format().Underline = model.Some(model.Underline(u))
	return nil
}

// SetColor sets the color of the text.
func (f runFormatting) SetColor(c Color) { f.format().Color = model.Some(f.own(c)) }

// SetHighlight colors the background of the text, as a
// highlighter does. Word highlights in its 16 colors; another color shades
// the text instead, which looks the same.
func (f runFormatting) SetHighlight(c Color) { f.format().Highlight = model.Some(f.own(c)) }

// SetSuperscript raises the text above the line, smaller, or
// puts it back on the line.
func (f runFormatting) SetSuperscript(on bool) { f.setVertAlign(on, model.Superscript) }

// SetSubscript lowers the text below the line, smaller, or puts
// it back on the line.
func (f runFormatting) SetSubscript(on bool) { f.setVertAlign(on, model.Subscript) }

func (f runFormatting) setVertAlign(on bool, v model.VertAlign) {
	if !on {
		v = model.Baseline
	}
	f.format().VertAlign = model.Some(v)
}

// SetLetterSpacing widens the space between the characters of the text by
// spacing, or narrows it when spacing is negative; 0 keeps that of the
// font. It ranges from -1584 to 1584 points.
func (f runFormatting) SetLetterSpacing(spacing Length) error {
	if spacing < -maxMeasure || spacing > maxMeasure {
		return fmt.Errorf("kells: letter spacing %v out of the range of ±%g points", spacing, maxMeasure.Points())
	}
	f.format().LetterSpacing = model.Some(int64(spacing))
	return nil
}

// SetLanguage sets the language of the text, which spelling
// and hyphenation follow: a BCP 47 tag such as "fr-FR", or "" for that of
// the document.
func (f runFormatting) SetLanguage(tag string) error {
	if tag != "" && !languageTag.MatchString(tag) {
		return fmt.Errorf("kells: language %q is not a BCP 47 tag, such as \"fr-FR\"", tag)
	}
	f.format().Language = tag
	return nil
}

// SetHidden hides the text, or shows it whatever its styles say: office suites
// show hidden text on demand only, and leave no room for it. It fails for the
// text of slides and sheets, which their files do not hide.
func (f runFormatting) SetHidden(hidden bool) error {
	if !f.document {
		return fmt.Errorf("kells: hidden text out of a document")
	}
	f.format().Hidden = model.Some(hidden)
	return nil
}

// The getters below tell what a run or a style sets: a value, and whether
// it sets it (true) or leaves it to what it inherits from its styles and
// the defaults of the document (false, with the zero value). The fonts and
// the language are "" when inherited.

// Font returns the font of the Latin, Greek and Cyrillic text of the text, by
// its name: see ThemeFont.
func (f runFormatting) Font() string { return f.theme().Font(f.format().Font) }

// ThemeFont returns the font of the theme that Font names, and false when the
// text sets a font of its own or none.
func (f runFormatting) ThemeFont() (ThemeFont, bool) { return themeFontOf(f.format().Font) }

// EastAsianFont returns the font of the Chinese, Japanese and Korean text
// of the text.
func (f runFormatting) EastAsianFont() string { return f.theme().Font(f.format().EastAsianFont) }

// ComplexScriptFont returns the font of the text in the scripts
// of complex layout.
func (f runFormatting) ComplexScriptFont() string { return f.theme().Font(f.format().ComplexFont) }

// Language returns the language of the text, a BCP 47 tag.
func (f runFormatting) Language() string { return f.format().Language }

// Size returns the size of the font of the text.
func (f runFormatting) Size() (Length, bool) {
	s := f.format().Size
	return Length(s.Value), s.Set
}

// Bold returns whether the text is bold.
func (f runFormatting) Bold() (on, set bool) { return opt(f.format().Bold) }

// Italic returns whether the text is italic.
func (f runFormatting) Italic() (on, set bool) { return opt(f.format().Italic) }

// Strikethrough returns whether a line goes through the text.
func (f runFormatting) Strikethrough() (on, set bool) { return opt(f.format().Strike) }

// AllCaps returns whether the letters of the text show as capitals.
func (f runFormatting) AllCaps() (on, set bool) { return opt(f.format().Caps) }

// SmallCaps returns whether the lowercase letters of the text show as small
// capitals.
func (f runFormatting) SmallCaps() (on, set bool) { return opt(f.format().SmallCaps) }

// Underline returns the kind of line under the text.
func (f runFormatting) Underline() (Underline, bool) {
	u := f.format().Underline
	return Underline(u.Value), u.Set
}

// Color returns the color of the text.
func (f runFormatting) Color() (Color, bool) { return color(f.format().Color) }

// Highlight returns the color behind the text.
func (f runFormatting) Highlight() (Color, bool) { return color(f.format().Highlight) }

// Superscript returns whether the text is raised above the
// line. A run that sets subscript, or the line, sets it off.
func (f runFormatting) Superscript() (on, set bool) {
	v := f.format().VertAlign
	return v.Value == model.Superscript && v.Set, v.Set
}

// Subscript returns whether the text is lowered below the line.
// A run that sets superscript, or the line, sets it off.
func (f runFormatting) Subscript() (on, set bool) {
	v := f.format().VertAlign
	return v.Value == model.Subscript && v.Set, v.Set
}

// Hidden returns whether the text is hidden.
func (f runFormatting) Hidden() (hidden, set bool) { return opt(f.format().Hidden) }

// LetterSpacing returns how much the space between the characters of the
// run is widened, or narrowed when negative.
func (f runFormatting) LetterSpacing() (Length, bool) {
	s := f.format().LetterSpacing
	return Length(s.Value), s.Set
}

func opt(o model.Opt[bool]) (on, set bool) { return o.Value && o.Set, o.Set }

func color(o model.Opt[model.Color]) (Color, bool) {
	if !o.Set {
		return Color{}, false
	}
	return colorOf(o.Value), true
}

// paragraphFormatting holds the setters and getters of the formatting of
// paragraphs, which paragraphs and paragraph styles share.
type paragraphFormatting struct {
	format func() *model.ParagraphFormat
}

// Alignment is the alignment of the lines of a paragraph.
type Alignment int

// The alignments. In a right-to-left paragraph, AlignLeft and AlignRight
// stay on the left and on the right.
const (
	AlignLeft Alignment = iota
	AlignCenter
	AlignRight
	AlignJustify
)

// SetAlignment aligns the lines of the paragraph.
func (f paragraphFormatting) SetAlignment(a Alignment) error {
	if a < AlignLeft || a > AlignJustify {
		return fmt.Errorf("kells: unknown alignment %d", a)
	}
	f.format().Align = model.Some(model.Align(a))
	return nil
}

// SetIndentation sets the indents of the paragraph from the left and the
// right margins, and that of its first line from the others: a negative
// firstLine makes a hanging indent.
func (f paragraphFormatting) SetIndentation(left, right, firstLine Length) {
	pf := f.format()
	pf.IndentLeft = model.Some(int64(left))
	pf.IndentRight = model.Some(int64(right))
	pf.FirstLine = model.Some(int64(firstLine))
}

// SetSpacing sets the space before and after the paragraph.
func (f paragraphFormatting) SetSpacing(before, after Length) error {
	if before < 0 || after < 0 {
		return fmt.Errorf("kells: negative spacing %v before or %v after", before, after)
	}
	f.format().SpaceBefore = model.Some(int64(before))
	f.format().SpaceAfter = model.Some(int64(after))
	return nil
}

// SetLineSpacingMultiple spaces the lines of the paragraph by a multiple
// of single spacing, such as 1.5, above 0 and up to 132.
func (f paragraphFormatting) SetLineSpacingMultiple(multiple float64) error {
	if !(multiple > 0 && multiple <= 132) {
		return fmt.Errorf("kells: line spacing %v out of the range above 0 to 132 lines", multiple)
	}
	f.format().LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: multiple})
	return nil
}

// SetLineSpacingExact gives the lines of the paragraph the height height,
// whatever their content.
func (f paragraphFormatting) SetLineSpacingExact(height Length) error {
	return f.setLineHeight(model.LineExact, height)
}

// SetLineSpacingAtLeast gives the lines of the paragraph a height of
// height at least, more when their content needs it.
func (f paragraphFormatting) SetLineSpacingAtLeast(height Length) error {
	return f.setLineHeight(model.LineAtLeast, height)
}

func (f paragraphFormatting) setLineHeight(rule model.LineRule, height Length) error {
	if height <= 0 || height > maxMeasure {
		return fmt.Errorf("kells: line height %v out of the range above 0 to %g points", height, maxMeasure.Points())
	}
	f.format().LineSpacing = model.Some(model.LineSpacing{Rule: rule, Height: int64(height)})
	return nil
}

// SetRightToLeft lays the paragraph out from right to left, as Arabic and
// Hebrew are written, or from left to right.
func (f paragraphFormatting) SetRightToLeft(on bool) { f.format().RightToLeft = model.Some(on) }

// The getters below tell what a paragraph or a paragraph style sets, and
// whether it sets it (true) or leaves it to what it inherits (false, with
// zero values).

// Alignment returns the alignment of the lines of the paragraph.
func (f paragraphFormatting) Alignment() (Alignment, bool) {
	a := f.format().Align
	return Alignment(a.Value), a.Set
}

// Indentation returns the indents of the paragraph from the left and the
// right margins, and that of its first line, as SetIndentation sets them:
// set is true when the paragraph sets one of them at least, and the others
// are then 0.
func (f paragraphFormatting) Indentation() (left, right, firstLine Length, set bool) {
	pf := f.format()
	return Length(pf.IndentLeft.Value), Length(pf.IndentRight.Value), Length(pf.FirstLine.Value),
		pf.IndentLeft.Set || pf.IndentRight.Set || pf.FirstLine.Set
}

// Spacing returns the space before and after the paragraph, as SetSpacing
// sets them: set is true when the paragraph sets one of them at least, and
// the other is then 0.
func (f paragraphFormatting) Spacing() (before, after Length, set bool) {
	pf := f.format()
	return Length(pf.SpaceBefore.Value), Length(pf.SpaceAfter.Value), pf.SpaceBefore.Set || pf.SpaceAfter.Set
}

// LineSpacingRule says how the line spacing of a paragraph is measured.
type LineSpacingRule int

// The rules of line spacing, as the setters of Paragraph set them.
const (
	LineSpacingMultiple LineSpacingRule = iota // SetLineSpacingMultiple
	LineSpacingExact                           // SetLineSpacingExact
	LineSpacingAtLeast                         // SetLineSpacingAtLeast
)

// LineSpacing is the line spacing of a paragraph: a Multiple of single
// spacing, or a Height, exact or at least, as its Rule says.
type LineSpacing struct {
	Rule     LineSpacingRule
	Multiple float64 // for LineSpacingMultiple
	Height   Length  // for LineSpacingExact and LineSpacingAtLeast
}

// LineSpacing returns the line spacing of the paragraph.
func (f paragraphFormatting) LineSpacing() (LineSpacing, bool) {
	ls := f.format().LineSpacing
	if !ls.Set {
		return LineSpacing{}, false
	}
	return LineSpacing{Rule: LineSpacingRule(ls.Value.Rule), Multiple: ls.Value.Multiple, Height: Length(ls.Value.Height)}, true
}

// RightToLeft returns whether the paragraph is laid out from right to left.
func (f paragraphFormatting) RightToLeft() (on, set bool) { return opt(f.format().RightToLeft) }

// SetKeepWithNext keeps the paragraph on the same page as the next one, as
// headings do, or lets a page break come between them.
func (f paragraphFormatting) SetKeepWithNext(on bool) { f.format().KeepWithNext = model.Some(on) }

// SetKeepLinesTogether keeps the lines of the paragraph on one page, or
// lets a page break come among them.
func (f paragraphFormatting) SetKeepLinesTogether(on bool) { f.format().KeepTogether = model.Some(on) }

// KeepWithNext returns whether the paragraph stays on the page of the next
// one.
func (f paragraphFormatting) KeepWithNext() (on, set bool) { return opt(f.format().KeepWithNext) }

// KeepLinesTogether returns whether the lines of the paragraph stay on one
// page.
func (f paragraphFormatting) KeepLinesTogether() (on, set bool) { return opt(f.format().KeepTogether) }

// Break is what a paragraph of a document starts on.
type Break int

// The breaks before a paragraph.
const (
	NoBreak     Break = iota // where the text before it ends
	PageBreak                // a new page
	ColumnBreak              // a new column, or a new page from the last one
)

// String returns "no break", "page break" or "column break".
func (b Break) String() string {
	switch b {
	case NoBreak:
		return "no break"
	case PageBreak:
		return "page break"
	case ColumnBreak:
		return "column break"
	}
	return fmt.Sprintf("Break(%d)", int(b))
}

// SetBreakBefore starts the paragraph on a new page or column, or, with
// NoBreak, where the text before it ends, whatever its style says. Slides
// ignore it. In a docx file, a style starts its paragraphs on a new page,
// not on a new column. It fails for a break kells does not know.
func (f paragraphFormatting) SetBreakBefore(b Break) error {
	if b < NoBreak || b > ColumnBreak {
		return fmt.Errorf("kells: unknown %v", b)
	}
	f.format().BreakBefore = model.Some(model.Break(b))
	return nil
}

// BreakBefore returns what the paragraph starts on.
func (f paragraphFormatting) BreakBefore() (Break, bool) {
	b := f.format().BreakBefore
	return Break(b.Value), b.Set
}
