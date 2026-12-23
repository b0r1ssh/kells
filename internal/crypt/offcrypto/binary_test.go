package offcrypto

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/errs"
)

var (
	testSalt     = []byte("0123456789abcdef")
	testVerifier = []byte("fedcba9876543210")
)

// cipherOf returns the cipher of block of k, and fails tb when k gives
// none.
func cipherOf(tb testing.TB, k *BinaryKey, block uint32) *rc4.Cipher {
	tb.Helper()
	c, err := k.Cipher(block)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

// rc4Header returns the encryption header of RC4 of password.
func rc4Header(tb testing.TB, password string) []byte {
	tb.Helper()
	k := &BinaryKey{bits: 128, base: rc4Base(testSalt, binx.EncodeUTF16(password)), plainProps: true}
	c := cipherOf(tb, k, 0)
	enc := make([]byte, 16+md5.Size)
	c.XORKeyStream(enc, append(append([]byte{}, testVerifier...), digest(md5.New, testVerifier)...))
	b := []byte{1, 0, 1, 0}
	b = append(b, testSalt...)
	return append(b, enc...)
}

// cryptoAPIHeader returns the encryption header of RC4 CryptoAPI of the
// password "kells", of keys of bits, its outer flags those given, and its
// key.
func cryptoAPIHeader(tb testing.TB, bits int, outer uint32) ([]byte, *BinaryKey) {
	tb.Helper()
	k := &BinaryKey{cryptoAPI: true, bits: bits, base: digest(sha1.New, testSalt, binx.EncodeUTF16("kells"))}
	c := cipherOf(tb, k, 0)
	enc := make([]byte, 16+sha1.Size)
	c.XORKeyStream(enc, append(append([]byte{}, testVerifier...), digest(sha1.New, testVerifier)...))
	le := binary.LittleEndian
	csp := binx.EncodeUTF16("Microsoft Enhanced Cryptographic Provider v1.0\x00")
	b := []byte{4, 0, 2, 0}
	b = le.AppendUint32(b, outer)
	b = le.AppendUint32(b, uint32(32+len(csp)))
	for _, v := range []uint32{flagCryptoAPI, 0, algRC4, algSHA1, uint32(bits), 1, 0, 0} {
		b = le.AppendUint32(b, v)
	}
	b = append(b, csp...)
	b = le.AppendUint32(b, 16)
	b = append(b, testSalt...)
	b = append(b, enc[:16]...)
	b = le.AppendUint32(b, sha1.Size)
	return append(b, enc[16:]...), k
}

func TestNewBinaryKey(t *testing.T) {
	t.Parallel()

	rc4 := rc4Header(t, "kells")
	api, _ := cryptoAPIHeader(t, 128, flagCryptoAPI)
	api40, _ := cryptoAPIHeader(t, 40, flagCryptoAPI|flagDocProps)
	for _, tt := range []struct {
		name   string
		header []byte
		plain  bool
	}{
		{"RC4", rc4, true},
		{"RC4 CryptoAPI", api, false},
		{"RC4 CryptoAPI of 40 bits, its properties plain", api40, true},
	} {
		k, err := NewBinaryKey(tt.header, "kells")
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if k.PlainProperties() != tt.plain {
			t.Errorf("%s: plain properties %v", tt.name, k.PlainProperties())
		}
		if _, err := NewBinaryKey(tt.header, "other"); !errors.Is(err, errs.ErrPassword) {
			t.Errorf("%s of another password: %v", tt.name, err)
		}
	}
	// The cipher of a block decrypts what that of the same block encrypts.
	k, _ := NewBinaryKey(api, "kells")
	plain := []byte("the text of a block")
	enc := make([]byte, len(plain))
	cipherOf(t, k, 7).XORKeyStream(enc, plain)
	cipherOf(t, k, 7).XORKeyStream(enc, enc)
	if !bytes.Equal(enc, plain) {
		t.Errorf("block 7 decrypted as %q", enc)
	}

	aes := bytes.Clone(api)
	binary.LittleEndian.PutUint32(aes[12:], flagCryptoAPI|flagAES)
	bad := bytes.Clone(api)
	binary.LittleEndian.PutUint32(bad[12+16:], 7) // 7 bits
	for _, tt := range []struct {
		name   string
		header []byte
		want   error
	}{
		{"cut", rc4[:3], errs.ErrCorrupt},
		{"cut RC4", rc4[:40], errs.ErrCorrupt},
		{"cut RC4 CryptoAPI", api[:11], errs.ErrCorrupt},
		{"header too long", append(api[:8:8], 0xFF, 0xFF, 0, 0), errs.ErrCorrupt},
		{"cut verifier", api[:len(api)-1], errs.ErrCorrupt},
		{"version 4.4", []byte{4, 0, 4, 0}, errs.ErrUnsupported},
		{"AES", aes, errs.ErrUnsupported},
		{"keys of 7 bits", bad, errs.ErrCorrupt},
	} {
		if _, err := NewBinaryKey(tt.header, "kells"); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}
}

// encryptSummary returns the EncryptedSummary stream of the two streams of
// properties, as Office writes it.
func encryptSummary(tb testing.TB, k *BinaryKey, summary, docSummary []byte) []byte {
	tb.Helper()
	le := binary.LittleEndian
	b := make([]byte, 8)
	desc := le.AppendUint32(nil, 2)
	for block, st := range []struct {
		name string
		data []byte
	}{{summaryInfo, summary}, {docSummaryInfo, docSummary}} {
		at := len(b)
		b = append(b, st.data...)
		cipherOf(tb, k, uint32(block)).XORKeyStream(b[at:], b[at:])
		name := utf16.Encode([]rune(st.name))
		desc = le.AppendUint32(desc, uint32(at))
		desc = le.AppendUint32(desc, uint32(len(st.data)))
		desc = le.AppendUint16(desc, uint16(block))
		desc = append(desc, byte(len(name)), 1)
		desc = le.AppendUint32(desc, 0)
		for _, c := range name {
			desc = le.AppendUint16(desc, c)
		}
		desc = le.AppendUint16(desc, 0)
	}
	at := len(b)
	b = append(b, desc...)
	cipherOf(tb, k, 0).XORKeyStream(b[at:], b[at:])
	le.PutUint32(b, uint32(at))
	le.PutUint32(b[4:], uint32(len(desc)))
	cipherOf(tb, k, 0).XORKeyStream(b[:8], b[:8])
	return b
}

func TestDecryptSummary(t *testing.T) {
	t.Parallel()

	_, k := cryptoAPIHeader(t, 128, flagCryptoAPI)
	b := encryptSummary(t, k, []byte("summary"), []byte("document summary"))
	si, dsi, err := k.DecryptSummary(b)
	if err != nil || string(si) != "summary" || string(dsi) != "document summary" {
		t.Errorf("decrypted %q, %q, %v", si, dsi, err)
	}
	for _, bad := range [][]byte{b[:4], b[:12], encryptSummary(t, k, nil, nil)[:20]} {
		if _, _, err := k.DecryptSummary(bad); !errors.Is(err, errs.ErrCorrupt) {
			t.Errorf("% x: %v", bad, err)
		}
	}
}

func TestXOR(t *testing.T) {
	t.Parallel()

	// The verifiers of Excel's protection of sheets, the same method.
	for pw, want := range map[string]uint16{"password": 0x83AF, "test": 0xCBEB} {
		if got := verifier1([]byte(pw)); got != want {
			t.Errorf("verifier of %q: %04X, want %04X", pw, got, want)
		}
	}
	verifier := uint32(xorKey([]byte("kells")))<<16 | uint32(verifier1([]byte("kells")))
	a, ok := WordXOR("kells", verifier)
	if !ok || a != wordXORArray([]byte("kells")) {
		t.Fatalf("array %x, %v", a, ok)
	}
	if _, ok := WordXOR("other", verifier); ok {
		t.Errorf("another password opens the file")
	}
	if _, ok := WordXOR("", verifier); ok {
		t.Errorf("no password opens the file")
	}
	// Deobfuscation obfuscates too, but the bytes 0 and those of the
	// array, which stay as they are.
	data := []byte{0, a[3], 'k', 'e', 'l', 'l', 's', 0x80}
	b := bytes.Clone(data)
	WordDeobfuscate(b, 3, a)
	if b[0] != 0 || b[1] != a[4]^a[3] && a[3] != a[4] {
		t.Errorf("obfuscated % x", b)
	}
	WordDeobfuscate(b, 3, a)
	if !bytes.Equal(b, data) {
		t.Errorf("back as % x, want % x", b, data)
	}
	// The single bytes of a password: at most 15, a character's high byte
	// when its low byte is 0, and in Windows-1252.
	pws := passwordBytes("a\u0100€" + "0123456789abcdef")
	if want := []byte{'a', 0x01, 0xAC, '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b'}; !bytes.Equal(pws[0], want) {
		t.Errorf("low or high bytes % x, want % x", pws[0], want)
	}
	if pws[1][1] != '?' || pws[1][2] != 0x80 || len(pws[1]) != 15 {
		t.Errorf("Windows-1252 bytes % x", pws[1])
	}
	if got := passwordBytes("\U0001F600"); got[0][0] != 0xFD {
		t.Errorf("a character past UTF-16 % x", got[0])
	}
}

// TestExcelXOR checks the obfuscation of workbooks of Excel with the
// FILEPASS record, the key and the verifier of the password "abc", of a
// file Excel saved, and records of it: each byte XORed with the array
// from the element of where its record ends, then turned left 3 bits.
func TestExcelXOR(t *testing.T) {
	t.Parallel()

	const key, verifier = 0x514A, 0xCC1A
	if got := xorKey([]byte("abc")); got != key {
		t.Errorf("key %04X, want %04X", got, key)
	}
	a, ok := ExcelXOR("abc", key, verifier)
	if !ok {
		t.Fatal("abc does not open the file")
	}
	deobfuscate := func(raw []byte, end int) []byte {
		out := make([]byte, len(raw))
		for i, b := range raw {
			v := b ^ a[(end+i)%16]
			out[i] = v<<3 | v>>5
		}
		return out
	}
	for _, tt := range []struct {
		raw  []byte
		end  int
		want []byte
		name string
	}{
		{[]byte{0xCC, 0xD7}, 36, []byte{0xB0, 0x04}, "CODEPAGE"},
		{[]byte{0x8B, 0x99, 0x9B, 0x75, 0x51, 0x10, 0x59, 0xD3, 0xDD, 0x74, 0x65, 0xA8, 0x7A, 0x2F, 0x05, 0x77, 0x9E, 0xD9}, 64,
			[]byte{0xF0, 0x00, 0x78, 0x00, 0x5C, 0x3A, 0x09, 0x24, 0x38, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x58, 0x02}, "WINDOW1"},
	} {
		if got := deobfuscate(tt.raw, tt.end); !bytes.Equal(got, tt.want) {
			t.Errorf("%s % x, want % x", tt.name, got, tt.want)
		}
	}
	for _, pw := range []string{"", "abd", "ABC"} {
		if _, ok := ExcelXOR(pw, key, verifier); ok {
			t.Errorf("%q opens the file", pw)
		}
	}
	// Passwords of every length: the array holds them, then the padding.
	for n := 1; n <= 15; n++ {
		pw := []byte("0123456789abcdef")[:n]
		if _, ok := ExcelXOR(string(pw), xorKey(pw), verifier1(pw)); !ok {
			t.Errorf("a password of %d characters does not open its file", n)
		}
	}
}

// FuzzBinary fuzzes the encryption headers and EncryptedSummary streams
// of binary files: reading them may not panic, whatever their bytes.
func FuzzBinary(f *testing.F) {
	rc4 := rc4Header(f, "kells")
	api, k := cryptoAPIHeader(f, 128, flagCryptoAPI)
	f.Add(rc4, []byte{})
	f.Add(api, encryptSummary(f, k, []byte("summary"), []byte("document summary")))
	f.Fuzz(func(t *testing.T, header, summary []byte) {
		if k, err := NewBinaryKey(header, "kells"); err == nil {
			_, _, _ = k.DecryptSummary(summary)
		}
		_, _ = WordXOR("kells", binary.LittleEndian.Uint32(append(bytes.Clone(header), 0, 0, 0, 0)))
	})
}

// summaryOf returns a stream of summary information whose title is title,
// in Windows-1252.
func summaryOf(title string) []byte {
	le := binary.LittleEndian
	b := le.AppendUint16(nil, 0xFFFE)
	b = le.AppendUint16(b, 0)
	b = le.AppendUint32(b, 0)
	b = append(b, make([]byte, 16)...)
	b = le.AppendUint32(b, 1)
	b = append(b, 0xE0, 0x85, 0x9F, 0xF2, 0xF9, 0x4F, 0x68, 0x10, 0xAB, 0x91, 0x08, 0x00, 0x2B, 0x27, 0xB3, 0xD9)
	b = le.AppendUint32(b, 48)
	text := append([]byte(title), 0)
	for len(text)%4 != 0 {
		text = append(text, 0)
	}
	values := le.AppendUint32(nil, 2) // the code page, VT_I2
	values = le.AppendUint32(values, 1252)
	values = le.AppendUint32(values, 0x1E) // the title, VT_LPSTR
	values = le.AppendUint32(values, uint32(len(title)+1))
	values = append(values, text...)
	sec := le.AppendUint32(nil, uint32(24+len(values)))
	sec = le.AppendUint32(sec, 2)
	sec = le.AppendUint32(sec, 1)
	sec = le.AppendUint32(sec, 24)
	sec = le.AppendUint32(sec, 2)
	sec = le.AppendUint32(sec, 32)
	return append(b, append(sec, values...)...)
}

// compoundOf returns the compound file of the streams, by their names.
func compoundOf(t *testing.T, streams map[string][]byte) *cfb.Reader {
	t.Helper()
	root := cfb.NewRoot()
	for _, name := range []string{summaryInfo, SummaryStream} {
		if b, ok := streams[name]; ok {
			if err := root.AddStream(name, b); err != nil {
				t.Fatal(err)
			}
		}
	}
	var b bytes.Buffer
	if _, err := root.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestBinaryMeta checks the properties of a binary file encrypted: those
// of its EncryptedSummary stream, unless they stay plain or it is damaged.
func TestBinaryMeta(t *testing.T) {
	t.Parallel()

	_, k := cryptoAPIHeader(t, 128, flagCryptoAPI)
	header, _ := cryptoAPIHeader(t, 128, flagCryptoAPI|flagDocProps)
	plain, err := NewBinaryKey(header, "kells")
	if err != nil {
		t.Fatal(err)
	}
	plainSummary := summaryOf("Plain")
	secret := map[string][]byte{summaryInfo: plainSummary, SummaryStream: encryptSummary(t, k, summaryOf("Secret"), nil)}
	for _, tt := range []struct {
		name    string
		key     *BinaryKey
		streams map[string][]byte
		want    string
	}{
		{"encrypted", k, secret, "Secret"},
		{"plain", plain, secret, "Plain"},
		{"no key", nil, secret, "Plain"},
		{"no EncryptedSummary", k, map[string][]byte{summaryInfo: plainSummary}, "Plain"},
		{"damaged", k, map[string][]byte{summaryInfo: plainSummary, SummaryStream: {1, 2, 3}}, "Plain"},
	} {
		if got := tt.key.Meta(compoundOf(t, tt.streams)).Title; got != tt.want {
			t.Errorf("%s: title %q, want %q", tt.name, got, tt.want)
		}
	}
}
