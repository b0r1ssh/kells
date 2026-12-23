package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/codec"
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
)

// The formats of each kind of file, by the codec of their package: a
// reader alone for those kells only reads.
var (
	documentFormats = map[Format]codec.Reader[model.Document]{
		Odt: odt.Codec{}, Docx: docx.Codec{}, Doc: doc.Codec{},
	}
	presentationFormats = map[Format]codec.Reader[model.Presentation]{
		Odp: odp.Codec{}, Pptx: pptx.Codec{}, Ppt: ppt.Codec{},
	}
	workbookFormats = map[Format]codec.Reader[model.Workbook]{
		Ods: ods.Codec{}, Xlsx: xlsx.Codec{}, Xls: xls.Codec{},
	}
)

// readModel reads the model of the file of, of the kind k of formats, with
// the reader of its format. It returns the protection the file is saved
// again with: that of its package, or the password a binary file needs.
func readModel[M codec.Model](of opened, k kind, formats map[Format]codec.Reader[M]) (*M, protection, error) {
	r, ok := formats[of.format]
	if !ok {
		return nil, protection{}, fmt.Errorf("a %v file is a %v, not a %v", of.format, of.format.kind(), k)
	}
	src := &codec.Source{Zip: of.zr, CFB: of.c, Password: of.password}
	m, err := r.Read(src)
	if err != nil {
		return nil, protection{}, err
	}
	if src.Protected {
		// Saved again in a format kells writes with the same password.
		of.prot = protection{password: of.password}
	}
	return m, of.prot, nil
}

// writeModel writes m to w in the format f of formats, with its writer;
// dir is the folder of the file written, "" when unknown.
func writeModel[M codec.Model](w io.Writer, m *M, f Format, formats map[Format]codec.Reader[M], dir string) error {
	c, ok := formats[f].(codec.Writer[M])
	if !ok {
		return fmt.Errorf("writing %v: %w", f, ErrUnsupported)
	}
	return c.Write(w, m, codec.Options{Dir: dir})
}

// documentOf reads the document of the file of.
func documentOf(of opened) (*Document, error) {
	m, prot, err := readModel(of, document, documentFormats)
	if err != nil {
		return nil, err
	}
	return &Document{file[model.Document, *model.Document]{format: of.format, model: *m, protection: prot, formats: documentFormats}}, nil
}

// presentationOf reads the presentation of the file of.
func presentationOf(of opened) (*Presentation, error) {
	m, prot, err := readModel(of, presentation, presentationFormats)
	if err != nil {
		return nil, err
	}
	return &Presentation{file[model.Presentation, *model.Presentation]{format: of.format, model: *m, protection: prot, formats: presentationFormats}}, nil
}

// workbookOf reads the workbook of the file of.
func workbookOf(of opened) (*Workbook, error) {
	m, prot, err := readModel(of, workbook, workbookFormats)
	if err != nil {
		return nil, err
	}
	return &Workbook{file[model.Workbook, *model.Workbook]{format: of.format, model: *m, protection: prot, formats: workbookFormats}}, nil
}

// fileOf reads the file of, whatever its kind.
func fileOf(of opened) (File, error) {
	switch of.format.kind() {
	case document:
		return asFile(documentOf(of))
	case presentation:
		return asFile(presentationOf(of))
	case workbook:
		return asFile(workbookOf(of))
	}
	return nil, fmt.Errorf("reading %v files: %w", of.format, ErrUnsupported)
}

// asFile returns f as a File, nil on an error rather than a nil pointer in
// a File.
func asFile[T File](f T, err error) (File, error) {
	if err != nil {
		return nil, err
	}
	return f, nil
}
