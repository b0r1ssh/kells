package model

import (
	"math"
	"testing"
)

func TestColorHex(t *testing.T) {
	t.Parallel()

	for _, want := range []string{"000000", "0A0B0C", "4472C4", "FFFFFF"} {
		c, ok := ParseHex(want)
		if !ok || c.Hex() != want {
			t.Errorf("%s read as %s, %v", want, c.Hex(), ok)
		}
	}
	if c, ok := ParseHex("a1b2c3"); !ok || c != 0xA1B2C3 {
		t.Errorf("a1b2c3 read as %06X, %v", uint32(c), ok)
	}
	for _, s := range []string{"", "auto", "FFF", "FF000000", "GG0000", "+12345", "#12345"} {
		if c, ok := ParseHex(s); ok {
			t.Errorf("%q read as %s", s, c.Hex())
		}
	}
}

func TestTint(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		c    Color
		tint float64
		want Color
	}{
		{0x4F81BD, 0, 0x4F81BD},
		// Accent 1, lighter by 40% and darker by 25%: within a unit of the
		// 95B3D7 and 366092 Excel shows.
		{0x4F81BD, 0.3999755851924192, 0x96B3D8},
		{0x4F81BD, -0.249977111117893, 0x376093},
		{0x808080, 0.5, 0xBFBFBF},
		{0x000000, 1, 0xFFFFFF},
		{0xFFFFFF, -2, 0x000000}, // past -1
	} {
		if got := Tint(tt.c, tt.tint); got != tt.want {
			t.Errorf("Tint(%06X, %v) = %06X, want %06X", uint32(tt.c), tt.tint, uint32(got), uint32(tt.want))
		}
	}
	if got := Tint(0x123456, math.NaN()); got != 0x123456 {
		t.Errorf("Tint of NaN = %06X", uint32(got))
	}
	if got := Mix(0xFF0000, 0x0000FF, 0.5); got != 0x800080 {
		t.Errorf("Mix = %06X", uint32(got))
	}
}

// TestAutoColor checks the color of a text that sets none on fills of each
// kind, those LibreOffice 26.8 gives on colors around where it changes.
func TestAutoColor(t *testing.T) {
	t.Parallel()

	const black, white = Color(0), Color(0xFFFFFF)
	fill := func(c Color) Filling { return Filling{HasFill: true, Fill: c} }
	for c, want := range map[Color]Color{
		0x000000: white, 0x9E9E9E: white, 0x9F9F9F: black, 0xFFFFFF: black, 0xFF0000: white, 0x0000FF: white,
		0x00FF00: black, 0xFF7400: white, 0xFF7800: black, 0x00B800: white, 0x9090FF: white, 0x9494FF: black,
		0x729FCE: white, 0x729FCF: black,
	} {
		if got := AutoColor(fill(c)); got != want {
			t.Errorf("on %s: %s, want %s", c.Hex(), got.Hex(), want.Hex())
		}
	}
	gradient := func(from, to Color) Filling {
		return Filling{HasFill: true, Fill: from, Gradient: &Gradient{Stops: []GradientStop{{Color: from}, {Position: 1, Color: to}}}}
	}
	pattern := func(p Pattern) Filling {
		return Filling{HasFill: true, Fill: black, Pattern: &PatternFill{Pattern: p, Foreground: black, Background: white}}
	}
	for name, f := range map[string]struct {
		fills []Filling
		want  Color
	}{
		"no fill":              {nil, black},
		"the page behind":      {[]Filling{{}, fill(0x101040)}, white},
		"not the page behind":  {[]Filling{fill(white), fill(0x101040)}, black},
		"dark to light":        {[]Filling{gradient(0x1F497D, white)}, black},
		"dark to dark":         {[]Filling{gradient(0x1F497D, 0x4472C4)}, white},
		"a pattern of dots":    {[]Filling{pattern(Percent5Pattern)}, black},
		"a pattern of a color": {[]Filling{pattern(Percent90Pattern)}, white},
		"half a dark fill":     {[]Filling{{HasFill: true, Fill: 0x202020, FillTransparency: 0.5}, fill(white)}, white},
		"less than half of it": {[]Filling{{HasFill: true, Fill: 0x202020, FillTransparency: 0.6}, fill(0x101040)}, black},
		"a picture":            {[]Filling{{HasFill: true, Fill: 0x729FCF, FillPicture: &PictureFill{}}}, white},
	} {
		if got := AutoColor(f.fills...); got != f.want {
			t.Errorf("%s: %s, want %s", name, got.Hex(), f.want.Hex())
		}
	}
}
