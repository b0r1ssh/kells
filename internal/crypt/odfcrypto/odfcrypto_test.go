package odfcrypto

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/zipx"
)

func reader(t testing.TB, b []byte) *zipx.Reader {
	t.Helper()
	zr, err := zipx.NewReader(bytes.NewReader(b), int64(len(b)), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func partText(t testing.TB, zr *zipx.Reader, name string) string {
	t.Helper()
	b, err := zr.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Presentations LibreOffice 26.8 saved with a password, in each of the
// ways it encrypts.
func TestLibreOfficeFiles(t *testing.T) {
	t.Parallel()
	for _, v := range []struct {
		file, password string
		scheme         Scheme
	}{
		{"wholesome-kells.odp", "kells", Whole},
		{"blowfish-kells.odp", "kells", PerPart},
		{"aes-kells.odp", "kells", PerPart},
		{"aes-unicode.odp", "pässwörd€", PerPart},
	} {
		t.Run(v.file, func(t *testing.T) {
			t.Parallel()
			b, err := os.ReadFile("testdata/" + v.file)
			if err != nil {
				t.Fatal(err)
			}
			if enc, err := IsEncrypted(reader(t, b)); err != nil || !enc {
				t.Fatalf("IsEncrypted = %v, %v", enc, err)
			}
			pkg, scheme, err := Decrypt(reader(t, b), v.password)
			if err != nil {
				t.Fatal(err)
			}
			if scheme != v.scheme {
				t.Errorf("scheme %d, want %d", scheme, v.scheme)
			}
			plain := reader(t, pkg)
			if c := partText(t, plain, "content.xml"); !strings.Contains(c, "Secret slide 2") {
				t.Errorf("content.xml: %.200s", c)
			}
			if c := partText(t, plain, "styles.xml"); !strings.Contains(c, "office:document-styles") {
				t.Errorf("styles.xml: %.200s", c)
			}
			if enc, err := IsEncrypted(plain); err != nil || enc {
				t.Errorf("the package decrypted is encrypted: %v", err)
			}
			for _, pw := range []string{"", v.password + "!"} {
				if _, _, err := Decrypt(reader(t, b), pw); !errors.Is(err, errs.ErrPassword) {
					t.Errorf("password %q: %v", pw, err)
				}
			}
		})
	}
}

// plainPackage returns a small ODF package, with a picture, a thumbnail
// and a part the manifest does not list.
func plainPackage(t testing.TB) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	add := func(name, data string, method uint16) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	add("mimetype", "application/vnd.oasis.opendocument.presentation", zip.Store)
	add("content.xml", `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0">`+strings.Repeat("<p>Secret</p>", 300)+`</office:document-content>`, zip.Deflate)
	add("styles.xml", `<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"/>`, zip.Deflate)
	add("Pictures/a.png", strings.Repeat("\x89PNG", 2000), zip.Store)
	add("unlisted.xml", "<x/>", zip.Deflate)
	add("Thumbnails/thumbnail.png", "\x89PNG", zip.Store)
	add("META-INF/manifest.xml", `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">
 <manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="application/vnd.oasis.opendocument.presentation"/>
 <manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
 <manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"></manifest:file-entry>
 <manifest:file-entry manifest:full-path="Pictures/a.png" manifest:media-type="image/png" />
 <manifest:file-entry manifest:full-path="Thumbnails/thumbnail.png" manifest:media-type="image/png"/>
</manifest:manifest>`, zip.Deflate)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// cheap is a cost that keeps tests fast.
var cheap = cost{iterations: 10, argonTime: 1, argonMemory: 64, argonLanes: 2}

type randReader struct{ r *rand.Rand }

func (r randReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r.r.IntN(256))
	}
	return len(p), nil
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	plain := plainPackage(t)
	for _, scheme := range []Scheme{PerPart, Whole} {
		var b bytes.Buffer
		if err := encrypt(&b, plain, "secret", scheme, randReader{rand.New(rand.NewPCG(1, 2))}, cheap); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b.Bytes(), []byte("Secret")) {
			t.Errorf("scheme %d: the content shows in clear", scheme)
		}
		enc := reader(t, b.Bytes())
		if f := enc.Files()[0]; f.Name != "mimetype" || f.Method != zip.Store ||
			partText(t, enc, "mimetype") != "application/vnd.oasis.opendocument.presentation" {
			t.Errorf("scheme %d: the first entry is %s, method %d", scheme, f.Name, f.Method)
		}
		if ok, err := IsEncrypted(enc); err != nil || !ok {
			t.Errorf("scheme %d: IsEncrypted = %v, %v", scheme, ok, err)
		}
		pkg, got, err := Decrypt(enc, "secret")
		if err != nil {
			t.Fatalf("scheme %d: %v", scheme, err)
		}
		if got != scheme {
			t.Errorf("scheme %d read as %d", scheme, got)
		}
		dec := reader(t, pkg)
		if c := partText(t, dec, "content.xml"); !strings.Contains(c, "<p>Secret</p>") {
			t.Errorf("scheme %d: content.xml = %.100s", scheme, c)
		}
		if c := partText(t, dec, "Pictures/a.png"); c != strings.Repeat("\x89PNG", 2000) {
			t.Errorf("scheme %d: the picture differs", scheme)
		}
		if c := partText(t, dec, "unlisted.xml"); c != "<x/>" {
			t.Errorf("scheme %d: unlisted.xml = %q", scheme, c)
		}
		m := partText(t, dec, manifestPath)
		if dec.File("Thumbnails/thumbnail.png") != nil || strings.Contains(m, "Thumbnails") {
			t.Errorf("scheme %d: the thumbnail was kept", scheme)
		}
		if strings.Contains(m, "encryption-data") {
			t.Errorf("scheme %d: the manifest decrypted: %s", scheme, m)
		}
		if _, _, err := Decrypt(reader(t, b.Bytes()), "Secret"); !errors.Is(err, errs.ErrPassword) {
			t.Errorf("scheme %d: a wrong password: %v", scheme, err)
		}
		if scheme == PerPart {
			// Each kind of file entry got its size and encryption data,
			// and the part it did not list an entry of its own.
			em := partText(t, enc, manifestPath)
			for _, want := range []string{
				`manifest:full-path="content.xml" manifest:media-type="text/xml" manifest:size="`,
				`manifest:full-path="styles.xml" manifest:media-type="text/xml" manifest:size="`,
				`manifest:full-path="Pictures/a.png" manifest:media-type="image/png"  manifest:size="8000"><manifest:encryption-data`,
				`<manifest:file-entry manifest:full-path="unlisted.xml" manifest:media-type="" manifest:size="4"><manifest:encryption-data`,
			} {
				if !strings.Contains(em, want) {
					t.Errorf("the manifest encrypted has no %s:\n%s", want, em)
				}
			}
			if n := strings.Count(em, "<manifest:encryption-data"); n != 4 {
				t.Errorf("%d parts encrypted, want 4", n)
			}
		}
	}
	if err := Encrypt(&bytes.Buffer{}, plain, "", PerPart); err == nil {
		t.Error("an empty password was taken")
	}
}

