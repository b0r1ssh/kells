package model

import (
	"strconv"
)

// Color is a color as 0xRRGGBB.
type Color uint32

// Hex returns c as RRGGBB, in hexadecimal digits.
func (c Color) Hex() string {
	const digits = "0123456789ABCDEF"
	var b [6]byte
	for i := 5; i >= 0; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

// ParseHex returns the color RRGGBB, in hexadecimal digits, and whether s is
// one.
func ParseHex(s string) (Color, bool) {
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	return Color(v), err == nil
}
