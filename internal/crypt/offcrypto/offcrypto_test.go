package offcrypto

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/errs"
)

const maxSize = 1 << 30

// testPackage returns a ZIP archive with an entry of several segments, the
// last cut short.
func testPackage(t testing.TB) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "big.bin", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 3*segmentSize+77)
	rng := rand.New(rand.NewPCG(3, 4))
	for i := range big {
		big[i] = byte(rng.IntN(256))
	}
	if _, err := w.Write(big); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// randReader reads bytes from a seeded generator, for files encrypted the
// same on each run.
type randReader struct{ r *rand.Rand }

func (r randReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r.r.IntN(256))
	}
	return len(p), nil
}

// encrypted returns pkg encrypted with password and count hash iterations.
func encrypted(t testing.TB, pkg []byte, password string, count int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := encrypt(&b, pkg, password, randReader{rand.New(rand.NewPCG(5, 6))}, count); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func open(t testing.TB, b []byte) *cfb.Reader {
	t.Helper()
	f, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func stream(t testing.TB, f *cfb.Reader, name string) []byte {
	t.Helper()
	b, err := f.Root.Find(name).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAgile(t *testing.T) {
	t.Parallel()
	pkg := testPackage(t)
	const password = "pässwörd€😀"
	f := open(t, encrypted(t, pkg, password, 1000))
	if !IsEncrypted(f) {
		t.Fatal("IsEncrypted = false")
	}
	got, err := Decrypt(f, password, maxSize)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, pkg) {
		t.Fatal("the package decrypted differs")
	}
	for _, pw := range []string{"", "pässwörd€", "PÄSSWÖRD€😀"} {
		if _, err := Decrypt(f, pw, maxSize); !errors.Is(err, errs.ErrPassword) {
			t.Errorf("password %q: %v", pw, err)
		}
	}
	if _, err := Decrypt(f, password, int64(len(pkg))); !errors.Is(err, errs.ErrTooLarge) {
		t.Errorf("a package over the limit: %v", err)
	}

	// A bit flipped in the package fails its integrity check.
	in, err := parseInfo(stream(t, f, streamInfo))
	if err != nil {
		t.Fatal(err)
	}
	key, err := in.key(password)
	if err != nil {
		t.Fatal(err)
	}
	s := stream(t, f, streamPackage)
	s[100] ^= 1
	if _, err := in.decryptPackage(key, s); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("a package changed: %v", err)
	}
	s[100] ^= 1
	if _, err := in.decryptPackage(key, s[:len(s)-16]); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("a package cut short: %v", err)
	}
}

// Encrypt writes what Office writes: 100,000 hash iterations, the data
// spaces that name the transform.
func TestEncrypt(t *testing.T) {
	t.Parallel()
	pkg := testPackage(t)
	var b bytes.Buffer
	if err := Encrypt(&b, pkg, "kells"); err != nil {
		t.Fatal(err)
	}
	f := open(t, b.Bytes())
	if info := string(stream(t, f, streamInfo)); !strings.Contains(info, `spinCount="100000"`) || !strings.Contains(info, `hashAlgorithm="SHA512"`) {
		t.Errorf("EncryptionInfo: %s", info)
	}
	for _, path := range []string{"\x06DataSpaces/Version", "\x06DataSpaces/DataSpaceMap",
		"\x06DataSpaces/DataSpaceInfo/StrongEncryptionDataSpace",
		"\x06DataSpaces/TransformInfo/StrongEncryptionTransform/\x06Primary"} {
		if f.Root.Lookup(path) == nil {
			t.Errorf("no %q", path)
		}
	}
	if got, err := Decrypt(f, "kells", maxSize); err != nil || !bytes.Equal(got, pkg) {
		t.Errorf("Decrypt: %v", err)
	}
}

// A pptx file LibreOffice encrypted with Standard encryption and "kells".
func TestStandard(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/standard-kells.pptx")
	if err != nil {
		t.Fatal(err)
	}
	f := open(t, b)
	pkg, err := Decrypt(f, "kells", maxSize)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zr.Open("ppt/presentation.xml"); err != nil {
		t.Error(err)
	}
	if _, err := Decrypt(f, "kell", maxSize); !errors.Is(err, errs.ErrPassword) {
		t.Errorf("a wrong password: %v", err)
	}
}

// standardInfo builds the EncryptionInfo of Standard encryption with flags
// and algorithm alg, its verifier empty.
func standardInfo(flags, alg uint32, keyBits int) []byte {
	le := binary.LittleEndian
	b := []byte{3, 0, 2, 0}
	b = le.AppendUint32(b, flags)
	csp := []byte("M\x00\x00\x00") // "M" and its NUL, in UTF-16
	b = le.AppendUint32(b, uint32(32+len(csp)))
	for _, v := range []uint32{flags, 0, alg, algSHA1, uint32(keyBits), 0x18, 0, 0} {
		b = le.AppendUint32(b, v)
	}
	b = append(b, csp...)
	b = le.AppendUint32(b, 16)
	b = append(b, make([]byte, 32)...)
	b = le.AppendUint32(b, 20)
	return append(b, make([]byte, 32)...)
}

// agileInfoWith builds the EncryptionInfo of Agile encryption with attr
// on its key encryptor, its values empty.
func agileInfoWith(attr string) []byte {
	const p = `saltSize="16" blockSize="16" keyBits="256" hashSize="64" cipherAlgorithm="AES" cipherChaining="ChainingModeCBC" hashAlgorithm="SHA512" saltValue="AAAAAAAAAAAAAAAAAAAAAA=="`
	return append([]byte{4, 0, 4, 0, 0x40, 0, 0, 0}, `<encryption xmlns="http://schemas.microsoft.com/office/2006/encryption" xmlns:p="`+nsPassword+`">`+
		`<keyData `+p+`/><keyEncryptors><keyEncryptor uri="`+nsPassword+`"><p:encryptedKey `+p+` `+attr+
		` encryptedVerifierHashInput="" encryptedVerifierHashValue="" encryptedKeyValue=""/></keyEncryptor></keyEncryptors></encryption>`...)
}

