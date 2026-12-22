package msbin

import (
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// The code pages of Unicode, which property sets name like the others.
const (
	CodePageUTF16 = 1200
	CodePageUTF8  = 65001
)

// codePages are the code pages of Windows Decode reads, by identifier,
// but those of Unicode.
var codePages = map[int]encoding.Encoding{
	// DOS.
	437: charmap.CodePage437,
	850: charmap.CodePage850,
	852: charmap.CodePage852,
	855: charmap.CodePage855,
	858: charmap.CodePage858,
	860: charmap.CodePage860,
	862: charmap.CodePage862,
	863: charmap.CodePage863,
	865: charmap.CodePage865,
	866: charmap.CodePage866,

	// Windows, and the double-byte ones of East Asia.
	874:  charmap.Windows874,
	932:  japanese.ShiftJIS,
	936:  simplifiedchinese.GBK,
	949:  korean.EUCKR, // with the extensions of Windows: Unified Hangul Code
	950:  traditionalchinese.Big5,
	1250: charmap.Windows1250,
	1251: charmap.Windows1251,
	1252: charmap.Windows1252,
	1253: charmap.Windows1253,
	1254: charmap.Windows1254,
	1255: charmap.Windows1255,
	1256: charmap.Windows1256,
	1257: charmap.Windows1257,
	1258: charmap.Windows1258,

	// Mac OS.
	10000: charmap.Macintosh,
	10007: charmap.MacintoshCyrillic,

	// ISO and others.
	20866: charmap.KOI8R,
	21866: charmap.KOI8U,
	28591: charmap.ISO8859_1,
	28592: charmap.ISO8859_2,
	28593: charmap.ISO8859_3,
	28594: charmap.ISO8859_4,
	28595: charmap.ISO8859_5,
	28596: charmap.ISO8859_6,
	28597: charmap.ISO8859_7,
	28598: charmap.ISO8859_8,
	28599: charmap.ISO8859_9,
	28603: charmap.ISO8859_13,
	28605: charmap.ISO8859_15,
	20932: japanese.EUCJP,
	51932: japanese.EUCJP,
	51949: korean.EUCKR,
	54936: simplifiedchinese.GB18030,
}

// Decode returns the text of b in the code page of Windows cp: UTF-16 in
// little endian, UTF-8, or one of codePages, such as Windows-1252, Shift
// JIS (932) or Big5 (950). Any other code page is read as Windows-1252, as
// is UTF-8 that is not valid. A byte a code page leaves out gives
// utf8.RuneError.
func Decode(b []byte, cp int) string {
	switch cp {
	case CodePageUTF16:
		return UTF16(b)
	case CodePageUTF8:
		if utf8.Valid(b) {
			return string(b)
		}
	}
	e, ok := codePages[cp]
	if !ok {
		e = charmap.Windows1252
	}
	s, _ := e.NewDecoder().Bytes(b) // what it cannot decode gives utf8.RuneError, not an error
	return string(s)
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
	b, _ := utf16LE.NewEncoder().Bytes([]byte(s)) // it replaces, never fails
	return b
}
