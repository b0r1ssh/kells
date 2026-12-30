package model

// RunFormat is the direct character formatting of a run. An empty string
// or an Opt not set is inherited. A font is a name, or stands for one of the
// theme of the file: see ThemeFont.Name.
type RunFormat struct {
	Font          string // Latin, Greek and Cyrillic text
	EastAsianFont string // Chinese, Japanese and Korean text
	ComplexFont   string // Arabic, Hebrew, Hindi, Thai and the like
	Language      string // a BCP 47 tag

	Size          Opt[int64] // EMU
	Bold          Opt[bool]
	Italic        Opt[bool]
	Strike        Opt[bool]
	Caps          Opt[bool]
	SmallCaps     Opt[bool]
	Underline     Opt[Underline]
	Color         Opt[Color]
	Highlight     Opt[Color]
	VertAlign     Opt[VertAlign]
	LetterSpacing Opt[int64] // EMU, negative to narrow
	// Hidden hides the text of a document: that of slides and of sheets has
	// no such format.
	Hidden Opt[bool]
}

// Overlay returns f with what top sets in place of what f sets.
func (f RunFormat) Overlay(top RunFormat) RunFormat {
	str := func(base, over string) string {
		if over != "" {
			return over
		}
		return base
	}
	f.Font = str(f.Font, top.Font)
	f.EastAsianFont = str(f.EastAsianFont, top.EastAsianFont)
	f.ComplexFont = str(f.ComplexFont, top.ComplexFont)
	f.Language = str(f.Language, top.Language)
	f.Size = over(f.Size, top.Size)
	f.Bold = over(f.Bold, top.Bold)
	f.Italic = over(f.Italic, top.Italic)
	f.Strike = over(f.Strike, top.Strike)
	f.Caps = over(f.Caps, top.Caps)
	f.SmallCaps = over(f.SmallCaps, top.SmallCaps)
	f.Underline = over(f.Underline, top.Underline)
	f.Color = over(f.Color, top.Color)
	f.Highlight = over(f.Highlight, top.Highlight)
	f.VertAlign = over(f.VertAlign, top.VertAlign)
	f.LetterSpacing = over(f.LetterSpacing, top.LetterSpacing)
	f.Hidden = over(f.Hidden, top.Hidden)
	return f
}

// Minus returns f without what base sets alike.
func (f RunFormat) Minus(base RunFormat) RunFormat {
	str := func(s *string, base string) {
		if *s == base {
			*s = ""
		}
	}
	str(&f.Font, base.Font)
	str(&f.EastAsianFont, base.EastAsianFont)
	str(&f.ComplexFont, base.ComplexFont)
	str(&f.Language, base.Language)
	f.Size = minus(f.Size, base.Size)
	f.Bold = minus(f.Bold, base.Bold)
	f.Italic = minus(f.Italic, base.Italic)
	f.Strike = minus(f.Strike, base.Strike)
	f.Caps = minus(f.Caps, base.Caps)
	f.SmallCaps = minus(f.SmallCaps, base.SmallCaps)
	f.Underline = minus(f.Underline, base.Underline)
	f.Color = minus(f.Color, base.Color)
	f.Highlight = minus(f.Highlight, base.Highlight)
	f.VertAlign = minus(f.VertAlign, base.VertAlign)
	f.LetterSpacing = minus(f.LetterSpacing, base.LetterSpacing)
	f.Hidden = minus(f.Hidden, base.Hidden)
	return f
}

// Under returns what shows of f under top: what top does not set.
func (f RunFormat) Under(top RunFormat) RunFormat { return f.Overlay(top).Minus(top) }

// Underline is the kind of line under text.
type Underline int

// The kinds of underline. UnderlineNone removes an inherited one.
const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineThick
	UnderlineDotted
	UnderlineDashed
	UnderlineWavy
)

// VertAlign is the position of text relative to the line.
type VertAlign int

// The positions of text.
const (
	Baseline VertAlign = iota
	Superscript
	Subscript
)

