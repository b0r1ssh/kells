package msbin

import (
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

func TestDecode(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		cp   int
		in   string
		want string
	}{
		{1250, "\x8e\x6c\x75\x9d\x6f\x75\xe8\x6b\xfd\x20\x6b\xf9\xf2", "Žluťoučký kůň"},
		{1251, "\xcf\xf0\xe8\xe2\xe5\xf2", "Привет"},
		{1252, "\x43\x61\x66\xe9\x20\x80", "Café €"},
		{1253, "\xc3\xe5\xe9\xdc", "Γειά"},
		{1254, "\xd0\xfc\xfe", "Ğüş"},
		{1255, "\xf9\xec\xe5\xed", "שלום"},
		{1256, "\xe3\xd1\xcd\xc8\xc7", "مرحبا"},
		{1257, "\xc0\xe8\xe6", "Ąčę"},
		{1258, "\xd0\xf5\x6e", "Đơn"},
		{874, "\xca\xc7\xd1\xca\xb4\xd5", "สวัสดี"},
		{932, "\x93\xfa\x96\x7b\x8c\xea\xb6\xc0\xb6\xc5", "日本語ｶﾀｶﾅ"}, // with katakana of one byte
		{936, "\xd6\xd0\xce\xc4", "中文"},
		{949, "\xc7\xd1\xb1\xb9\xbe\xee", "한국어"},
		{950, "\xa4\xa4\xa4\xe5", "中文"},
		{10000, "\x43\x61\x66\x8e", "Café"},
		{CodePageUTF8, "日本語", "日本語"},
		{CodePageUTF8, "\xe9t\xe9", "été"}, // not UTF-8: Windows-1252
		{CodePageUTF16, "Z\x00o\x00\xeb\x00\x3d\xd8\x00\xde", "Zoë😀"},
		{437, "\x82", "é"},                    // DOS
		{866, "\xaf", "п"},                    // DOS, Cyrillic
		{20866, "\xd0", "п"},                  // KOI8-R
		{28597, "\xe1", "α"},                  // ISO 8859-7
		{51932, "\xa4\xa2", "あ"},              // EUC-JP
		{54936, "\x81\x30\x81\x30", "\u0080"}, // GB18030, of four bytes
		{936, "\x80", "€"},
		{2, "\xe9", "é"}, // a code page kells does not know: Windows-1252
		{0, "\xe9", "é"},
		{1253, "a\xaab", "a\uFFFDb"},       // a byte the code page leaves out
		{932, "a\x82", "a\uFFFD"},          // a lead byte at the end
		{932, "\x82 \x82\xa0", "\uFFFD あ"}, // a lead byte before a byte that is no trail byte
		{932, "\x85\x40", "\uFFFD"},        // a pair the code page leaves out
		{936, "", ""},
	} {
		if got := Decode([]byte(tt.in), tt.cp); got != tt.want {
			t.Errorf("code page %d: %q decoded as %q, want %q", tt.cp, tt.in, got, tt.want)
		}
	}
}

func TestUTF16(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ in, want string }{
		{"", ""},
		{"a\x00b", "a"},              // an odd byte at the end
		{"\x3d\xd8a\x00", "\uFFFDa"}, // a surrogate alone
		{"\xff\xfea\x00", "\uFEFFa"}, // a byte order mark, which the text keeps
	} {
		if got := UTF16([]byte(tt.in)); got != tt.want {
			t.Errorf("%q decoded as %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, tt := range []struct{ in, want string }{
		{"a\x00b\x00\x00\x00c\x00", "ab"}, // up to the NUL
		{"a\x00\x00b\x00\x00", "a\u6200"}, // a NUL only of a whole code unit
		{"a\x00b", "a"},
	} {
		if got := UTF16Z([]byte(tt.in)); got != tt.want {
			t.Errorf("%q decoded to its NUL as %q, want %q", tt.in, got, tt.want)
		}
	}
	for _, tt := range []struct{ in, want string }{
		{"", ""},
		{"Zoë😀", "Z\x00o\x00\xeb\x00\x3d\xd8\x00\xde"},
		{"a\xffb", "a\x00\xfd\xffb\x00"}, // a byte that is not UTF-8
	} {
		if got := string(EncodeUTF16(tt.in)); got != tt.want {
			t.Errorf("%q encoded as % x, want % x", tt.in, got, tt.want)
		}
	}
}

// FuzzDecode fuzzes Decode: whatever the bytes and the code page, it gives
// UTF-8, a character for each byte of a single-byte code page.
func FuzzDecode(f *testing.F) {
	f.Add([]byte("\x93\xfa\x96\x7b\x82"), uint16(932))
	f.Add([]byte("Caf\xe9"), uint16(1252))
	f.Add([]byte("\x3d\xd8a\x00"), uint16(CodePageUTF16))
	f.Fuzz(func(t *testing.T, b []byte, cp uint16) {
		s := Decode(b, int(cp))
		if !utf8.ValidString(s) {
			t.Fatalf("code page %d: %q decoded as %q, not UTF-8", cp, b, s)
		}
		if singleByte(int(cp)) && utf8.RuneCountInString(s) != len(b) {
			t.Fatalf("code page %d: %d bytes decoded as %d characters", cp, len(b), utf8.RuneCountInString(s))
		}
	})
}

// singleByte reports whether Decode reads cp a character for each byte.
func singleByte(cp int) bool {
	if cp == CodePageUTF16 || cp == CodePageUTF8 {
		return false
	}
	e, ok := codePages[cp]
	_, single := e.(*charmap.Charmap)
	return !ok || single
}
