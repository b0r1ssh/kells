package binx

import (
	"testing"
	"unicode/utf16"
)

func TestReads(t *testing.T) {
	t.Parallel()

	b := []byte{0x01, 0x80, 0xFF, 0xFF, 0xFF, 0x7F, 0, 0, 0, 0, 0, 0, 0xF0, 0x3F}
	if U8(b, 1) != 0x80 || U8(b, 14) != 0 || U8(b, -1) != 0 {
		t.Error("U8")
	}
	if U16(b, 0) != 0x8001 || U16(b, 13) != 0 || U16(b, -1) != 0 || I16(b, 2) != -1 {
		t.Error("U16 or I16")
	}
	if U32(b, 2) != 0x7FFFFFFF || U32(b, 11) != 0 || I32(b, 1) != -128 {
		t.Errorf("U32 or I32: %x %d", U32(b, 2), I32(b, 1))
	}
	if F64(b, 6) != 1 || F64(b, 7) != 0 {
		t.Errorf("F64 %v", F64(b, 6))
	}
	if got := Bytes(b, 12, 9); len(got) != 2 || Bytes(b, 14, 1) != nil || Bytes(b, 0, 0) != nil || Bytes(b, -1, 2) != nil {
		t.Errorf("Bytes %v", got)
	}
	if got := Units([]byte{1, 0, 2, 0, 3}); len(got) != 2 || got[1] != 2 {
		t.Errorf("Units %v", got)
	}
}

func TestUTF16(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ in, want string }{
		{"", ""},
		{"a\x00b", "a"},                      // an odd byte at the end
		{"\x3d\xd8a\x00", "\uFFFDa"},         // a surrogate alone
		{"\xff\xfea\x00", "\uFEFFa"},         // a byte order mark, which the text keeps
		{"\x3d\xd8\x00\xde", "😀"},            // a pair
		{"\x30\xdf\x30\xdf", "\uFFFD\uFFFD"}, // two low surrogates, each alone
		{"a\x00\x3d\xd8", "a\uFFFD"},         // a high surrogate at the end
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

// FuzzUTF16 fuzzes the UTF-16 of binx against unicode/utf16: decoding
// gives the text utf16.Decode gives of the units, and encoding then
// decoding a string gives its characters, utf8.RuneError for a byte that
// is not UTF-8.
func FuzzUTF16(f *testing.F) {
	f.Add([]byte("\x3d\xd8a\x00\x00\xde\x3d\xd8\x00\xde\x30\xdf\x30\xdf\x3d\xd8"), "Zoë😀\xff\xed\xa0\x80")
	f.Fuzz(func(t *testing.T, b []byte, s string) {
		if got, want := UTF16(b), string(utf16.Decode(Units(b))); got != want {
			t.Fatalf("% x decoded as %q, want %q", b, got, want)
		}
		if got, want := UTF16(EncodeUTF16(s)), string([]rune(s)); got != want {
			t.Fatalf("%q encoded and decoded as %q, want %q", s, got, want)
		}
	})
}
