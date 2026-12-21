package odfcrypto

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"

	"github.com/b0r1ssh/kells/internal/crypt/argon2"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// cost is the cost of the key derivations Encrypt asks of readers.
type cost struct {
	iterations  int    // of PBKDF2
	argonTime   uint32 // passes of Argon2id
	argonMemory uint32 // KiB
	argonLanes  uint8
}

// defaultCost is that of LibreOffice: PBKDF2 of 100,000 iterations,
// Argon2id of 3 passes over 64 MiB in 4 lanes.
var defaultCost = cost{iterations: 100000, argonTime: 3, argonMemory: 64 << 10, argonLanes: 4}

// Encrypt writes to w the plain ODF package pkg encrypted with password in
// scheme, as LibreOffice does. The thumbnail of the package, which would
// show its first page, is left out.
func Encrypt(w io.Writer, pkg []byte, password string, scheme Scheme) error {
	return encrypt(w, pkg, password, scheme, rand.Reader, defaultCost)
}

// encrypt is Encrypt with its random bytes read from rnd and the cost c,
// which tests make deterministic and cheap.
func encrypt(w io.Writer, pkg []byte, password string, scheme Scheme, rnd io.Reader, c cost) error {
	if password == "" {
		return errors.New("an empty password")
	}
	zr, err := zipx.NewReader(bytes.NewReader(pkg), int64(len(pkg)), zipx.Limits{})
	if err != nil {
		return err
	}
	m, err := readManifestOf(zr)
	if err != nil {
		return err
	}
	switch {
	case m == nil:
		return fmt.Errorf("a package without a manifest: %w", errs.ErrCorrupt)
	case len(m.encrypted()) > 0:
		return errors.New("the package is encrypted already")
	}
	var edits []edit
	for _, fe := range m.entries {
		if thumbnail(fe.path) {
			edits = append(edits, edit{start: fe.start, end: fe.end})
		}
	}
	random := func(n int) ([]byte, error) {
		b := make([]byte, n)
		_, err := io.ReadFull(rnd, b)
		return b, err
	}
	start := sha256.Sum256([]byte(password))
	if scheme == Whole {
		return encryptWhole(w, zr, m, edits, start[:], random, c)
	}

	// The parts to encrypt: not the mimetype, the manifest and the rest of
	// META-INF, nor the parts encrypted already, with a password of their
	// own.
	type job struct {
		f            string
		fe           *fileEntry
		plain        []byte
		salt, iv     []byte
		cipher, data []byte // the part encrypted, its encryption data
		err          error
	}
	var jobs []*job
	for _, f := range zr.Files() {
		name := f.Name
		fe := m.entry(name)
		if name == "mimetype" || strings.HasPrefix(name, "META-INF/") || thumbnail(name) || fe != nil && fe.enc != nil {
			continue
		}
		plain, err := zr.ReadFile(name)
		if err != nil {
			return err
		}
		j := &job{f: name, fe: fe, plain: plain}
		// The salts and vectors are read in a fixed order; the keys are
		// derived in parallel.
		if j.salt, err = random(16); err != nil {
			return err
		}
		if j.iv, err = random(aes.BlockSize); err != nil {
			return err
		}
		jobs = append(jobs, j)
	}
	work := make(chan *job)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), max(len(jobs), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range work {
				compressed := deflate(j.plain)
				sum := sha256.Sum256(compressed[:min(len(compressed), 1024)])
				key, err := pbkdf2.Key(sha1.New, string(start[:]), j.salt, c.iterations, 32)
				if err != nil {
					j.err = err
					continue
				}
				block, err := aes.NewCipher(key)
				if err != nil {
					j.err = err
					continue
				}
				pad := aes.BlockSize - len(compressed)%aes.BlockSize // 1 to 16
				data := append(compressed, bytes.Repeat([]byte{byte(pad)}, pad)...)
				cipher.NewCBCEncrypter(block, j.iv).CryptBlocks(data, data)
				j.cipher = data
				j.data = []byte(m.encryptionData(sum[:], j.iv, j.salt, c.iterations))
			}
		}()
	}
	for _, j := range jobs {
		work <- j
	}
	close(work)
	wg.Wait()

	encrypted := map[string]*job{}
	for _, j := range jobs {
		if j.err != nil {
			return j.err
		}
		encrypted[j.f] = j
		size := fmt.Sprintf(` %s="%d"`, m.q("size"), len(j.plain))
		switch fe := j.fe; {
		case fe == nil:
			edits = append(edits, edit{start: m.rootEnd, end: m.rootEnd, text: fmt.Sprintf(`<%s %s="%s" %s=""%s>%s</%[1]s>`,
				m.q("file-entry"), m.q("full-path"), xmlx.Escape(j.f), m.q("media-type"), size, j.data)})
		case fe.tagEnd == fe.end: // <file-entry .../>
			if fe.hasSize {
				size = ""
			}
			edits = append(edits, edit{start: fe.end - 2, end: fe.end, text: fmt.Sprintf(`%s>%s</%s>`, size, j.data, m.q("file-entry"))})
		default:
			if !fe.hasSize {
				edits = append(edits, edit{start: fe.tagEnd - 1, end: fe.tagEnd - 1, text: size})
			}
			edits = append(edits, edit{start: fe.close, end: fe.close, text: string(j.data)})
		}
	}

	out := zipx.NewWriter(w)
	for _, f := range zr.Files() {
		var err error
		switch j := encrypted[f.Name]; {
		case thumbnail(f.Name):
			continue
		case strings.EqualFold(f.Name, manifestPath):
			err = create(out, f.Name, m.apply(edits))
		case j != nil:
			err = out.Stored(f.Name, j.cipher)
		default:
			err = out.Copy(f.Name, f)
		}
		if err != nil {
			return err
		}
	}
	return out.Close()
}

