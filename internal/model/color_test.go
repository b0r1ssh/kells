package model

import "testing"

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
