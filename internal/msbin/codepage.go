package msbin

import (
	_ "embed" // the tables of the double-byte code pages
	"encoding/binary"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

//go:generate go run gen.go

// The code pages of Unicode, which property sets name like the others.
const (
	CodePageUTF16 = 1200
	CodePageUTF8  = 65001
)

// The characters of the pairs of bytes of the double-byte code pages, two
// bytes each in little endian, lead byte by lead byte from 0x81 to 0xFE,
// then trail byte by trail byte from 0x40 to 0xFE; 0 for a pair a code
// page leaves out.
var (
	//go:embed tables/cp932.bin
	pairs932 string
	//go:embed tables/cp936.bin
	pairs936 string
	//go:embed tables/cp949.bin
	pairs949 string
	//go:embed tables/cp950.bin
	pairs950 string
)

var pairsOf = map[int]string{932: pairs932, 936: pairs936, 949: pairs949, 950: pairs950}

// The pairs of the tables of pairsOf: a lead byte, then a trail byte.
const (
	firstLead, lastLead   = 0x81, 0xFE
	firstTrail, lastTrail = 0x40, 0xFE
	trails                = lastTrail - firstTrail + 1
)

// Decode returns the text of b in the code page of Windows cp: UTF-16 in
// little endian, UTF-8, Thai (874), Japanese (932), simplified Chinese
// (936), Korean (949), traditional Chinese (950), those of Europe and the
// Middle East (1250 to 1258) and Mac Roman (10000). Any other code page is
// read as Windows-1252, as is UTF-8 that is not valid. A byte a code page
// leaves out gives utf8.RuneError.
func Decode(b []byte, cp int) string {
	switch cp {
	case CodePageUTF16:
		return UTF16(b)
	case CodePageUTF8:
		if utf8.Valid(b) {
			return string(b)
		}
	}
	if single, ok := doubleBytes[cp]; ok {
		return decodeDouble(b, single, pairsOf[cp])
	}
	single, ok := singleBytes[cp]
	if !ok {
		single = singleBytes[1252]
	}
	var s strings.Builder
	s.Grow(len(b))
	for _, c := range b {
		if c < 0x80 {
			s.WriteByte(c)
		} else {
			s.WriteRune(rune(single[c-0x80]))
		}
	}
	return s.String()
}

// decodeDouble decodes b in a double-byte code page: single holds the
// characters of the bytes from 0x80, 0 for a lead byte, and pairs those of
// the pairs of bytes.
func decodeDouble(b []byte, single *[128]uint16, pairs string) string {
	var s strings.Builder
	s.Grow(len(b) * 3 / 2)
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c < 0x80:
			s.WriteByte(c)
			continue
		case single[c-0x80] != 0:
			s.WriteRune(rune(single[c-0x80]))
			continue
		}
		// A lead byte, which gives a character with the byte after it, or
		// utf8.RuneError alone, the byte after it read again.
		r := utf8.RuneError
		if i+1 < len(b) && b[i+1] >= firstTrail && b[i+1] <= lastTrail {
			at := 2 * ((int(c)-firstLead)*trails + int(b[i+1]) - firstTrail)
			if p := uint16(pairs[at]) | uint16(pairs[at+1])<<8; p != 0 {
				r = rune(p)
				i++
			}
		}
		s.WriteRune(r)
	}
	return s.String()
}

// UTF16 returns the text of b in UTF-16 in little endian, but an odd byte
// at its end; a surrogate alone gives utf8.RuneError.
func UTF16(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}
