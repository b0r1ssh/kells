package kells

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/odfcrypto"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/doc"
	"github.com/b0r1ssh/kells/internal/ppt"
	"github.com/b0r1ssh/kells/internal/xls"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// IsEncrypted reports whether the file at path is protected by a
// password: a docx, pptx or xlsx file encrypted by Office, an odt, odp or
// ods file whose parts are encrypted, a doc file encrypted or obfuscated by
// Word, a ppt file encrypted by PowerPoint, or an xls file encrypted or
// obfuscated by Excel. A file Office protected without a password, which
// it opens without asking, counts as encrypted.
func IsEncrypted(path string) (bool, error) {
	var enc bool
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		enc, err = isEncrypted(r, size)
		return err
	})
	return enc, err
}

func isEncrypted(r io.ReaderAt, size int64) (bool, error) {
	var head [8]byte
	n, _ := r.ReadAt(head[:], 0)
	switch {
	case bytes.Equal(head[:n], compoundSignature):
		c, err := openCompound(r, size)
		if err != nil {
			return false, err
		}
		switch {
		case offcrypto.IsEncrypted(c):
			return true, nil
		case legacyFormat(c) == Doc:
			return doc.IsEncrypted(c)
		case legacyFormat(c) == Ppt:
			return ppt.IsEncrypted(c)
		case legacyFormat(c) == Xls:
			return xls.IsEncrypted(c)
		}
		return false, unreadCompound(c)
	case !bytes.HasPrefix(head[:n], zipSignature):
		return false, fmt.Errorf("not an office file: %w", ErrUnsupported)
	}
	zr, format, err := openZip(r, size)
	if err != nil || !isODF(format) {
		return false, err
	}
	return odfcrypto.IsEncrypted(zr)
}

// openCompound opens the compound file of size bytes in r.
func openCompound(r io.ReaderAt, size int64) (*cfb.Reader, error) {
	if size > zipx.DefaultLimits.MaxFileSize {
		return nil, fmt.Errorf("compound file of %d bytes: %w", size, ErrTooLarge)
	}
	c, err := cfb.Open(r, size)
	switch {
	case errors.Is(err, cfb.ErrUnsupported):
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return c, nil
}

// Encrypt writes to dst the office file at src, protected by password: a
// docx, pptx or xlsx file encrypted as AgileAES256 does, an odt, odp or
// ods file as ODFAES256GCM does, unless enc chooses another encryption for
// its format. It works on the package of the file, without reading what it
// holds: it loses nothing, but the thumbnail of an ODF file, which would
// show its first page. The file at src may not be encrypted already; dst
// may be src.
func Encrypt(src, dst, password string, enc ...Encryption) error {
	if err := encryptFile(src, dst, password, enc); err != nil {
		return fmt.Errorf("kells: encrypting %s: %w", src, err)
	}
	return nil
}

func encryptFile(src, dst, password string, enc []Encryption) error {
	if password == "" {
		return errors.New("an empty password")
	}
	data, err := readAll(src)
	if err != nil {
		return err
	}
	r, size := bytes.NewReader(data), int64(len(data))
	if f, c, err := openLegacy(r, size); err == nil && c != nil {
		return fmt.Errorf("encrypting %v files, which kells does not write: %w", f, ErrUnsupported)
	}
	encrypted, err := isEncrypted(r, size)
	switch {
	case err != nil:
		return err
	case encrypted:
		return errors.New("the file is encrypted already")
	}
	_, format, err := openZip(r, size)
	if err != nil {
		return err
	}
	p := protection{password: password, enc: enc}
	return saveFile(dst, func(w io.Writer) error {
		return p.write(w, format, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
	})
}

// Decrypt writes to dst the office file at src, protected by password,
// without its protection: a file that any application opens without a
// password. It works on the package of the file, without reading what it
// holds: it loses nothing. A file that is not encrypted is copied as it
// is; dst may be src.
func Decrypt(src, dst, password string) error {
	if err := decryptFile(src, dst, password); err != nil {
		return fmt.Errorf("kells: decrypting %s: %w", src, err)
	}
	return nil
}

func decryptFile(src, dst, password string) error {
	data, err := readAll(src)
	if err != nil {
		return err
	}
	r, size := bytes.NewReader(data), int64(len(data))
	plain := data
	switch {
	case bytes.HasPrefix(data, compoundSignature):
		if plain, _, err = decrypt(r, size, password); err != nil {
			return err
		}
		_, format, err := openZip(bytes.NewReader(plain), int64(len(plain)))
		if err != nil {
			return err
		}
		if isODF(format) {
			return fmt.Errorf("an encrypted package that holds an %v file: %w", format, ErrCorrupt)
		}
	case bytes.HasPrefix(data, zipSignature):
		zr, format, err := openZip(r, size)
		if err != nil {
			return err
		}
		if isODF(format) {
			pkg, _, err := odfcrypto.Decrypt(zr, password)
			if err != nil {
				return err
			}
			if pkg != nil {
				plain = pkg
			}
		}
	default:
		return fmt.Errorf("not an office file: %w", ErrUnsupported)
	}
	return saveFile(dst, func(w io.Writer) error {
		_, err := w.Write(plain)
		return err
	})
}

// readAll returns the content of the file at path, which may not exceed
// the size of the archives kells reads.
func readAll(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read only: nothing to report on close
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() > zipx.DefaultLimits.MaxFileSize {
		return nil, fmt.Errorf("a file of %d bytes: %w", fi.Size(), ErrTooLarge)
	}
	return io.ReadAll(f)
}
