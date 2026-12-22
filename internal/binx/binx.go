// Package binx reads the little-endian values and the UTF-16 text of the
// binary formats, doc, ppt and xls, and writes the UTF-16 Office hashes
// passwords in. Every read is checked: out of its slice it gives 0, or
// nothing, so that a damaged file gives what it holds.
package binx

import (
	"encoding/binary"
	"math"

	"golang.org/x/text/encoding/unicode"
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

// utf16LE is UTF-16 in little endian, as the binary formats write it: a
// byte order mark is a character, U+FEFF, as they keep it.
var utf16LE = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)

// UTF16 returns the text of b in UTF-16 in little endian, but an odd byte
// at its end; a surrogate alone gives utf8.RuneError.
func UTF16(b []byte) string {
	s, _ := utf16LE.NewDecoder().Bytes(b[:len(b)&^1]) // what it cannot decode gives utf8.RuneError, not an error
	return string(s)
}

// UTF16Z returns the text of b in UTF-16 in little endian, as UTF16 does,
// up to its first NUL.
func UTF16Z(b []byte) string {
	n := len(b) &^ 1
	for i := 0; i < n; i += 2 {
		if b[i] == 0 && b[i+1] == 0 {
			n = i
			break
		}
	}
	s, _ := utf16LE.NewDecoder().Bytes(b[:n])
	return string(s)
}

// EncodeUTF16 returns s in UTF-16 in little endian, the bytes of s that
// are not UTF-8 as utf8.RuneError.
func EncodeUTF16(s string) []byte {
	b, _ := utf16LE.NewEncoder().Bytes([]byte(s)) // it replaces, never fails
	return b
}
