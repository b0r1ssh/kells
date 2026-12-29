package kells

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/b0r1ssh/kells/internal/crypt/odfcrypto"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Option tunes how a file is opened, saved or written: WithPassword for
// all three, WithoutPassword and WithEncryption for saving and writing,
// which opening ignores.
type Option func(*options)

// options are what the options of a call tune; hasPassword and plain tell a
// file written with or without a password from one written as it was read.
type options struct {
	password    string
	hasPassword bool
	plain       bool
	enc         []Encryption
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
// missing password does not open: the error then matches ErrPassword. A
// file that has no password ignores it, as do the files Office protects
// without one, which it opens without asking.
//
// Given to Save or Write, it encrypts the file written with password: a
// docx, pptx or xlsx file as AgileAES256 does, an odt, odp or ods file as
// ODFAES256GCM does, unless WithEncryption chooses another. An empty
// password is refused there: it would protect nothing. Without it or
// WithoutPassword, a file opened with its password is written with it, in
// the encryption it was read with, and another plain.
func WithPassword(password string) Option {
	return func(o *options) { o.password, o.hasPassword, o.plain = password, true, false }
}

// WithoutPassword writes the file Save or Write writes plain, even one
// opened with its password.
func WithoutPassword() Option {
	return func(o *options) { o.plain = true }
}

// WithEncryption chooses how Save and Write encrypt a file with its
// password, for the formats of the family of enc: given twice, it chooses
// one for each family, as a file saved in the other is converted. A file
// written without a password ignores it.
func WithEncryption(enc Encryption) Option {
	return func(o *options) { o.enc = append(o.enc, enc) }
}

// Encryption is a way of encrypting a file with its password. Each
// belongs to the formats of one family: AgileAES256 to docx, pptx and
// xlsx; ODFAES256GCM and ODFAES256CBC to odt, odp and ods.
type Encryption int

// The encryptions kells writes.
const (
	// AgileAES256 encrypts docx, pptx and xlsx files as Office 2013 and
	// later do, and is their default: Agile encryption with AES-256,
	// SHA-512 and 100,000 hash iterations. Office 2010 and later and
	// LibreOffice open such files.
	AgileAES256 Encryption = iota + 1
	// ODFAES256GCM encrypts odt, odp and ods files as LibreOffice 24.8 and
	// later do, and is their default: the whole package as one part, with
	// AES-256-GCM and a key from Argon2id, which also hides the names and
	// sizes of its parts. LibreOffice 24.2 and later open such files.
	ODFAES256GCM
	// ODFAES256CBC encrypts odt, odp and ods files as ODF 1.2 to 1.4
	// define it: each part with AES-256-CBC, the keys from PBKDF2 with
	// 100,000 iterations. Every ODF application opens such files,
	// LibreOffice before 24.2 among them.
	ODFAES256CBC
)

// fits reports whether e encrypts files of format f.
func (e Encryption) fits(f Format) bool {
	switch e {
	case AgileAES256:
		return !isODF(f)
	case ODFAES256GCM, ODFAES256CBC:
		return isODF(f)
	}
	return false
}

// known reports whether kells writes e.
func (e Encryption) known() bool {
	return e >= AgileAES256 && e <= ODFAES256CBC
}

// protection is the password a file is saved with, the encryptions chosen
// for it, and the encryption of the file it was read from.
type protection struct {
	password string
	enc      []Encryption
	read     Encryption
}

// with returns p with the password and the encryptions o gives.
func (p protection) with(o options) (protection, error) {
	switch {
	case o.plain:
		p.password = ""
	case o.hasPassword && o.password == "":
		return p, errors.New("an empty password: WithoutPassword writes a file without one")
	case o.hasPassword:
		p.password = o.password
	}
	if len(o.enc) > 0 {
		p.enc = o.enc
	}
	return p, nil
}

// encryption returns the encryption of a file saved in f: the last one
// chosen for its family, or the one of the file it was read from, or the
// default of its family.
func (p *protection) encryption(f Format) (Encryption, error) {
	for _, e := range p.enc {
		if !e.known() {
			return 0, fmt.Errorf("encryption %d: %w", int(e), ErrUnsupported)
		}
	}
	for _, e := range slices.Backward(p.enc) {
		if e.fits(f) {
			return e, nil
		}
	}
	switch {
	case p.read.fits(f):
		return p.read, nil
	case isODF(f):
		return ODFAES256GCM, nil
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
	case ODFAES256GCM:
		return odfcrypto.Encrypt(w, b.Bytes(), p.password, odfcrypto.Whole)
	case ODFAES256CBC:
		return odfcrypto.Encrypt(w, b.Bytes(), p.password, odfcrypto.PerPart)
	}
	return fmt.Errorf("encryption %d: %w", int(enc), ErrUnsupported)
}

// decrypt returns the package of the encrypted OOXML file of size bytes in
// r, and the password that opened it: password, or the password Office
// encrypts files with when it protects them without one.
func decrypt(r io.ReaderAt, size int64, password string) ([]byte, string, error) {
	c, err := openCompound(r, size)
	if err != nil {
		return nil, "", err
	}
	if !offcrypto.IsEncrypted(c) {
		return nil, "", unreadCompound(c)
	}
	used := password
	if used == "" {
		used = offcrypto.DefaultPassword
	}
	pkg, err := offcrypto.Decrypt(c, used, zipx.DefaultLimits.MaxFileSize)
	if errors.Is(err, ErrPassword) && password == "" {
		return nil, "", fmt.Errorf("the file is protected by a password: %w", ErrPassword)
	}
	if err != nil {
		return nil, "", err
	}
	return pkg, used, nil
}
