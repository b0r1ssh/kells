package model

// RunFormat is the direct character formatting of a run. An empty string
// or an Opt not set is inherited.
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
	return f
}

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
// workbook.
func (f RunFormat) Unlike(def RunFormat) RunFormat {
	off := func(o *Opt[bool], def Opt[bool]) {
		if !o.Set && def.Value {
			*o = Some(false)
		}
	}
	off(&f.Bold, def.Bold)
	off(&f.Italic, def.Italic)
	off(&f.Strike, def.Strike)
	if !f.Underline.Set && def.Underline.Value != UnderlineNone {
		f.Underline = Some(UnderlineNone)
	}
	if !f.Color.Set && def.Color.Value != 0 {
		f.Color = Some[Color](0)
	}
	if f.Font == def.Font {
		f.Font = ""
	}
	if f.Size == def.Size {
		f.Size = Opt[int64]{}
	}
	if f.Bold == def.Bold {
		f.Bold = Opt[bool]{}
	}
	if f.Italic == def.Italic {
		f.Italic = Opt[bool]{}
	}
	if f.Strike == def.Strike {
		f.Strike = Opt[bool]{}
	}
	if f.Underline == def.Underline {
		f.Underline = Opt[Underline]{}
	}
	if f.Color == def.Color {
		f.Color = Opt[Color]{}
	}
	return f
}
