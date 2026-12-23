package kells

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/odfcrypto"
	"github.com/b0r1ssh/kells/internal/doc"
	"github.com/b0r1ssh/kells/internal/docx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odp"
	"github.com/b0r1ssh/kells/internal/ods"
	"github.com/b0r1ssh/kells/internal/odt"
	"github.com/b0r1ssh/kells/internal/ppt"
	"github.com/b0r1ssh/kells/internal/pptx"
	"github.com/b0r1ssh/kells/internal/xls"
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
	o := optionsOf(opts)
	var f File
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		of, err := openFile(r, size, o.password)
		if err != nil {
			return err
		}
		switch of.format.kind() {
		case document:
			f, err = readDocument(of)
		case presentation:
			f, err = readPresentation(of)
		case workbook:
			f, err = readWorkbook(of)
		default:
			err = fmt.Errorf("reading %v files: %w", of.format, ErrUnsupported)
		}
		return err
	})
	if err != nil {
		return nil, err // not a nil *Document in a File
	}
	return f, nil
}

// OpenDocument reads the document at path, odt, docx or doc, found from
// its content, not from its name.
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

// ReadDocument reads the document of size bytes in r, odt, docx or doc,
// found from its content.
func ReadDocument(r io.ReaderAt, size int64, opts ...Option) (*Document, error) {
	d, err := readDocumentFrom(r, size, optionsOf(opts))
	if err != nil {
		return nil, fmt.Errorf("kells: reading a document: %w", err)
	}
	return d, nil
}

func readDocumentFrom(r io.ReaderAt, size int64, o options) (*Document, error) {
	of, err := openFile(r, size, o.password)
	if err != nil {
		return nil, err
	}
	if of.format.kind() != document {
		return nil, fmt.Errorf("a %v file is a %v, not a document", of.format, of.format.kind())
	}
	return readDocument(of)
}

// readDocument reads the document of the file of, which keeps the protection of
// its file.
func readDocument(of opened) (*Document, error) {
	var m *model.Document
	var err error
	switch of.format {
	case Docx:
		m, err = docx.Read(of.zr)
	case Odt:
		m, err = odt.Read(of.zr)
	case Doc:
		var protected bool
		if m, protected, err = doc.Read(of.c, of.password); protected {
			// Saved again in a format kells writes with the same password.
			of.prot = protection{password: of.password}
		}
	default:
		return nil, fmt.Errorf("reading %v files: %w", of.format, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return &Document{format: of.format, model: *m, protection: of.prot}, nil
}

// OpenPresentation reads the presentation at path, odp, pptx or ppt, found
// from its content, not from its name.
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

// ReadPresentation reads the presentation of size bytes in r, odp, pptx or
// ppt, found from its content.
func ReadPresentation(r io.ReaderAt, size int64, opts ...Option) (*Presentation, error) {
	pres, err := readPresentationFrom(r, size, optionsOf(opts))
	if err != nil {
		return nil, fmt.Errorf("kells: reading a presentation: %w", err)
	}
	return pres, nil
}

func readPresentationFrom(r io.ReaderAt, size int64, o options) (*Presentation, error) {
	of, err := openFile(r, size, o.password)
	if err != nil {
		return nil, err
	}
	if of.format.kind() != presentation {
		return nil, fmt.Errorf("a %v file is a %v, not a presentation", of.format, of.format.kind())
	}
	return readPresentation(of)
}

// readPresentation reads the presentation of the file of, which keeps the protection of
// its file.
func readPresentation(of opened) (*Presentation, error) {
	var m *model.Presentation
	var err error
	switch of.format {
	case Pptx:
		m, err = pptx.Read(of.zr)
	case Odp:
		m, err = odp.Read(of.zr)
	case Ppt:
		var protected bool
		if m, protected, err = ppt.Read(of.c, of.password); protected {
			// Saved again in a format kells writes with the same password.
			of.prot = protection{password: of.password}
		}
	default:
		return nil, fmt.Errorf("reading %v files: %w", of.format, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return &Presentation{format: of.format, model: *m, protection: of.prot}, nil
}

// OpenWorkbook reads the workbook at path, ods, xlsx or xls, found from
// its content, not from its name.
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

// ReadWorkbook reads the workbook of size bytes in r, ods, xlsx or xls,
// found from its content.
func ReadWorkbook(r io.ReaderAt, size int64, opts ...Option) (*Workbook, error) {
	book, err := readWorkbookFrom(r, size, optionsOf(opts))
	if err != nil {
		return nil, fmt.Errorf("kells: reading a workbook: %w", err)
	}
	return book, nil
}

func readWorkbookFrom(r io.ReaderAt, size int64, o options) (*Workbook, error) {
	of, err := openFile(r, size, o.password)
	if err != nil {
		return nil, err
	}
	if of.format.kind() != workbook {
		return nil, fmt.Errorf("a %v file is a %v, not a workbook", of.format, of.format.kind())
	}
	return readWorkbook(of)
}

// readWorkbook reads the workbook of the file of, which keeps the protection of
// its file.
func readWorkbook(of opened) (*Workbook, error) {
	var m *model.Workbook
	var err error
	switch of.format {
	case Xlsx:
		m, err = xlsx.Read(of.zr)
	case Ods:
		m, err = ods.Read(of.zr)
	case Xls:
		var protected bool
		if m, protected, err = xls.Read(of.c, of.password); protected {
			// Saved again in a format kells writes with the same password.
			of.prot = protection{password: of.password}
		}
	default:
		return nil, fmt.Errorf("reading %v files: %w", of.format, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return &Workbook{format: of.format, model: *m, protection: of.prot}, nil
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
