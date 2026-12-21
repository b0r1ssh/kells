package kells

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Option tunes how a file is opened.
type Option func(*options)

// options are what the options of a call tune.
type options struct {
	password string
}

// optionsOf applies opts.
func optionsOf(opts []Option) options {
	var o options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// WithPassword opens a file protected by password, which a wrong or
// missing password does not open: the error then matches ErrPassword. The
// file is saved again with the same password, unless SetPassword changes
// it. A file that has no password ignores it, as do the files Office
// protects without one, which it opens without asking.
func WithPassword(password string) Option {
	return func(o *options) { o.password = password }
}

// Encryption is a way of encrypting a file with its password. Each
// belongs to the formats of one family: AgileAES256 to docx, pptx and
// xlsx.
type Encryption int

// The encryptions kells writes.
const (
	// AgileAES256 encrypts docx, pptx and xlsx files as Office 2013 and
	// later do, and is their default: Agile encryption with AES-256,
	// SHA-512 and 100,000 hash iterations. Office 2010 and later and
	// LibreOffice open such files.
	AgileAES256 Encryption = iota + 1
)

// fits reports whether e encrypts files of format f.
func (e Encryption) fits(f Format) bool {
	switch e {
	case AgileAES256:
		return !isODF(f)
	}
	return false
}

// known reports whether kells writes e.
func (e Encryption) known() bool {
	return e == AgileAES256
}

// protection is the password a file is saved with, and the encryptions
// chosen for it.
type protection struct {
	password string
	enc      []Encryption
}

// set gives p password and the encryptions enc.
func (p *protection) set(password string, enc []Encryption) {
	p.password, p.enc = password, slices.Clone(enc)
}

// encryption returns the encryption of a file saved in f: the last one
// chosen for its family, or its default.
func (p *protection) encryption(f Format) (Encryption, error) {
	for _, e := range p.enc {
		if !e.known() {
			return 0, fmt.Errorf("encryption %d: %w", int(e), ErrUnsupported)
		}
	}
	if isODF(f) {
		return 0, fmt.Errorf("saving %v files with a password: %w", f, ErrUnsupported)
	}
	for _, e := range slices.Backward(p.enc) {
		if e.fits(f) {
			return e, nil
		}
	}
	return AgileAES256, nil
}

// write writes a file in f with write, encrypted when p has a password.
func (p *protection) write(w io.Writer, f Format, write func(io.Writer) error) error {
	if p.password == "" {
		return write(w)
	}
	enc, err := p.encryption(f)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := write(&b); err != nil {
		return err
	}
	switch enc {
	case AgileAES256:
		return offcrypto.Encrypt(w, b.Bytes(), p.password)
	}
	return fmt.Errorf("encryption %d: %w", int(enc), ErrUnsupported)
}

// decrypt returns the package of the encrypted OOXML file of size bytes in
// r, and the password that opened it: password, or the password Office
// encrypts files with when it protects them without one.
func decrypt(r io.ReaderAt, size int64, password string) ([]byte, string, error) {
	limit := zipx.DefaultLimits.MaxFileSize
	if size > limit {
		return nil, "", fmt.Errorf("compound file of %d bytes: %w", size, ErrTooLarge)
	}
	c, err := cfb.Open(r, size)
	switch {
	case errors.Is(err, cfb.ErrUnsupported):
		return nil, "", fmt.Errorf("%w: %w", ErrUnsupported, err)
	case err != nil:
		return nil, "", fmt.Errorf("%w: %w", ErrCorrupt, err)
	case !offcrypto.IsEncrypted(c):
		return nil, "", fmt.Errorf("legacy binary files are not read yet: %w", ErrUnsupported)
	}
	used := password
	if used == "" {
		used = offcrypto.DefaultPassword
	}
	pkg, err := offcrypto.Decrypt(c, used, limit)
	if errors.Is(err, ErrPassword) && password == "" {
		return nil, "", fmt.Errorf("the file is protected by a password: %w", ErrPassword)
	}
	if err != nil {
		return nil, "", err
	}
	return pkg, used, nil
}
