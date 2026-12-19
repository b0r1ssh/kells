package odf

import (
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
)

// Length writes a length of emu EMU in centimetres, to the micrometre, as
// ODF writes lengths: "2.54cm".
func Length(emu int64) string {
	cm := math.Round(float64(emu)/model.Centimeter*10000) / 10000
	return strconv.FormatFloat(cm, 'f', -1, 64) + "cm"
}
