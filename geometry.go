package kells

import (
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
)

// Length is a distance in EMU (English Metric Units), the unit of OOXML
// drawings: 914400 to the inch and 360000 to the centimetre, so that
// points, millimetres, centimetres and inches all convert to it exactly.
type Length int64

// EMU is one English Metric Unit.
const EMU Length = 1

// maxMeasure is the widest spacing or line that office suites take, 1584
// points.
const maxMeasure = Length(22 * model.Inch)

// Cm returns a length of v centimetres.
func Cm(v float64) Length { return Length(math.Round(v * model.Centimeter)) }

// Mm returns a length of v millimetres.
func Mm(v float64) Length { return Length(math.Round(v * model.Millimeter)) }

// Inch returns a length of v inches.
func Inch(v float64) Length { return Length(math.Round(v * model.Inch)) }

// Pt returns a length of v points, 72 to the inch.
func Pt(v float64) Length { return Length(math.Round(v * model.Point)) }

// Centimeters returns l in centimetres.
func (l Length) Centimeters() float64 { return float64(l) / model.Centimeter }

// Millimeters returns l in millimetres.
func (l Length) Millimeters() float64 { return float64(l) / model.Millimeter }

// Inches returns l in inches.
func (l Length) Inches() float64 { return float64(l) / model.Inch }

// Points returns l in points.
func (l Length) Points() float64 { return float64(l) / model.Point }

// String returns l in centimetres, to the micrometre: "2.54cm".
func (l Length) String() string {
	return strconv.FormatFloat(math.Round(l.Centimeters()*10000)/10000, 'f', -1, 64) + "cm"
}

// Rect is a position, from the top left corner, and a size.
type Rect struct {
	X, Y, Width, Height Length
}
