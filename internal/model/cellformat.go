package model

import (
	"strings"
	"time"
)

// CellFormat is the formatting of a cell. It is comparable, so that the
// writers find the formats that repeat with a map. An Opt not set, an
// empty string or a side without border leaves the default.
type CellFormat struct {
	Font      string
	Size      Opt[int64] // EMU
	Bold      Opt[bool]
	Italic    Opt[bool]
	Strike    Opt[bool]
	Underline Opt[Underline]
	Color     Opt[Color] // of the text
	Fill      Opt[Color]

	Top, Bottom, Left, Right Border

	Align  Opt[Align]
	VAlign Opt[VAlign]
	Wrap   Opt[bool]

	NumFmt string // an Excel number format code, "" for General
}

// Run returns the text formatting of f.
func (f CellFormat) Run() RunFormat {
	return RunFormat{
		Font: f.Font, Size: f.Size, Bold: f.Bold, Italic: f.Italic, Strike: f.Strike,
		Underline: f.Underline, Color: f.Color,
	}
}

// SetRun makes r the text formatting of f, as far as that of a cell goes.
func (f *CellFormat) SetRun(r RunFormat) {
	f.Font, f.Size, f.Bold, f.Italic, f.Strike = r.Font, r.Size, r.Bold, r.Italic, r.Strike
	f.Underline, f.Color = r.Underline, r.Color
}

// BorderStyle is the line of a side of a cell.
type BorderStyle int

// The border styles. NoBorder leaves the side without line.
const (
	NoBorder BorderStyle = iota
	BorderThin
	BorderMedium
	BorderThick
	BorderDashed
	BorderDotted
	BorderDouble
)

// LineStyle returns the style of a border of a single line of width: thin
// up to a point, medium up to two, thick beyond. The bounds lie between the
// widths that office suites offer, 1, 1½, 2 and 2¼ points, which their files
// give rounded.
func LineStyle(width int64) BorderStyle {
	switch {
	case width < 5*Point/4:
		return BorderThin
	case width < 17*Point/8:
		return BorderMedium
	}
	return BorderThick
}

// Border is the line of a side of a cell, none when its Style is NoBorder.
type Border struct {
	Style BorderStyle
	Color Color
}

// Opt returns b as what a cell sets: not set without a line.
func (b Border) Opt() Opt[Border] { return Opt[Border]{Value: b, Set: b.Style != NoBorder} }

// VAlign is the vertical alignment of the content of a cell.
type VAlign int

// The vertical alignments.
const (
	VAlignTop VAlign = iota
	VAlignMiddle
	VAlignBottom
)

// The number formats kells shows dates with when their cells set none:
// ISO, the same in Excel and LibreOffice.
const (
	DateCode     = "yyyy-mm-dd"
	DateTimeCode = "yyyy-mm-dd hh:mm:ss"
)

// ISOCode returns the number format kells shows the date of c with when
// its format sets none: DateCode at midnight, DateTimeCode at another
// time, "" for a cell that holds no date.
func (c *Cell) ISOCode() string {
	switch {
	case c.Type != DateCell:
		return ""
	case c.Time.Equal(c.Time.Truncate(24 * time.Hour)):
		return DateCode
	}
	return DateTimeCode
}

// HasLines returns whether c holds a text of several lines. LibreOffice
// shows them whatever the format of c, and Excel as one unless it wraps.
func (c *Cell) HasLines() bool { return c.Type == TextCell && strings.Contains(c.Text, "\n") }
