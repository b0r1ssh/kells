// Package odfcrypto encrypts and decrypts the odt, odp and ods files that
// LibreOffice protects with a password. ODF 1.0 to 1.4 encrypt each part
// but the manifest, which tells how: with Blowfish in ODF 1.0 and 1.1,
// with AES-256-CBC since ODF 1.2, the keys from PBKDF2. LibreOffice 24.2
// and later can encrypt the whole package as one part instead, with
// AES-256-GCM and a key from Argon2id, which also hides the names and
// sizes of its parts: it does so by default since 24.8.
package odfcrypto

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"runtime"
	"strings"
	"sync"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/zipx"
)

const (
	nsManifest   = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
	nsLoext      = "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"
	manifestPath = "META-INF/manifest.xml"
	// wholePath is the part that holds the whole package, encrypted.
	wholePath = "encrypted-package"
)

// Scheme is a way of encrypting an ODF package.
type Scheme int

const (
	// PerPart encrypts each part but the manifest, as ODF 1.2 to 1.4
	// define: Encrypt writes AES-256-CBC, with keys from PBKDF2, which
	// every ODF application reads. The Blowfish of ODF 1.0 and 1.1 is read
	// as PerPart too.
	PerPart Scheme = iota + 1
	// Whole encrypts the whole package as one part, with AES-256-GCM and a
	// key from Argon2id, which LibreOffice 24.2 and later read.
	Whole
)