// Encrypt writes what LibreOffice writes: 100,000 iterations of PBKDF2,
// and Argon2id of 3 passes over 64 MiB in 4 lanes.
func TestEncrypt(t *testing.T) {
	t.Parallel()
	for scheme, want := range map[Scheme]string{
		PerPart: `manifest:iteration-count="100000"`,
		Whole:   `loext:argon2-iterations="3" loext:argon2-memory="65536" loext:argon2-lanes="4"`,
	} {
		var b bytes.Buffer
		if err := Encrypt(&b, plainPackage(t), "kells", scheme); err != nil {
			t.Fatal(err)
		}
		if m := partText(t, reader(t, b.Bytes()), manifestPath); !strings.Contains(m, want) {
			t.Errorf("scheme %d: no %s in %s", scheme, want, m)
		}
		if _, _, err := Decrypt(reader(t, b.Bytes()), "kells"); err != nil {
			t.Errorf("scheme %d: %v", scheme, err)
		}
	}
}

// The parts with a password of their own, as LibreOffice gives Basic
// libraries, do not count: the document opens without a password, and
// encrypting it keeps them as they are.
func TestOwnPassword(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{"mimetype", "application/vnd.oasis.opendocument.text"},
		{"content.xml", "<x/>"},
		{"Basic/Lib/Module.xml", "encrypted bytes"},
		{manifestPath, `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0">` +
			`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
			`<manifest:file-entry manifest:full-path="Basic/Lib/Module.xml" manifest:media-type="text/xml"><manifest:encryption-data>` +
			`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="AAAAAAAAAAAAAAAAAAAAAA=="/>` +
			`<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="AA=="/>` +
			`</manifest:encryption-data></manifest:file-entry></manifest:manifest>`},
	} {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if enc, err := IsEncrypted(reader(t, b.Bytes())); err != nil || enc {
		t.Errorf("IsEncrypted = %v, %v", enc, err)
	}
	if pkg, _, err := Decrypt(reader(t, b.Bytes()), "x"); pkg != nil || err != nil {
		t.Errorf("Decrypt: %v", err)
	}
	var out bytes.Buffer
	if err := encrypt(&out, b.Bytes(), "x", PerPart, randReader{rand.New(rand.NewPCG(3, 4))}, cheap); err != nil {
		t.Fatal(err)
	}
	enc := reader(t, out.Bytes())
	if got := partText(t, enc, "Basic/Lib/Module.xml"); got != "encrypted bytes" {
		t.Errorf("the library became %q", got)
	}
	pkg, _, err := Decrypt(enc, "x")
	if err != nil {
		t.Fatal(err)
	}
	if m := partText(t, reader(t, pkg), manifestPath); strings.Count(m, "encryption-data") != 2 {
		t.Errorf("the library lost its encryption data: %s", m)
	}
}

func TestManifestErrors(t *testing.T) {
	t.Parallel()
	const head = `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0">` +
		`<manifest:file-entry manifest:full-path="content.xml"><manifest:encryption-data>`
	const tail = `</manifest:encryption-data></manifest:file-entry></manifest:manifest>`
	cbc := `<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="AAAAAAAAAAAAAAAAAAAAAA=="/>`
	argon := func(attrs string) string {
		return `<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2009/xmlenc11#aes256-gcm" manifest:initialisation-vector="AAAAAAAAAAAAAAAA"/>` +
			`<manifest:key-derivation manifest:key-derivation-name="urn:org:documentfoundation:names:experimental:office:manifest:argon2id" manifest:salt="AA==" ` + attrs + `/>`
	}
	for name, body := range map[string]string{
		"not XML":         "<manifest:manifest",
		"another root":    `<x/>`,
		"no algorithm":    head + `<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="AA=="/>` + tail,
		"iterations":      head + cbc + `<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="10000001" manifest:salt="AA=="/>` + tail,
		"vector":          head + `<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="AAAA"/><manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="AA=="/>` + tail,
		"argon2 memory":   head + argon(`loext:argon2-iterations="3" loext:argon2-memory="524289" loext:argon2-lanes="4"`) + tail,
		"argon2 passes":   head + argon(`loext:argon2-iterations="33" loext:argon2-memory="64" loext:argon2-lanes="4"`) + tail,
		"argon2 lanes":    head + argon(`loext:argon2-iterations="3" loext:argon2-memory="64" loext:argon2-lanes="0"`) + tail,
		"argon2 per lane": head + argon(`loext:argon2-iterations="3" loext:argon2-memory="31" loext:argon2-lanes="4"`) + tail,
		"key size":        head + cbc + `<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="AA==" manifest:key-size="20"/>` + tail,
		"bad base64":      head + cbc + `<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="!"/>` + tail,
		"cut in an entry": head + cbc,
	} {
		if _, err := readManifest([]byte(body)); !errors.Is(err, errs.ErrCorrupt) {
			t.Errorf("%s: %v, want ErrCorrupt", name, err)
		}
	}
	for name, body := range map[string]string{
		"algorithm":      head + `<manifest:algorithm manifest:algorithm-name="DES"/><manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="AA=="/>` + tail,
		"key derivation": head + cbc + `<manifest:key-derivation manifest:key-derivation-name="scrypt" manifest:salt="AA=="/>` + tail,
		"start key":      head + cbc + `<manifest:start-key-generation manifest:start-key-generation-name="MD5"/><manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="AA=="/>` + tail,
	} {
		if _, err := readManifest([]byte(body)); !errors.Is(err, errs.ErrUnsupported) {
			t.Errorf("%s: %v, want ErrUnsupported", name, err)
		}
	}
	m, err := readManifest([]byte(head + argon(`loext:argon2-iterations="3" loext:argon2-memory="65536" loext:argon2-lanes="4"`) + tail))
	if err != nil || len(m.encrypted()) != 1 || m.encrypted()[0].argonMemory != 65536 {
		t.Errorf("Argon2id: %v", err)
	}
}

// A manifest may be in US-ASCII or ISO-8859-1, with any prefix for its
// namespace, as Python writes them: it reads as UTF-8, and the elements
// added to it take its prefix.
func TestManifestEncodings(t *testing.T) {
	t.Parallel()
	text := func(enc, path string) string {
		return `<?xml version='1.0' encoding='` + enc + `'?>` + "\n" +
			`<ns0:manifest xmlns:ns0="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" ns0:version="1.3">` +
			`<ns0:file-entry ns0:full-path="` + path + `" ns0:media-type="text/xml" /></ns0:manifest>`
	}
	for _, enc := range []string{"us-ascii", "UTF-8", "iso-8859-1"} {
		m, err := readManifest([]byte(text(enc, "caf\xe9.xml")))
		if enc != "iso-8859-1" {
			m, err = readManifest([]byte(text(enc, "content.xml")))
		}
		if err != nil {
			t.Errorf("%s: %v", enc, err)
			continue
		}
		if m.prefix != "ns0:" || len(m.entries) != 1 || !bytes.Contains(m.text, []byte("encoding='UTF-8'")) {
			t.Errorf("%s: prefix %q, %d entries, %s", enc, m.prefix, len(m.entries), m.text)
		}
		if enc == "iso-8859-1" && m.entries[0].path != "café.xml" {
			t.Errorf("ISO-8859-1: path %q", m.entries[0].path)
		}
	}
	if _, err := readManifest([]byte(text("ebcdic", "a"))); !errors.Is(err, errs.ErrUnsupported) {
		t.Errorf("EBCDIC: %v, want ErrUnsupported", err)
	}

	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{"mimetype", "application/vnd.oasis.opendocument.text"},
		{"content.xml", "<x>Secret</x>"},
		{manifestPath, text("us-ascii", "content.xml")},
	} {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := encrypt(&out, b.Bytes(), "x", PerPart, randReader{rand.New(rand.NewPCG(5, 6))}, cheap); err != nil {
		t.Fatal(err)
	}
	enc := reader(t, out.Bytes())
	if m := partText(t, enc, manifestPath); !strings.Contains(m, `ns0:size="13"><ns0:encryption-data ns0:checksum-type=`) {
		t.Errorf("the manifest encrypted: %s", m)
	}
	pkg, _, err := Decrypt(enc, "x")
	if err != nil {
		t.Fatal(err)
	}
	if c := partText(t, reader(t, pkg), "content.xml"); c != "<x>Secret</x>" {
		t.Errorf("content.xml = %q", c)
	}
}

// The faulty SHA-1 of StarOffice, after the test of LibreOffice.
func TestStarOfficeSHA1(t *testing.T) {
	t.Parallel()
	msg := []byte("1012345678901234567890123456789012345678901234567890")
	if got := hex.EncodeToString(starOfficeSHA1(msg)); got != "90a461ee9cc69cedaeb25c2dc5cc62544ebd5241" {
		t.Errorf("52 bytes: %s", got)
	}
	// Other lengths give the true SHA-1.
	for _, n := range []int{0, 1, 51, 56, 63, 64, 120, 1024} {
		b := bytes.Repeat([]byte{'a'}, n)
		var got [20]byte
		copy(got[:], starOfficeSHA1(b))
		if got != sha1.Sum(b) {
			t.Errorf("%d bytes differ from SHA-1", n)
		}
	}
}

func TestCP1252(t *testing.T) {
	t.Parallel()
	if got := cp1252("aé€ż"); !bytes.Equal(got, []byte{'a', 0xE9, 0x80, '?'}) {
		t.Errorf("cp1252 = %x", got)
	}
}

// FuzzManifest fuzzes the manifest of an encrypted package: it may not
// panic, whatever it holds.
func FuzzManifest(f *testing.F) {
	for _, name := range []string{"wholesome-kells.odp", "blowfish-kells.odp", "aes-kells.odp"} {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		m, err := reader(f, b).ReadFile(manifestPath)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(m)
	}
	f.Fuzz(func(t *testing.T, manifest []byte) {
		m, err := readManifest(manifest)
		if err != nil {
			return
		}
		for _, e := range m.encrypted() {
			if e.argon && uint64(e.argonTime)*uint64(e.argonMemory) > 1<<12 || !e.argon && e.iterations > 1000 {
				return // too slow to fuzz
			}
		}
		var b bytes.Buffer
		zw := zip.NewWriter(&b)
		for _, part := range [][2]string{
			{manifestPath, string(manifest)},
			{"content.xml", "0123456789abcdef0123456789abcdef"},
			{wholePath, "0123456789abcdef0123456789abcdef"},
		} {
			w, _ := zw.Create(part[0])
			_, _ = w.Write([]byte(part[1]))
		}
		_ = zw.Close()
		zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
		if err != nil {
			return
		}
		_, _, _ = Decrypt(zr, "x")
	})
}