// ParagraphFormat is the direct formatting of a paragraph. An Opt not set
// is inherited. Lengths are in EMU.
type ParagraphFormat struct {
	Align       Opt[Align]
	IndentLeft  Opt[int64]
	IndentRight Opt[int64]
	FirstLine   Opt[int64] // negative for a hanging indent
	SpaceBefore Opt[int64]
	SpaceAfter  Opt[int64]
	LineSpacing Opt[LineSpacing]
	RightToLeft Opt[bool]
	// KeepWithNext keeps the paragraph on the page of the next one, and
	// KeepTogether its lines on one page, as headings do.
	KeepWithNext Opt[bool]
	KeepTogether Opt[bool]
	// BreakBefore starts the paragraph on a new page or column.
	BreakBefore Opt[Break]
}

// Overlay returns f with what top sets in place of what f sets.
func (f ParagraphFormat) Overlay(top ParagraphFormat) ParagraphFormat {
	f.Align = over(f.Align, top.Align)
	f.IndentLeft = over(f.IndentLeft, top.IndentLeft)
	f.IndentRight = over(f.IndentRight, top.IndentRight)
	f.FirstLine = over(f.FirstLine, top.FirstLine)
	f.SpaceBefore = over(f.SpaceBefore, top.SpaceBefore)
	f.SpaceAfter = over(f.SpaceAfter, top.SpaceAfter)
	f.LineSpacing = over(f.LineSpacing, top.LineSpacing)
	f.BreakBefore = over(f.BreakBefore, top.BreakBefore)
	f.RightToLeft = over(f.RightToLeft, top.RightToLeft)
	f.KeepWithNext = over(f.KeepWithNext, top.KeepWithNext)
	f.KeepTogether = over(f.KeepTogether, top.KeepTogether)
	return f
}

// Minus returns f without what base sets alike.
func (f ParagraphFormat) Minus(base ParagraphFormat) ParagraphFormat {
	f.Align = minus(f.Align, base.Align)
	f.IndentLeft = minus(f.IndentLeft, base.IndentLeft)
	f.IndentRight = minus(f.IndentRight, base.IndentRight)
	f.FirstLine = minus(f.FirstLine, base.FirstLine)
	f.SpaceBefore = minus(f.SpaceBefore, base.SpaceBefore)
	f.SpaceAfter = minus(f.SpaceAfter, base.SpaceAfter)
	f.LineSpacing = minus(f.LineSpacing, base.LineSpacing)
	f.BreakBefore = minus(f.BreakBefore, base.BreakBefore)
	f.RightToLeft = minus(f.RightToLeft, base.RightToLeft)
	f.KeepWithNext = minus(f.KeepWithNext, base.KeepWithNext)
	f.KeepTogether = minus(f.KeepTogether, base.KeepTogether)
	return f
}

// Under returns what shows of f under top: what top does not set.
func (f ParagraphFormat) Under(top ParagraphFormat) ParagraphFormat {
	return f.Overlay(top).Minus(top)
}

// Align is the alignment of the lines of a paragraph.
type Align int

// The alignments.
const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
	AlignJustify
)

// LineRule says how the line spacing of a paragraph is measured.
type LineRule int

// The rules of line spacing.
const (
	LineMultiple LineRule = iota // a multiple of single spacing
	LineExact                    // a fixed height
	LineAtLeast                  // a minimum height
)

// LineSpacing is the line spacing of a paragraph: a Multiple of single
// spacing, or a Height in EMU, exact or at least.
type LineSpacing struct {
	Rule     LineRule
	Multiple float64
	Height   int64
}

// Break is what a paragraph starts on.
type Break uint8

// The breaks before a paragraph.
const (
	NoBreak     Break = iota // where the text before it ends
	PageBreak                // a new page
	ColumnBreak              // a new column, or a new page from the last one
)

// Unlike returns what f sets that def does not set alike, what def alone
// sets turned off: the font of a cell beside the default font of its
// workbook, or the text of a cell beside that of its table style.
func (f RunFormat) Unlike(def RunFormat) RunFormat {
	off := func(o *Opt[bool], def Opt[bool]) {
		if !o.Set && def.Value {
			*o = Some(false)
		}
	}
	off(&f.Bold, def.Bold)
	off(&f.Italic, def.Italic)
	off(&f.Strike, def.Strike)
	off(&f.Caps, def.Caps)
	off(&f.SmallCaps, def.SmallCaps)
	off(&f.Hidden, def.Hidden)
	if !f.Underline.Set && def.Underline.Value != UnderlineNone {
		f.Underline = Some(UnderlineNone)
	}
	if !f.Color.Set && def.Color.Value.RGB() != 0 {
		f.Color = Some[Color](0)
	}
	return f.Minus(def)
}