// readManifestOf returns the manifest of the package in zr, nil for none.
func readManifestOf(zr *zipx.Reader) (*manifest, error) {
	b, err := zr.ReadFile(manifestPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return readManifest(b)
}

// encryptingManifest returns the manifest of the package in zr when it may
// encrypt parts, and nil otherwise: a manifest without encryption data is
// left unparsed, so that a package which needs no decrypting reads as it
// did before kells decrypted any.
func encryptingManifest(zr *zipx.Reader) (*manifest, error) {
	b, err := zr.ReadFile(manifestPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(b, []byte("encryption-data")) {
		return nil, nil
	}
	return readManifest(b)
}

// IsEncrypted reports whether the package in zr is protected by a
// password: whether the manifest says that parts other than those with a
// password of their own are encrypted.
func IsEncrypted(zr *zipx.Reader) (bool, error) {
	m, err := encryptingManifest(zr)
	if err != nil || m == nil {
		return false, err
	}
	return len(m.encrypted()) > 0, nil
}

// Decrypt returns the package in zr decrypted with password: a plain ODF
// package, which opens without a password, and how it was encrypted. It
// returns nil for a package that is not encrypted. A password that does
// not open the package gives an error matching errs.ErrPassword. The parts
// with a password of their own stay as they are.
func Decrypt(zr *zipx.Reader, password string) ([]byte, Scheme, error) {
	m, err := encryptingManifest(zr)
	if err != nil || m == nil {
		return nil, 0, err
	}
	list := m.encrypted()
	if len(list) == 0 {
		return nil, 0, nil
	}
	if password == "" {
		return nil, 0, fmt.Errorf("the file is protected by a password: %w", errs.ErrPassword)
	}
	for _, e := range list {
		if e.path == wholePath && zr.File(wholePath) != nil {
			pkg, err := decryptWhole(zr, e, password)
			return pkg, Whole, err
		}
	}
	pkg, err := decryptParts(zr, m, list, password)
	return pkg, PerPart, err
}

// part is a part to decrypt.
type part struct {
	e    *entry
	data []byte // encrypted, then decrypted and inflated
	err  error
}

// decryptParts decrypts each part of list, then writes the package again
// with its parts decrypted and the manifest without their encryption data.
func decryptParts(zr *zipx.Reader, m *manifest, list []*entry, password string) ([]byte, error) {
	var parts []*part
	byFile := map[string]*part{}
	for _, e := range list {
		f := zr.File(e.path)
		if f == nil {
			continue // listed but absent: nothing to decrypt
		}
		data, err := zr.ReadFile(e.path)
		if err != nil {
			return nil, err
		}
		p := &part{e: e, data: data}
		parts = append(parts, p)
		byFile[f.Name] = p
	}

	// The start key is found on the smallest part: each part has its salt,
	// so a key of its own, but they all hash the password the same way.
	var start startKey
	firstSHA256 := false
	if len(parts) > 0 {
		first := parts[0]
		for _, p := range parts {
			if len(p.data) < len(first.data) {
				first = p
			}
		}
		var err error
		if start, err = findStart(first, password); err != nil {
			return nil, err
		}
		firstSHA256 = first.e.startSHA256
	}

	limit := zipx.DefaultLimits.MaxEntrySize
	work := make(chan *part)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), max(len(parts), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range work {
				s := start
				switch {
				case p.e.startSHA256:
					s = startSHA256
				case firstSHA256:
					s = startSHA1 // the start key found hashes as the first part declares
				}
				key, err := p.e.derive(s.hash(password))
				if err == nil {
					p.data, err = p.e.decrypt(p.data, key, s.starOfficeSum())
				}
				if err == nil {
					p.data, err = inflate(p.data, limit)
				}
				p.err = err
			}
		}()
	}
	for _, p := range parts {
		work <- p
	}
	close(work)
	wg.Wait()

	var total int64
	for _, p := range parts {
		switch {
		case errors.Is(p.err, errBadKey), isFlate(p.err):
			return nil, fmt.Errorf("%s does not decrypt: %w", p.e.path, errs.ErrCorrupt)
		case errors.Is(p.err, errTooLarge):
			return nil, fmt.Errorf("%s: %w", p.e.path, errs.ErrTooLarge)
		case p.err != nil:
			return nil, p.err
		}
		if total += int64(len(p.data)); total > zipx.DefaultLimits.MaxTotalSize {
			return nil, fmt.Errorf("the parts decrypted: %w", errs.ErrTooLarge)
		}
	}

	var edits []edit
	for _, p := range parts {
		edits = append(edits, edit{start: p.e.start, end: p.e.end})
	}
	var out bytes.Buffer
	w := zipx.NewWriter(&out)
	for _, f := range zr.Files() {
		var err error
		switch p := byFile[f.Name]; {
		case strings.EqualFold(f.Name, manifestPath):
			err = create(w, f.Name, m.apply(edits))
		case p != nil:
			err = create(w, f.Name, p.data)
		default:
			err = w.Copy(f.Name, f)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// findStart returns the start key that decrypts the part p with password,
// or an error matching errs.ErrPassword.
func findStart(p *part, password string) (startKey, error) {
	for _, s := range p.e.startKeys() {
		key, err := p.e.derive(s.hash(password))
		if err != nil {
			return 0, err
		}
		out, err := p.e.decrypt(p.data, key, s.starOfficeSum())
		if err == nil && p.e.checksum == nil && p.e.cipher != cipherGCM {
			// Without a checksum, data that inflates is the only sign of
			// the right key.
			_, err = inflate(out, zipx.DefaultLimits.MaxEntrySize)
		}
		if err == nil {
			return s, nil
		}
		if !errors.Is(err, errBadKey) && !isFlate(err) && !errors.Is(err, errTooLarge) {
			return 0, err
		}
	}
	return 0, errs.ErrPassword
}

// decryptWhole returns the package held in the encrypted-package part of
// the package in zr, which e says how to decrypt.
func decryptWhole(zr *zipx.Reader, e *entry, password string) ([]byte, error) {
	data, err := zr.ReadFile(wholePath)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, s := range e.startKeys() {
		key, err := e.derive(s.hash(password))
		if err != nil {
			return nil, err
		}
		if out, err = e.decrypt(data, key, s.starOfficeSum()); err == nil {
			break
		}
		if !errors.Is(err, errBadKey) {
			return nil, err
		}
		out = nil
	}
	if out == nil {
		return nil, errs.ErrPassword
	}
	pkg, err := inflate(out, zipx.DefaultLimits.MaxFileSize)
	switch {
	case errors.Is(err, errTooLarge):
		return nil, fmt.Errorf("the encrypted package: %w", errs.ErrTooLarge)
	case err != nil:
		return nil, fmt.Errorf("the encrypted package: %w: %w", errs.ErrCorrupt, err)
	}
	inner, err := zipx.NewReader(bytes.NewReader(pkg), int64(len(pkg)), zipx.Limits{})
	if err != nil {
		return nil, err
	}
	if outer, in := mimetype(zr), mimetype(inner); outer != "" && in != "" && outer != in {
		return nil, fmt.Errorf("the encrypted package is a %s, not a %s: %w", in, outer, errs.ErrCorrupt)
	}
	return pkg, nil
}

// mimetype returns the media type the package in zr declares, "" for none.
func mimetype(zr *zipx.Reader) string {
	b, err := zr.ReadFile("mimetype")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// create writes the entry called name, of content b, compressed.
func create(w *zipx.Writer, name string, b []byte) error {
	fw, err := w.Create(name)
	if err != nil {
		return err
	}
	_, err = fw.Write(b)
	return err
}
