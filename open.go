package kells

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/odfcrypto"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// File is an office file kells opened, whatever its kind: a *Document, a
// *Presentation or a *Workbook, which a type switch tells apart to reach
// the methods of each kind.
type File interface {
	// Format returns the format of the file.
	Format() Format
	// Save writes the file to the file at path, in the format its
	// extension names.
	Save(path string) error
	// Write writes the file to w, in its format.
	Write(w io.Writer) error
	// SetPassword sets the password the file is saved with, and how it is
	// encrypted: see the SetPassword method of each kind of file.
	SetPassword(password string, enc ...Encryption)
	// SetModifyPassword sets the password office suites ask before they
	// let the file be changed: see the SetModifyPassword method of each
	// kind of file.
	SetModifyPassword(password string) error
	// HasModifyPassword reports whether office suites ask a password
	// before they let the file be changed.
	HasModifyPassword() bool
}

var (
	_ File = (*Document)(nil)
	_ File = (*Presentation)(nil)
	_ File = (*Workbook)(nil)
)

// Open reads the office file at path, whose kind is not known beforehand.
// Its format is found from its content, not from its name: a docx file
// named "report.odt" is read as docx. It reads documents, odt, docx and
// doc, presentations, odp, pptx and ppt, and workbooks, ods, xlsx and
// xls. A file protected by a password opens with WithPassword, and is
// saved again with it: a doc, ppt or xls file, which kells does not write,
// as docx or odt, pptx or odp, xlsx or ods. A ppt or xls file Office
// protects from changes alone opens without a password, and is saved again
// without one.
func Open(path string, opts ...Option) (File, error) {
	return openAs(path, opts, fileOf)
}

// OpenDocument reads the document at path, odt, docx or doc, found from
// its content, not from its name.
func OpenDocument(path string, opts ...Option) (*Document, error) {
	return openAs(path, opts, documentOf)
}

// ReadDocument reads the document of size bytes in r, odt, docx or doc,
// found from its content.
func ReadDocument(r io.ReaderAt, size int64, opts ...Option) (*Document, error) {
	return readAs(r, size, opts, document, documentOf)
}

// OpenPresentation reads the presentation at path, odp, pptx or ppt, found
// from its content, not from its name.
func OpenPresentation(path string, opts ...Option) (*Presentation, error) {
	return openAs(path, opts, presentationOf)
}

// ReadPresentation reads the presentation of size bytes in r, odp, pptx or
// ppt, found from its content.
func ReadPresentation(r io.ReaderAt, size int64, opts ...Option) (*Presentation, error) {
	return readAs(r, size, opts, presentation, presentationOf)
}

// OpenWorkbook reads the workbook at path, ods, xlsx or xls, found from
// its content, not from its name.
func OpenWorkbook(path string, opts ...Option) (*Workbook, error) {
	return openAs(path, opts, workbookOf)
}

// ReadWorkbook reads the workbook of size bytes in r, ods, xlsx or xls,
// found from its content.
func ReadWorkbook(r io.ReaderAt, size int64, opts ...Option) (*Workbook, error) {
	return readAs(r, size, opts, workbook, workbookOf)
}

// openAs reads the file at path with as, which reads a kind of file.
func openAs[T any](path string, opts []Option, as func(opened) (T, error)) (T, error) {
	o := optionsOf(opts)
	var t T
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		of, err := openFile(r, size, o.password)
		if err != nil {
			return err
		}
		t, err = as(of)
		return err
	})
	return t, err
}

// readAs reads the file of size bytes in r with as, which reads files of
// the kind k.
func readAs[T any](r io.ReaderAt, size int64, opts []Option, k kind, as func(opened) (T, error)) (T, error) {
	of, err := openFile(r, size, optionsOf(opts).password)
	if err == nil {
		var t T
		if t, err = as(of); err == nil {
			return t, nil
		}
	}
	var zero T
	return zero, fmt.Errorf("kells: reading a %v: %w", k, err)
}

// readFile opens the file at path and calls read with it.
func readFile(path string, read func(r io.ReaderAt, size int64) error) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	defer func() { _ = f.Close() }() // read only: nothing to report on close
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	if err := read(f, fi.Size()); err != nil {
		return fmt.Errorf("kells: reading %s: %w", path, err)
	}
	return nil
}

// opened is an office file opened: its package, or the compound file of a
// legacy binary file, its format found from its content, and the
// protection it is saved again with.
type opened struct {
	zr     *zipx.Reader
	c      *cfb.Reader
	format Format
	prot   protection
	// password opens the legacy binary file c, when it is protected.
	password string
}

// openFile opens the office file of size bytes in r, decrypted with
// password when it is encrypted.
func openFile(r io.ReaderAt, size int64, password string) (opened, error) {
	format, c, err := openLegacy(r, size)
	switch {
	case err != nil:
		return opened{}, err
	case c != nil:
		return opened{c: c, format: format, password: password}, nil
	}
	zr, format, prot, err := openPackage(r, size, password)
	return opened{zr: zr, format: format, prot: prot}, err
}

// openPackage opens the ZIP package of an office file of size bytes in r,
// decrypted with password when it is encrypted, and finds its format from
// its content. It returns the protection the file is saved again with:
// the password that opened it, empty for a file not encrypted, and how it
// was encrypted.
func openPackage(r io.ReaderAt, size int64, password string) (*zipx.Reader, Format, protection, error) {
	var head [8]byte
	n, _ := r.ReadAt(head[:], 0)
	switch {
	case bytes.Equal(head[:n], compoundSignature):
		pkg, used, err := decrypt(r, size, password)
		if err != nil {
			return nil, 0, protection{}, err
		}
		zr, format, err := openZip(bytes.NewReader(pkg), int64(len(pkg)))
		if err != nil {
			return nil, 0, protection{}, err
		}
		if isODF(format) {
			return nil, 0, protection{}, fmt.Errorf("an encrypted package that holds an %v file: %w", format, ErrCorrupt)
		}
		return zr, format, protection{password: used}, nil
	case !bytes.HasPrefix(head[:n], zipSignature):
		return nil, 0, protection{}, fmt.Errorf("not an office file: %w", ErrUnsupported)
	}
	zr, format, err := openZip(r, size)
	if err != nil {
		return nil, 0, protection{}, err
	}
	if !isODF(format) {
		return zr, format, protection{}, nil
	}
	pkg, scheme, err := odfcrypto.Decrypt(zr, password)
	switch {
	case err != nil:
		return nil, 0, protection{}, err
	case pkg == nil:
		return zr, format, protection{}, nil
	}
	plain, inner, err := openZip(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		return nil, 0, protection{}, err
	}
	if inner != format {
		return nil, 0, protection{}, fmt.Errorf("an encrypted %v package that holds an %v file: %w", format, inner, ErrCorrupt)
	}
	read := ODFAES256CBC
	if scheme == odfcrypto.Whole {
		read = ODFAES256GCM
	}
	return plain, format, protection{password: password, read: read}, nil
}

// openZip opens the ZIP package of size bytes in r, and finds its format
// from its content.
func openZip(r io.ReaderAt, size int64) (*zipx.Reader, Format, error) {
	zr, err := zipx.NewReader(r, size, zipx.Limits{})
	if err != nil {
		return nil, 0, err
	}
	format, _, err := detect(zr)
	if err != nil {
		return nil, 0, err
	}
	return zr, format, nil
}
