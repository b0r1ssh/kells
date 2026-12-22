// Package binx reads the little-endian values and the UTF-16 text of the
// binary formats, doc, ppt and xls, and writes the UTF-16 Office hashes
// passwords in. Every read is checked: out of its slice it gives 0, or
// nothing, so that a damaged file gives what it holds.
package binx

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var le = binary.LittleEndian

// U8 returns the byte at off of b.
func U8(b []byte, off int) uint8 {
	if off < 0 || off >= len(b) {
		return 0
	}
	return b[off]
}

// U16 returns the unsigned 16-bit integer at off of b.
func U16(b []byte, off int) uint16 {
	if off < 0 || off > len(b)-2 {
		return 0
	}
	return le.Uint16(b[off:])
}

// U32 returns the unsigned 32-bit integer at off of b.
func U32(b []byte, off int) uint32 {
	if off < 0 || off > len(b)-4 {
		return 0
	}
	return le.Uint32(b[off:])
}

// I16 returns the signed 16-bit integer at off of b.
func I16(b []byte, off int) int16 { return int16(U16(b, off)) }

// I32 returns the signed 32-bit integer at off of b.
func I32(b []byte, off int) int32 { return int32(U32(b, off)) }

// F64 returns the float of 64 bits at off of b.
func F64(b []byte, off int) float64 {
	if off < 0 || off > len(b)-8 {
		return 0
	}
	return math.Float64frombits(le.Uint64(b[off:]))
}

// Bytes returns the n bytes of b at off, those of them b holds; nil for
// none.
func Bytes(b []byte, off, n int) []byte {
	if off < 0 || n <= 0 || off >= len(b) {
		return nil
	}
	return b[off:min(len(b), off+n)]
}

// Units returns the 16-bit units of b, but an odd byte at its end.
func Units(b []byte) []uint16 {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	return u
}

// UTF16 returns the text of b in UTF-16 in little endian, but an odd byte
// at its end; a surrogate alone gives utf8.RuneError. A byte order mark
// is a character, U+FEFF, as the binary formats keep it.
func UTF16(b []byte) string {
	var s strings.Builder
	s.Grow(len(b) / 2)
	for i := 0; i+1 < len(b); i += 2 {
		r := rune(le.Uint16(b[i:]))
		if utf16.IsSurrogate(r) {
			// A pair, or a surrogate alone: utf8.RuneError.
			if r = utf16.DecodeRune(r, rune(U16(b, i+2))); r != utf8.RuneError {
				i += 2
			}
		}
		s.WriteRune(r)
	}
	return s.String()
}

// UTF16Z returns the text of b in UTF-16 in little endian, as UTF16 does,
// up to its first NUL.
func UTF16Z(b []byte) string {
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 && b[i+1] == 0 {
			return UTF16(b[:i])
		}
	}
	return UTF16(b)
}

// EncodeUTF16 returns s in UTF-16 in little endian, the bytes of s that
// are not UTF-8 as utf8.RuneError.
func EncodeUTF16(s string) []byte {
	b := make([]byte, 0, 2*len(s))
	for _, r := range s { // a byte that is not UTF-8 is utf8.RuneError
		if r1, r2 := utf16.EncodeRune(r); r1 != utf8.RuneError {
			b = le.AppendUint16(le.AppendUint16(b, uint16(r1)), uint16(r2))
			continue
		}
		b = le.AppendUint16(b, uint16(r))
	}
	return b
}
