package model

// Opt is a value that a run or a paragraph may set, or leave to what it
// inherits. It is comparable, so that the writers can find the formats
// that repeat with a map.
type Opt[T comparable] struct {
	Value T
	Set   bool
}

// Some returns an Opt set to v.
func Some[T comparable](v T) Opt[T] { return Opt[T]{Value: v, Set: true} }

// Color is a color as 0xRRGGBB.
type Color uint32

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
}
