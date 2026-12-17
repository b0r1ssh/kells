package kells

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/b0r1ssh/kells/internal/docx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/pptx"
	"github.com/b0r1ssh/kells/internal/xlsx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// FileMetadata is what Metadata reads from a file.
type FileMetadata struct {
	Format           Format // found from the content of the file
	Properties       Properties
	CustomProperties []CustomProperty
	Statistics       Statistics
}

// Metadata reads the properties of the file at path, without reading its
// content. The format of the file is found from its content, not from its
// name: a docx file named "report.odt" is read as docx.
func Metadata(path string) (FileMetadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return FileMetadata{}, fmt.Errorf("kells: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return FileMetadata{}, fmt.Errorf("kells: %w", err)
	}
	md, err := readMetadata(f, fi.Size())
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

func readMetadata(r io.ReaderAt, size int64) (FileMetadata, error) {
	var head [8]byte
	n, _ := r.ReadAt(head[:], 0)
	switch {
	case bytes.Equal(head[:n], compoundSignature):
		return FileMetadata{}, fmt.Errorf("legacy binary and password-protected files are not read yet: %w", ErrUnsupported)
	case !bytes.HasPrefix(head[:n], zipSignature):
		return FileMetadata{}, fmt.Errorf("not an office file: %w", ErrUnsupported)
	}
	zr, err := zipx.NewReader(r, size, zipx.Limits{})
	if err != nil {
		return FileMetadata{}, err
	}
	format, mime, err := detect(zr)
	if err != nil {
		return FileMetadata{}, err
	}
	var m model.Meta
	if mime != "" {
		m, err = odf.ReadMeta(zr, mime)
	} else {
		m, err = opc.ReadProperties(zr)
	}
	if err != nil {
		return FileMetadata{}, err
	}
	return FileMetadata{
		Format:           format,
		Properties:       propertiesOf(&m),
		CustomProperties: customOf(&m),
		Statistics:       statisticsOf(m.Stats),
	}, nil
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
