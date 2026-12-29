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

// The colors of the palette of Excel 2007: those of its theme, lighter or
// darker by these parts.
func TestTint(t *testing.T) {
	t.Parallel()

	light, dark := []float64{0.7999816888943144, 0.5999938962981048, 0.3999755851924192, -0.249977111117893, -0.499984740745262}, []float64{-0.0499893185216834, -0.1499984740745262, -0.249977111117893, -0.3499862666707358, -0.499984740745262}
	for c, tt := range map[Color]struct {
		tints []float64
		want  []Color
	}{
		0xFFFFFF: {dark, []Color{0xF2F2F2, 0xD9D9D9, 0xBFBFBF, 0xA6A6A6, 0x808080}},
		0x000000: {[]float64{0.499984740745262, 0.34998626667073579, 0.249977111117893, 0.1499984740745262, 0.0499893185216834}, []Color{0x808080, 0x595959, 0x404040, 0x262626, 0x0D0D0D}},
		0xEEECE1: {[]float64{-0.0999786370433668, -0.249977111117893, -0.499984740745262, -0.749992370372631, -0.89999084444715716}, []Color{0xDDD9C4, 0xC4BD97, 0x948A54, 0x494529, 0x1D1B10}},
		0x1F497D: {light, []Color{0xC5D9F1, 0x8DB4E2, 0x538DD5, 0x16365C, 0x0F243E}},
		0x4F81BD: {light, []Color{0xDCE6F1, 0xB8CCE4, 0x95B3D7, 0x366092, 0x244062}},
		0xC0504D: {light, []Color{0xF2DCDB, 0xE6B8B7, 0xDA9694, 0x963634, 0x632523}},
		0x9BBB59: {light, []Color{0xEBF1DE, 0xD8E4BC, 0xC4D79B, 0x76933C, 0x4F6228}},
		0x8064A2: {light, []Color{0xE4DFEC, 0xCCC0DA, 0xB1A0C7, 0x60497A, 0x403151}},
		0x4BACC6: {light, []Color{0xDAEEF3, 0xB7DEE8, 0x92CDDC, 0x31869B, 0x215967}},
		0xF79646: {light, []Color{0xFDE9D9, 0xFCD5B4, 0xFABF8F, 0xE26B0A, 0x974706}},
	} {
		for i, tint := range tt.tints {
			if got := Tint(c, tint); got != tt.want[i] {
				t.Errorf("Tint(%s, %v) = %s, want %s", c.Hex(), tint, got.Hex(), tt.want[i].Hex())
			}
		}
	}
	for _, tt := range []struct {
		c    Color
		tint float64
		want Color
	}{{0x4F81BD, 0, 0x4F81BD}, {0x000000, 1, 0xFFFFFF}, {0xFF0010, 1, 0xFFFFFF}, {0xFFFFFF, -2, 0x000000}} { // past -1
		if got := Tint(tt.c, tt.tint); got != tt.want {
			t.Errorf("Tint(%s, %v) = %s, want %s", tt.c.Hex(), tt.tint, got.Hex(), tt.want.Hex())
		}
	}
	if got := Tint(0x123456, math.NaN()); got != 0x123456 {
		t.Errorf("Tint of NaN = %06X", uint32(got))
	}
	if got := Mix(0xFF0000, 0x0000FF, 0.5); got != 0x800080 {
		t.Errorf("Mix = %06X", uint32(got))
	}
}

// Two colors are near as long as the red, the green and the blue of each are
// no further apart than Excel rounds them.
func TestNear(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		c, to Color
		want  bool
	}{
		{0x4472C4, 0x4472C4, true},
		{0x4A6CCA, 0x4472C4, true},
		{0x4B72C4, 0x4472C4, false},
		{0x446BC4, 0x4472C4, false},
		{0x4472CB, 0x4472C4, false},
		{DefaultTheme.At(Accent1), 0x4472C4, true}, // whatever they are linked to
	} {
		if got := tt.c.Near(tt.to); got != tt.want {
			t.Errorf("%s is near %s: %t", tt.c.Hex(), tt.to.Hex(), got)
		}
	}
}

func TestAverage(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		colors []Color
		want   Color
	}{
		{nil, 0},
		{[]Color{0x123456}, 0x123456},
		{[]Color{0xFF0000, 0x0000FF}, 0x800080},
		{[]Color{0xFFFFFF, 0xFFFFFF, 0xFFFFFF}, 0xFFFFFF},
		{[]Color{0x000001, 0x000001, 0x000002}, 0x000001},
	} {
		if got := Average(tt.colors); got != tt.want {
			t.Errorf("average of %06X is %06X, want %06X", tt.colors, got, tt.want)
		}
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
