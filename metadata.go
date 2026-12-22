package kells

import (
	"fmt"
	"io"
	"os"

	"github.com/b0r1ssh/kells/internal/doc"
	"github.com/b0r1ssh/kells/internal/docx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/ppt"
	"github.com/b0r1ssh/kells/internal/pptx"
	"github.com/b0r1ssh/kells/internal/xls"
	"github.com/b0r1ssh/kells/internal/xlsx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// FileMetadata is what Metadata reads from a file.
type FileMetadata struct {
	Format           Format // found from the content of the file
	Properties       Properties
	CustomProperties []CustomProperty
}

// Metadata reads the properties of the file at path, without reading its
// content: an odt, docx, odp, pptx, ods or xlsx file, or a legacy binary
// file, doc, ppt or xls, from its property sets. The format of the file is
// found from its content, not from its name: a docx file named
// "report.odt" is read as docx. A file protected by a password opens with
// WithPassword; a doc, ppt or xls file keeps its properties plain, but
// those Office encrypts with it.
func Metadata(path string, opts ...Option) (FileMetadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return FileMetadata{}, fmt.Errorf("kells: %w", err)
	}
	defer func() { _ = f.Close() }() // read only: nothing to report on close
	fi, err := f.Stat()
	if err != nil {
		return FileMetadata{}, fmt.Errorf("kells: %w", err)
	}
	md, err := readMetadata(f, fi.Size(), optionsOf(opts))
	if err != nil {
		return FileMetadata{}, fmt.Errorf("kells: reading the metadata of %s: %w", path, err)
	}
	return md, nil
}

// Signatures of the containers of office files: a ZIP archive for OOXML
// and ODF, a compound file for the legacy binary formats and the OOXML
// files protected by a password.
var (
	zipSignature      = []byte("PK\x03\x04")
	compoundSignature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
)

func readMetadata(r io.ReaderAt, size int64, o options) (FileMetadata, error) {
	format, c, err := openLegacy(r, size)
	if err != nil {
		return FileMetadata{}, err
	}
	var m model.Meta
	switch {
	case c != nil && format == Doc:
		m = doc.Meta(c, o.password)
	case c != nil && format == Ppt:
		m = ppt.Meta(c, o.password)
	case c != nil && format == Xls:
		m = xls.Meta(c, o.password)
	case c != nil:
		m = msbin.Meta(c)
	default:
		if m, format, err = packageMeta(r, size, o.password); err != nil {
			return FileMetadata{}, err
		}
	}
	return FileMetadata{
		Format:           format,
		Properties:       propertiesOf(&m),
		CustomProperties: customOf(&m),
	}, nil
}

// packageMeta reads the properties of the package of size bytes in r,
// and its format.
func packageMeta(r io.ReaderAt, size int64, password string) (model.Meta, Format, error) {
	zr, format, _, err := openPackage(r, size, password)
	if err != nil {
		return model.Meta{}, 0, err
	}
	var m model.Meta
	if isODF(format) {
		m, err = odf.ReadMeta(zr)
	} else {
		m, err = opc.ReadProperties(zr)
	}
	return m, format, err
}

// detect returns the format of the office file in zr, from its content:
// the mimetype of ODF, which it returns too, or the content type of the
// main part of OOXML.
func detect(zr *zipx.Reader) (Format, string, error) {
	mime, err := odf.Mimetype(zr)
	if err != nil {
		return 0, "", err
	}
	if mime != "" {
		switch mime {
		case odf.MediaText:
			return Odt, mime, nil
		case odf.MediaPresentation:
			return Odp, mime, nil
		case odf.MediaSpreadsheet:
			return Ods, mime, nil
		}
		return 0, "", fmt.Errorf("media type %q: %w", mime, ErrUnsupported)
	}
	if zr.File("[Content_Types].xml") == nil {
		return 0, "", fmt.Errorf("a ZIP archive that is not an office file: %w", ErrUnsupported)
	}
	_, ct, err := opc.MainPart(zr)
	if err != nil {
		return 0, "", err
	}
	switch ct {
	case docx.ContentType:
		return Docx, "", nil
	case pptx.ContentType:
		return Pptx, "", nil
	case xlsx.ContentType:
		return Xlsx, "", nil
	}
	return 0, "", fmt.Errorf("main part of content type %q: %w", ct, ErrUnsupported)
}
