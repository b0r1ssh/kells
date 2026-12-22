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
