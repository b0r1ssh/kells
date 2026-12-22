package msbin

import (
	"testing"
	"unicode/utf8"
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
		{437, "\xe9", "é"}, // a code page kells does not know: Windows-1252
		{0, "\xe9", "é"},
		{1252, "a\x81b", "a\uFFFDb"},       // a byte the code page leaves out
		{932, "\x80", "\uFFFD"},            // the same, of a double-byte code page
		{932, "a\x82", "a\uFFFD"},          // a lead byte at the end
		{932, "\x82 \x82\xa0", "\uFFFD あ"}, // a lead byte before a byte that is no trail byte
		{932, "\x85\x40", "\uFFFD@"},       // a pair the code page leaves out: its trail byte read again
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
	} {
		if got := UTF16([]byte(tt.in)); got != tt.want {
			t.Errorf("%q decoded as %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestTables checks what Decode takes from the generated tables: no
// control nor ASCII character from 0x80, a pair for each lead byte and
// none for the other bytes.
func TestTables(t *testing.T) {
	t.Parallel()

	for cp, single := range singleBytes {
		for i, r := range single {
			if r < 0xA0 {
				t.Errorf("code page %d: byte %02X gives %U", cp, 0x80+i, r)
			}
		}
	}
	for cp, single := range doubleBytes {
		pairs := pairsOf[cp]
		if len(pairs) != 2*(lastLead-firstLead+1)*trails {
			t.Errorf("code page %d: %d bytes of pairs", cp, len(pairs))
			continue
		}
		for i, r := range single {
			c := 0x80 + i
			if r != 0 && r < 0xA0 {
				t.Errorf("code page %d: byte %02X gives %U", cp, c, r)
			}
			if c < firstLead || c > lastLead {
				if r == 0 {
					t.Errorf("code page %d: byte %02X leads no pair", cp, c)
				}
				continue
			}
			n := 0
			for trail := firstTrail; trail <= lastTrail; trail++ {
				at := 2 * ((c-firstLead)*trails + trail - firstTrail)
				p := rune(pairs[at]) | rune(pairs[at+1])<<8
				switch {
				case p != 0 && p < 0x80:
					t.Errorf("code page %d: pair %02X%02X gives %U", cp, c, trail, p)
				case p != 0:
					n++
				}
			}
			if (r == 0) != (n > 0) {
				t.Errorf("code page %d: byte %02X gives %U and leads %d pairs", cp, c, r, n)
			}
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
		if _, ok := singleBytes[int(cp)]; ok && utf8.RuneCountInString(s) != len(b) {
			t.Fatalf("code page %d: %d bytes decoded as %d characters", cp, len(b), utf8.RuneCountInString(s))
		}
	})
}
