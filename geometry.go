package kells

import (
	"math"
	"strconv"
)

// Length is a distance in EMU (English Metric Units), the unit of OOXML
// drawings: 914400 to the inch and 360000 to the centimetre, so that
// points, millimetres, centimetres and inches all convert to it exactly.
type Length int64

// EMU is one English Metric Unit.
const EMU Length = 1

// Cm returns a length of v centimetres.
func Cm(v float64) Length { return Length(math.Round(v * 360000)) }

// Mm returns a length of v millimetres.
func Mm(v float64) Length { return Length(math.Round(v * 36000)) }

// Inch returns a length of v inches.
func Inch(v float64) Length { return Length(math.Round(v * 914400)) }

// Pt returns a length of v points, 72 to the inch.
func Pt(v float64) Length { return Length(math.Round(v * 12700)) }

// Centimeters returns l in centimetres.
func (l Length) Centimeters() float64 { return float64(l) / 360000 }

// Millimeters returns l in millimetres.
func (l Length) Millimeters() float64 { return float64(l) / 36000 }

// Inches returns l in inches.
func (l Length) Inches() float64 { return float64(l) / 914400 }

// Points returns l in points.
func (l Length) Points() float64 { return float64(l) / 12700 }

// String returns l in centimetres, to the micrometre: "2.54cm".
func (l Length) String() string {
	return strconv.FormatFloat(math.Round(l.Centimeters()*10000)/10000, 'f', -1, 64) + "cm"
}

// Rect is a position, from the top left corner, and a size.
type Rect struct {
	X, Y, Width, Height Length
}