// thumbnail reports whether the part at path is the thumbnail of the
// package, or its folder.
func thumbnail(path string) bool { return strings.HasPrefix(path, "Thumbnails/") }

// encryptionData returns the encryption-data element of a part encrypted
// as LibreOffice does in ODF 1.2 and later.
func (m *manifest) encryptionData(checksum, iv, salt []byte, iterations int) string {
	b64 := base64.StdEncoding.EncodeToString
	q := m.q
	// The start key names the URL LibreOffice writes for interoperability,
	// although ODF 1.2 cites another by mistake (OFFICE-3708).
	return fmt.Sprintf(`<%s %s="%s#sha256-1k" %s="%s">`+
		`<%s %s="http://www.w3.org/2001/04/xmlenc#aes256-cbc" %s="%s"/>`+
		`<%s %s="http://www.w3.org/2000/09/xmldsig#sha256" %s="32"/>`+
		`<%s %s="PBKDF2" %s="%d" %s="%s" %s="32"/>`+
		`</%[1]s>`,
		q("encryption-data"), q("checksum-type"), nsManifest, q("checksum"), b64(checksum),
		q("algorithm"), q("algorithm-name"), q("initialisation-vector"), b64(iv),
		q("start-key-generation"), q("start-key-generation-name"), q("key-size"),
		q("key-derivation"), q("key-derivation-name"), q("iteration-count"), iterations, q("salt"), b64(salt), q("key-size"))
}

// encryptWhole writes the package in zr, with its manifest edited, as one
// part encrypted with AES-256-GCM and a key from Argon2id, as LibreOffice
// 24.8 and later do by default.
func encryptWhole(w io.Writer, zr *zipx.Reader, m *manifest, edits []edit, start []byte, random func(int) ([]byte, error), c cost) error {
	var inner bytes.Buffer
	in := zipx.NewWriter(&inner)
	for _, f := range zr.Files() {
		var err error
		switch {
		case thumbnail(f.Name):
			continue
		case strings.EqualFold(f.Name, manifestPath):
			err = create(in, f.Name, m.apply(edits))
		default:
			err = in.Copy(f.Name, f)
		}
		if err != nil {
			return err
		}
	}
	if err := in.Close(); err != nil {
		return err
	}
	salt, err := random(16)
	if err != nil {
		return err
	}
	iv, err := random(12)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(argon2.IDKey(start, salt, c.argonTime, c.argonMemory, c.argonLanes, 32))
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	sealed := gcm.Seal(bytes.Clone(iv), iv, deflate(inner.Bytes()), nil)

	mime := mimetype(zr)
	version := m.version
	if version == "" {
		version = "1.3"
	}
	b64 := base64.StdEncoding.EncodeToString
	outer := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
		`<manifest:manifest xmlns:manifest="%s" manifest:version="%s" xmlns:loext="%s">`+
		`<manifest:file-entry manifest:full-path="%s" manifest:media-type="%s" manifest:size="%d">`+
		`<manifest:encryption-data>`+
		`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2009/xmlenc11#aes256-gcm" manifest:initialisation-vector="%s"/>`+
		`<manifest:start-key-generation manifest:start-key-generation-name="http://www.w3.org/2001/04/xmlenc#sha256" manifest:key-size="32"/>`+
		`<manifest:key-derivation manifest:key-derivation-name="urn:org:documentfoundation:names:experimental:office:manifest:argon2id" `+
		`loext:argon2-iterations="%d" loext:argon2-memory="%d" loext:argon2-lanes="%d" manifest:salt="%s" manifest:key-size="32"/>`+
		`</manifest:encryption-data></manifest:file-entry></manifest:manifest>`,
		nsManifest, xmlx.Escape(version), nsLoext, wholePath, xmlx.Escape(mime), inner.Len(),
		b64(iv), c.argonTime, c.argonMemory, c.argonLanes, b64(salt))

	out := zipx.NewWriter(w)
	if err := out.Stored("mimetype", []byte(mime)); err != nil {
		return err
	}
	if err := out.Stored(wholePath, sealed); err != nil {
		return err
	}
	if err := create(out, manifestPath, []byte(outer)); err != nil {
		return err
	}
	return out.Close()
}

// deflate compresses b with raw Deflate.
func deflate(b []byte) []byte {
	var buf bytes.Buffer
	w, _ := flate.NewWriter(&buf, flate.DefaultCompression) // the level is valid
	_, _ = w.Write(b)                                       // a buffer takes every write
	_ = w.Close()
	return buf.Bytes()
}