func TestParseInfo(t *testing.T) {
	t.Parallel()
	if in, err := parseInfo(standardInfo(0x24, algAES128, 128)); err != nil || in.kind != standard || in.keyBits != 128 {
		t.Errorf("Standard: %+v, %v", in, err)
	}
	if in, err := parseInfo(agileInfoWith(`spinCount="100000"`)); err != nil || in.kind != agile || in.agile.spinCount != 100000 {
		t.Errorf("Agile: %+v, %v", in, err)
	}
	for name, b := range map[string][]byte{
		"extensible":         {4, 0, 3, 0, 0, 0, 0, 0},
		"version 9":          {9, 0, 9, 0, 0, 0, 0, 0},
		"RC4":                {1, 0, 1, 0, 0, 0, 0, 0},
		"external":           standardInfo(0x34, algAES128, 128),
		"RC4 of a CryptoAPI": standardInfo(0x04, 0x6801, 128),
		"SHA-256 of Standard": func() []byte {
			b := standardInfo(0x24, algAES128, 128)
			binary.LittleEndian.PutUint32(b[12+12:], 0x800C)
			return b
		}(),
		"certificate": append([]byte{4, 0, 4, 0, 0x40, 0, 0, 0}, `<encryption xmlns="http://schemas.microsoft.com/office/2006/encryption">`+
			`<keyData saltSize="16" blockSize="16" keyBits="256" hashSize="64" cipherAlgorithm="AES" cipherChaining="ChainingModeCBC" hashAlgorithm="SHA512" saltValue="AAAAAAAAAAAAAAAAAAAAAA=="/>`+
			`<keyEncryptors><keyEncryptor uri="http://schemas.microsoft.com/office/2006/keyEncryptor/certificate"/></keyEncryptors></encryption>`...),
		"DES": bytes.Replace(agileInfoWith(`spinCount="1"`), []byte(`"AES"`), []byte(`"DES"`), 1),
	} {
		if _, err := parseInfo(b); !errors.Is(err, errs.ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, b := range map[string][]byte{
		"short":         {1, 0},
		"bad XML":       append([]byte{4, 0, 4, 0, 0x40, 0, 0, 0}, "<encryption"...),
		"spin count":    agileInfoWith(`spinCount="10000001"`),
		"negative spin": agileInfoWith(`spinCount="-1"`),
		"key bits":      standardInfo(0x24, algAES128, 256),
		"no verifier":   standardInfo(0x24, algAES128, 128)[:60],
		"bad base64":    bytes.Replace(agileInfoWith(`spinCount="1"`), []byte(`saltValue="AAAAAAAAAAAAAAAAAAAAAA=="/>`), []byte(`saltValue="!"/>`), 1),
	} {
		if _, err := parseInfo(b); !errors.Is(err, errs.ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A container whose data spaces name a transform of rights management is
// refused, as is one without its encryption information.
func TestDecryptContainers(t *testing.T) {
	t.Parallel()
	build := func(add func(root *cfb.Storage) error) *cfb.Reader {
		root := cfb.NewRoot()
		if err := add(root); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if _, err := root.WriteTo(&b); err != nil {
			t.Fatal(err)
		}
		return open(t, b.Bytes())
	}
	irm := build(func(root *cfb.Storage) error {
		ds, err := root.AddStorage(dataSpaces)
		if err != nil {
			return err
		}
		ti, err := ds.AddStorage("TransformInfo")
		if err != nil {
			return err
		}
		if _, err := ti.AddStorage("DRMEncryptedTransform"); err != nil {
			return err
		}
		return root.AddStream(streamPackage, make([]byte, 8))
	})
	if _, err := Decrypt(irm, "x", maxSize); !errors.Is(err, errs.ErrUnsupported) {
		t.Errorf("rights management: %v", err)
	}
	bare := build(func(root *cfb.Storage) error { return root.AddStream(streamPackage, make([]byte, 8)) })
	if !IsEncrypted(bare) {
		t.Error("IsEncrypted = false")
	}
	if _, err := Decrypt(bare, "x", maxSize); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("no EncryptionInfo: %v", err)
	}
	if plain := build(func(root *cfb.Storage) error { return root.AddStream("WordDocument", make([]byte, 8)) }); IsEncrypted(plain) {
		t.Error("a Word document is encrypted")
	}
}

// FuzzDecrypt fuzzes the encryption information and the encrypted package
// of a file: they may not panic, whatever they hold.
func FuzzDecrypt(f *testing.F) {
	file := open(f, encrypted(f, testPackage(f), "kells", 1))
	f.Add(stream(f, file, streamInfo), stream(f, file, streamPackage))
	f.Add(standardInfo(0x24, algAES128, 128), make([]byte, 40))
	f.Fuzz(func(t *testing.T, info, pkg []byte) {
		in, err := parseInfo(info)
		if err != nil {
			return
		}
		if in.kind == agile && in.agile.spinCount <= 1000 {
			if key, err := in.key("kells"); err == nil {
				_, _ = in.decryptPackage(key, pkg)
			}
		}
		// The package, with a key of the right size, whatever the password.
		bits := in.keyBits
		if in.kind == agile {
			bits = in.agile.keyData.keyBits
		}
		_, _ = in.decryptPackage(make([]byte, bits/8), pkg)
	})
}
