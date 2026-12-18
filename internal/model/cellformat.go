package model

import "time"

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

// Border is the line of a side of a cell, none when its Style is NoBorder.
type Border struct {
	Style BorderStyle
	Color Color
}

// VAlign is the vertical alignment of the content of a cell.
type VAlign int

// The vertical alignments.
const (
	VAlignTop VAlign = iota
	VAlignMiddle
	VAlignBottom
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

// The number formats kells shows dates with when their cells set none:
// ISO, the same in Excel and LibreOffice.
const (
	DateCode     = "yyyy-mm-dd"
	DateTimeCode = "yyyy-mm-dd hh:mm:ss"
)

// Format returns format id of the cells of wb, the default one for 0.
func (wb *Workbook) Format(id uint32) CellFormat {
	if id == 0 {
		return CellFormat{}
	}
	return wb.Formats[id-1]
}

// FormatID returns the id of format f in wb, adding f to wb.Formats the
// first time; the default format is 0.
func (wb *Workbook) FormatID(f CellFormat) uint32 {
	if f == (CellFormat{}) {
		return 0
	}
	if wb.formatIDs == nil {
		wb.formatIDs = make(map[CellFormat]uint32, len(wb.Formats))
		for i, g := range wb.Formats {
			if _, ok := wb.formatIDs[g]; !ok {
				wb.formatIDs[g] = uint32(i + 1)
			}
		}
	}
	if id, ok := wb.formatIDs[f]; ok {
		return id
	}
	wb.Formats = append(wb.Formats, f)
	id := uint32(len(wb.Formats))
	wb.formatIDs[f] = id
	return id
}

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

// Shown returns the format c is shown with: its format in wb, a date that
// sets no number format shown as ISO. Two cells of the same Format and
// ISOCode are shown alike.
func (wb *Workbook) Shown(c *Cell) CellFormat {
	f := wb.Format(c.Format)
	if f.NumFmt == "" {
		f.NumFmt = c.ISOCode()
	}
	return f
}

// The font of the cells of a workbook that sets none, that of Excel.
const (
	DefaultCellFont = "Calibri"
	DefaultCellSize = 11 * 12700 // EMU
)

// SetFont makes f the text formatting of the cells of wb, leaving unset
// what is that of a workbook that sets none.
func (wb *Workbook) SetFont(f RunFormat) {
	if f.Font == DefaultCellFont {
		f.Font = ""
	}
	if f.Size.Value == DefaultCellSize {
		f.Size = Opt[int64]{}
	}
	off := func(o *Opt[bool]) {
		if !o.Value {
			*o = Opt[bool]{}
		}
	}
	off(&f.Bold)
	off(&f.Italic)
	off(&f.Strike)
	if f.Underline.Value == UnderlineNone {
		f.Underline = Opt[Underline]{}
	}
	if f.Color.Value == 0 {
		f.Color = Opt[Color]{}
	}
	wb.Font = RunFormat{Font: f.Font, Size: f.Size, Bold: f.Bold, Italic: f.Italic, Strike: f.Strike, Underline: f.Underline, Color: f.Color}
}

// CellText returns the text formatting f of a cell over that of the cells
// of wb: whole, its font and its size always set.
func (wb *Workbook) CellText(f RunFormat) RunFormat {
	d := wb.Font
	if f.Font == "" {
		f.Font = d.Font
	}
	if f.Font == "" {
		f.Font = DefaultCellFont
	}
	if !f.Size.Set {
		f.Size = d.Size
	}
	if !f.Size.Set {
		f.Size = Some[int64](DefaultCellSize)
	}
	if !f.Bold.Set {
		f.Bold = d.Bold
	}
	if !f.Italic.Set {
		f.Italic = d.Italic
	}
	if !f.Strike.Set {
		f.Strike = d.Strike
	}
	if !f.Underline.Set {
		f.Underline = d.Underline
	}
	if !f.Color.Set {
		f.Color = d.Color
	}
	return f
}
