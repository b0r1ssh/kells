package ppt

import (
	"encoding/binary"
	"unicode/utf16"
)

var le = binary.LittleEndian

// The reads of little-endian integers, checked: out of b they give 0, so
// that a damaged file gives what it holds.

func u8(b []byte, off int) uint8 {
	if off < 0 || off >= len(b) {
		return 0
	}
	return b[off]
}

func u16(b []byte, off int) uint16 {
	if off < 0 || off > len(b)-2 {
		return 0
	}
	return le.Uint16(b[off:])
}

func u32(b []byte, off int) uint32 {
	if off < 0 || off > len(b)-4 {
		return 0
	}
	return le.Uint32(b[off:])
}

func i16(b []byte, off int) int16 { return int16(u16(b, off)) }
func i32(b []byte, off int) int32 { return int32(u32(b, off)) }

// units returns the little-endian UTF-16 code units of b.
func units(b []byte) []uint16 {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	return u
}

// utf16String returns the little-endian UTF-16 text of b, up to its first
// NUL.
func utf16String(b []byte) string {
	u := units(b)
	for i, c := range u {
		if c == 0 {
			u = u[:i]
			break
		}
	}
	return string(utf16.Decode(u))
}
