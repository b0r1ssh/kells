package kells

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/b0r1ssh/kells/internal/docx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odp"
	"github.com/b0r1ssh/kells/internal/ods"
	"github.com/b0r1ssh/kells/internal/odt"
	"github.com/b0r1ssh/kells/internal/pptx"
	"github.com/b0r1ssh/kells/internal/xlsx"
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
}

var (
	_ File = (*Document)(nil)
	_ File = (*Presentation)(nil)
	_ File = (*Workbook)(nil)
)

// Open reads the office file at path, whose kind is not known beforehand.
// Its format is found from its content, not from its name: a docx file
// named "report.odt" is read as docx. It reads documents, odt and docx,
// presentations, odp and pptx, and workbooks, ods and xlsx. A file
// protected by a password opens with WithPassword.
func Open(path string, opts ...Option) (File, error) {
	o := optionsOf(opts)
	var f File
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		zr, format, password, err := openPackage(r, size, o.password)
		if err != nil {
			return err
		}
		switch format.kind() {
		case document:
			f, err = readDocument(zr, format, password)
		case presentation:
			f, err = readPresentation(zr, format, password)
		case workbook:
			f, err = readWorkbook(zr, format, password)
		default:
			err = fmt.Errorf("reading %v files: %w", format, ErrUnsupported)
		}
		return err
	})
	if err != nil {
		return nil, err // not a nil *Document in a File
	}
	return f, nil
}

// OpenDocument reads the document at path, odt or docx, found from its
// content, not from its name.
func OpenDocument(path string, opts ...Option) (*Document, error) {
	o := optionsOf(opts)
	var d *Document
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		d, err = readDocumentFrom(r, size, o)
		return err
	})
	return d, err
}

// ReadDocument reads the document of size bytes in r, odt or docx, found
// from its content.
func ReadDocument(r io.ReaderAt, size int64, opts ...Option) (*Document, error) {
	d, err := readDocumentFrom(r, size, optionsOf(opts))
	if err != nil {
		return nil, fmt.Errorf("kells: reading a document: %w", err)
	}
	return d, nil
}

func readDocumentFrom(r io.ReaderAt, size int64, o options) (*Document, error) {
	zr, format, password, err := openPackage(r, size, o.password)
	if err != nil {
		return nil, err
	}
	if format.kind() != document {
		return nil, fmt.Errorf("a %v file is a %v, not a document", format, format.kind())
	}
	return readDocument(zr, format, password)
}

// readDocument reads the document of zr, of format, opened with password,
// empty for a file not encrypted.
func readDocument(zr *zipx.Reader, format Format, password string) (*Document, error) {
	var m *model.Document
	var err error
	switch format {
	case Docx:
		m, err = docx.Read(zr)
	case Odt:
		m, err = odt.Read(zr)
	default:
		return nil, fmt.Errorf("reading %v files: %w", format, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return &Document{format: format, model: *m, protection: protection{password: password}}, nil
}

// OpenPresentation reads the presentation at path, odp or pptx, found from
// its content, not from its name.
func OpenPresentation(path string, opts ...Option) (*Presentation, error) {
	o := optionsOf(opts)
	var pres *Presentation
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		pres, err = readPresentationFrom(r, size, o)
		return err
	})
	return pres, err
}

// ReadPresentation reads the presentation of size bytes in r, odp or pptx,
// found from its content.
func ReadPresentation(r io.ReaderAt, size int64, opts ...Option) (*Presentation, error) {
	pres, err := readPresentationFrom(r, size, optionsOf(opts))
	if err != nil {
		return nil, fmt.Errorf("kells: reading a presentation: %w", err)
	}
	return pres, nil
}

func readPresentationFrom(r io.ReaderAt, size int64, o options) (*Presentation, error) {
	zr, format, password, err := openPackage(r, size, o.password)
	if err != nil {
		return nil, err
	}
	if format.kind() != presentation {
		return nil, fmt.Errorf("a %v file is a %v, not a presentation", format, format.kind())
	}
	return readPresentation(zr, format, password)
}

// readPresentation reads the presentation of zr, of format, opened with password,
// empty for a file not encrypted.
func readPresentation(zr *zipx.Reader, format Format, password string) (*Presentation, error) {
	var m *model.Presentation
	var err error
	switch format {
	case Pptx:
		m, err = pptx.Read(zr)
	case Odp:
		m, err = odp.Read(zr)
	default:
		return nil, fmt.Errorf("reading %v files: %w", format, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return &Presentation{format: format, model: *m, protection: protection{password: password}}, nil
}

// OpenWorkbook reads the workbook at path, ods or xlsx, found from its
// content, not from its name.
func OpenWorkbook(path string, opts ...Option) (*Workbook, error) {
	o := optionsOf(opts)
	var book *Workbook
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		book, err = readWorkbookFrom(r, size, o)
		return err
	})
	return book, err
}

// ReadWorkbook reads the workbook of size bytes in r, ods or xlsx, found
// from its content.
func ReadWorkbook(r io.ReaderAt, size int64, opts ...Option) (*Workbook, error) {
	book, err := readWorkbookFrom(r, size, optionsOf(opts))
	if err != nil {
		return nil, fmt.Errorf("kells: reading a workbook: %w", err)
	}
	return book, nil
}

func readWorkbookFrom(r io.ReaderAt, size int64, o options) (*Workbook, error) {
	zr, format, password, err := openPackage(r, size, o.password)
	if err != nil {
		return nil, err
	}
	if format.kind() != workbook {
		return nil, fmt.Errorf("a %v file is a %v, not a workbook", format, format.kind())
	}
	return readWorkbook(zr, format, password)
}

// readWorkbook reads the workbook of zr, of format, opened with password,
// empty for a file not encrypted.
func readWorkbook(zr *zipx.Reader, format Format, password string) (*Workbook, error) {
	var m *model.Workbook
	var err error
	switch format {
	case Xlsx:
		m, err = xlsx.Read(zr)
	case Ods:
		m, err = ods.Read(zr)
	default:
		return nil, fmt.Errorf("reading %v files: %w", format, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return &Workbook{format: format, model: *m, protection: protection{password: password}}, nil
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

// openPackage opens the ZIP package of an office file of size bytes in r,
// decrypted with password when it is encrypted, and finds its format from
// its content. It returns the password that opened the file, empty for a
// file not encrypted.
func openPackage(r io.ReaderAt, size int64, password string) (*zipx.Reader, Format, string, error) {
	var head [8]byte
	n, _ := r.ReadAt(head[:], 0)
	switch {
	case bytes.Equal(head[:n], compoundSignature):
		pkg, used, err := decrypt(r, size, password)
		if err != nil {
			return nil, 0, "", err
		}
		zr, format, err := openZip(bytes.NewReader(pkg), int64(len(pkg)))
		if err != nil {
			return nil, 0, "", err
		}
		if isODF(format) {
			return nil, 0, "", fmt.Errorf("an encrypted package that holds an %v file: %w", format, ErrCorrupt)
		}
		return zr, format, used, nil
	case !bytes.HasPrefix(head[:n], zipSignature):
		return nil, 0, "", fmt.Errorf("not an office file: %w", ErrUnsupported)
	}
	zr, format, err := openZip(r, size)
	return zr, format, "", err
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
