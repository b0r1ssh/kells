package model

import (
	"math"
	"strconv"
)

// The units of lengths, in EMU (English Metric Units), in which the model
// counts them all: each is a whole number of EMU.
const (
	Inch       = 914400
	Centimeter = 360000
	Millimeter = Centimeter / 10
	Point      = Inch / 72
	Pica       = 12 * Point
	Pixel      = Inch / 96 // as office suites show a picture without resolution

	// HalfPoint is the unit of the sizes of fonts in docx, Twip that of its
	// other lengths, and HundredthPoint that of the texts of DrawingML.
	HalfPoint      = Point / 2
	Twip           = Point / 20
	HundredthPoint = Point / 100
)

// Units are the units of the lengths that ODF and CSS write, by the names
// they give them, in EMU.
var Units = map[string]float64{"in": Inch, "cm": Centimeter, "mm": Millimeter, "pt": Point, "pc": Pica, "px": Pixel}

// FormatPoints returns a length of emu EMU in points, to the hundredth.
func FormatPoints(emu int64) string {
	return strconv.FormatFloat(math.Round(float64(emu)/HundredthPoint)/100, 'f', -1, 64)
}

// The limits of sheets, those of Excel, which measures columns in digits of
// the font of the workbook, 7 pixels wide for Calibri of 11 points.
const (
	MaxRows    = 1 << 20
	MaxColumns = 1 << 14 // up to column XFD
	DigitWidth = 7 * Pixel
	// The width of the columns and the height of the rows of no size of
	// their own, as Excel draws them for Calibri of 11 points.
	ExcelColumnWidth = 64 * Pixel
	ExcelRowHeight   = 15 * Point
	MaxColumnWidth   = 255 * DigitWidth
	MaxRowHeight     = 409 * Point
)

// IsExcelWidth reports whether w is the width Excel gives the columns that
// state none: 64 pixels, more or less 2 for other fonts.
func IsExcelWidth(w int64) bool { return w >= 62*Pixel && w <= 66*Pixel }
