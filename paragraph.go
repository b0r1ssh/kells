package kells

import (
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Paragraph is a paragraph of text, of a document or of a text box.
type Paragraph struct {
	model *model.Paragraph
}

// Text returns the text of the paragraph, with its tabs ("\t") and line
// breaks ("\n").
func (p *Paragraph) Text() string { return p.model.Text() }

// AddText adds a run of text at the end of the paragraph, and returns it
// to be formatted. In text, "\t" is a tab, and "\n", "\r\n" or "\r" a
// line break.
func (p *Paragraph) AddText(text string) *Run {
	p.model.Runs = append(p.model.Runs, model.Run{Text: normalizeNewlines(text)})
	return &Run{paragraph: p.model, index: len(p.model.Runs) - 1}
}

// linkColor is the color Word and LibreOffice give hyperlinks.
var linkColor = RGB(0x05, 0x63, 0xC1)

// AddLink adds a run of text at the end of the paragraph that is a
// hyperlink to target, a URL or a path relative to the file. It is shown
// as office suites show links, blue and underlined, which the setters of
// the run change. An empty target adds text without a hyperlink.
func (p *Paragraph) AddLink(text, target string) *Run {
	r := p.AddText(text)
	if target != "" {
		r.SetLink(target)
		r.SetColor(linkColor)
		r.SetUnderline(UnderlineSingle)
	}
	return r
}

// Runs returns the runs of the paragraph, in order.
func (p *Paragraph) Runs() []*Run {
	runs := make([]*Run, len(p.model.Runs))
	for i := range p.model.Runs {
		runs[i] = &Run{paragraph: p.model, index: i}
	}
	return runs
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
func (p *Paragraph) SetAlignment(a Alignment) error {
	if a < AlignLeft || a > AlignJustify {
		return fmt.Errorf("kells: unknown alignment %d", a)
	}
	p.model.Format.Align = model.Some(model.Align(a))
	return nil
}

// SetIndentation sets the indents of the paragraph from the left and the
// right margins, and that of its first line from the others: a negative
// firstLine makes a hanging indent.
func (p *Paragraph) SetIndentation(left, right, firstLine Length) {
	f := &p.model.Format
	f.IndentLeft = model.Some(int64(left))
	f.IndentRight = model.Some(int64(right))
	f.FirstLine = model.Some(int64(firstLine))
}

// SetSpacing sets the space before and after the paragraph.
func (p *Paragraph) SetSpacing(before, after Length) error {
	if before < 0 || after < 0 {
		return fmt.Errorf("kells: negative spacing %v before or %v after", before, after)
	}
	p.model.Format.SpaceBefore = model.Some(int64(before))
	p.model.Format.SpaceAfter = model.Some(int64(after))
	return nil
}

// SetLineSpacingMultiple spaces the lines of the paragraph by a multiple
// of single spacing, such as 1.5, above 0 and up to 132.
func (p *Paragraph) SetLineSpacingMultiple(multiple float64) error {
	if !(multiple > 0 && multiple <= 132) {
		return fmt.Errorf("kells: line spacing %v out of the range above 0 to 132 lines", multiple)
	}
	p.model.Format.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: multiple})
	return nil
}

// SetLineSpacingExact gives the lines of the paragraph the height height,
// whatever their content.
func (p *Paragraph) SetLineSpacingExact(height Length) error {
	return p.setLineHeight(model.LineExact, height)
}

// SetLineSpacingAtLeast gives the lines of the paragraph a height of
// height at least, more when their content needs it.
func (p *Paragraph) SetLineSpacingAtLeast(height Length) error {
	return p.setLineHeight(model.LineAtLeast, height)
}

func (p *Paragraph) setLineHeight(rule model.LineRule, height Length) error {
	if height <= 0 || height > Pt(1584) {
		return fmt.Errorf("kells: line height %v out of the range above 0 to 1584 points", height)
	}
	p.model.Format.LineSpacing = model.Some(model.LineSpacing{Rule: rule, Height: int64(height)})
	return nil
}

// SetRightToLeft lays the paragraph out from right to left, as Arabic and
// Hebrew are written, or from left to right.
func (p *Paragraph) SetRightToLeft(on bool) { p.model.Format.RightToLeft = model.Some(on) }

// newParagraph returns a paragraph of text, in which "\t" is a tab and
// "\n", "\r\n" or "\r" a line break.
func newParagraph(text string) *model.Paragraph {
	text = normalizeNewlines(text)
	if text == "" {
		return &model.Paragraph{}
	}
	return &model.Paragraph{Runs: []model.Run{{Text: text}}}
}

// normalizeNewlines turns the line breaks of text into "\n".
func normalizeNewlines(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// The getters below tell what the paragraph sets, and whether it sets it
// (true) or leaves it to what it inherits (false, with zero values).

// Alignment returns the alignment of the lines of the paragraph.
func (p *Paragraph) Alignment() (Alignment, bool) {
	a := p.model.Format.Align
	return Alignment(a.Value), a.Set
}

// Indentation returns the indents of the paragraph from the left and the
// right margins, and that of its first line, as SetIndentation sets them:
// set is true when the paragraph sets one of them at least, and the others
// are then 0.
func (p *Paragraph) Indentation() (left, right, firstLine Length, set bool) {
	f := p.model.Format
	return Length(f.IndentLeft.Value), Length(f.IndentRight.Value), Length(f.FirstLine.Value),
		f.IndentLeft.Set || f.IndentRight.Set || f.FirstLine.Set
}

// Spacing returns the space before and after the paragraph, as SetSpacing
// sets them: set is true when the paragraph sets one of them at least, and
// the other is then 0.
func (p *Paragraph) Spacing() (before, after Length, set bool) {
	f := p.model.Format
	return Length(f.SpaceBefore.Value), Length(f.SpaceAfter.Value), f.SpaceBefore.Set || f.SpaceAfter.Set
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
func (p *Paragraph) LineSpacing() (LineSpacing, bool) {
	ls := p.model.Format.LineSpacing
	if !ls.Set {
		return LineSpacing{}, false
	}
	return LineSpacing{Rule: LineSpacingRule(ls.Value.Rule), Multiple: ls.Value.Multiple, Height: Length(ls.Value.Height)}, true
}

// RightToLeft returns whether the paragraph is laid out from right to left.
func (p *Paragraph) RightToLeft() (on, set bool) { return opt(p.model.Format.RightToLeft) }
