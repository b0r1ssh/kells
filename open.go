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
}

var (
	_ File = (*Document)(nil)
	_ File = (*Presentation)(nil)
	_ File = (*Workbook)(nil)
)

// Open reads the office file at path, whose kind is not known beforehand.
// Its format is found from its content, not from its name: a docx file
// named "report.odt" is read as docx. It reads documents, odt and docx,
// presentations, odp and pptx, and workbooks, ods and xlsx.
func Open(path string) (File, error) {
	var f File
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		zr, format, err := openPackage(r, size)
		if err != nil {
			return err
		}
		switch format.kind() {
		case document:
			f, err = readDocument(zr, format)
		case presentation:
			f, err = readPresentation(zr, format)
		case workbook:
			f, err = readWorkbook(zr, format)
		default:
			err = fmt.Errorf("reading %v files: %w", format, ErrUnsupported)
		}
		return err
	})
	return f, err
}

// OpenDocument reads the document at path, odt or docx, found from its
// content, not from its name.
func OpenDocument(path string) (*Document, error) {
	var d *Document
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		d, err = readDocumentFrom(r, size)
		return err
	})
	return d, err
}

// ReadDocument reads the document of size bytes in r, odt or docx, found
// from its content.
func ReadDocument(r io.ReaderAt, size int64) (*Document, error) {
	d, err := readDocumentFrom(r, size)
	if err != nil {
		return nil, fmt.Errorf("kells: reading a document: %w", err)
	}
	return d, nil
}

func readDocumentFrom(r io.ReaderAt, size int64) (*Document, error) {
	zr, format, err := openPackage(r, size)
	if err != nil {
		return nil, err
	}
	if format.kind() != document {
		return nil, fmt.Errorf("a %v file is a %v, not a document", format, format.kind())
	}
	return readDocument(zr, format)
}

// readDocument reads the document of zr, of format.
func readDocument(zr *zipx.Reader, format Format) (*Document, error) {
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
	return &Document{format: format, model: *m}, nil
}

// OpenPresentation reads the presentation at path, odp or pptx, found from
// its content, not from its name.
func OpenPresentation(path string) (*Presentation, error) {
	var pres *Presentation
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		pres, err = readPresentationFrom(r, size)
		return err
	})
	return pres, err
}

// ReadPresentation reads the presentation of size bytes in r, odp or pptx,
// found from its content.
func ReadPresentation(r io.ReaderAt, size int64) (*Presentation, error) {
	pres, err := readPresentationFrom(r, size)
	if err != nil {
		return nil, fmt.Errorf("kells: reading a presentation: %w", err)
	}
	return pres, nil
}

func readPresentationFrom(r io.ReaderAt, size int64) (*Presentation, error) {
	zr, format, err := openPackage(r, size)
	if err != nil {
		return nil, err
	}
	if format.kind() != presentation {
		return nil, fmt.Errorf("a %v file is a %v, not a presentation", format, format.kind())
	}
	return readPresentation(zr, format)
}

// readPresentation reads the presentation of zr, of format.
func readPresentation(zr *zipx.Reader, format Format) (*Presentation, error) {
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
	return &Presentation{format: format, model: *m}, nil
}

// OpenWorkbook reads the workbook at path, ods or xlsx, found from its
// content, not from its name.
func OpenWorkbook(path string) (*Workbook, error) {
	var book *Workbook
	err := readFile(path, func(r io.ReaderAt, size int64) error {
		var err error
		book, err = readWorkbookFrom(r, size)
		return err
	})
	return book, err
}

// ReadWorkbook reads the workbook of size bytes in r, ods or xlsx, found
// from its content.
func ReadWorkbook(r io.ReaderAt, size int64) (*Workbook, error) {
	book, err := readWorkbookFrom(r, size)
	if err != nil {
		return nil, fmt.Errorf("kells: reading a workbook: %w", err)
	}
	return book, nil
}

func readWorkbookFrom(r io.ReaderAt, size int64) (*Workbook, error) {
	zr, format, err := openPackage(r, size)
	if err != nil {
		return nil, err
	}
	if format.kind() != workbook {
		return nil, fmt.Errorf("a %v file is a %v, not a workbook", format, format.kind())
	}
	return readWorkbook(zr, format)
}

// readWorkbook reads the workbook of zr, of format.
func readWorkbook(zr *zipx.Reader, format Format) (*Workbook, error) {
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
	return &Workbook{format: format, model: *m}, nil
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
// and finds its format from its content.
func openPackage(r io.ReaderAt, size int64) (*zipx.Reader, Format, error) {
	var head [8]byte
	n, _ := r.ReadAt(head[:], 0)
	switch {
	case bytes.Equal(head[:n], compoundSignature):
		return nil, 0, fmt.Errorf("legacy binary and password-protected files are not read yet: %w", ErrUnsupported)
	case !bytes.HasPrefix(head[:n], zipSignature):
		return nil, 0, fmt.Errorf("not an office file: %w", ErrUnsupported)
	}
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
