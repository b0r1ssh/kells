package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/docx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odp"
	"github.com/b0r1ssh/kells/internal/ods"
	"github.com/b0r1ssh/kells/internal/odt"
	"github.com/b0r1ssh/kells/internal/pptx"
	"github.com/b0r1ssh/kells/internal/xlsx"
)

// anyModel is the model of a file of any kind: it gives what they all hold,
// tells the names its styles take, and removes the styles of its tables.
type anyModel interface {
	model.Colored
	HasStyle(name string) bool
	RemoveTableStyle(s *model.TableStyle)
}

// file is what documents, presentations and workbooks share: their format,
// the protection their package is saved with, and their model, which each
// also holds as that of its kind: newDocument, newPresentation and
// newWorkbook set both.
type file struct {
	format     Format
	protection protection
	anyModel   anyModel
}

// Format returns the format of the file, the one it was created in.
func (f *file) Format() Format { return f.format }

// SetProperties replaces the properties of the file by p, after checking
// them: a field left empty is cleared. To change one property, read them
// with Properties, change it, then set them back.
func (f *file) SetProperties(p Properties) error { return setProperties(&f.anyModel.Shared().Meta, p) }

// Properties returns the properties of the file.
func (f *file) Properties() Properties { return propertiesOf(&f.anyModel.Shared().Meta) }

// SetCustomProperty sets the custom property name to value, which is a
// string, an integer, a float, a bool or a time.Time. A property of that
// name keeps its place; a new one goes after the others.
func (f *file) SetCustomProperty(name string, value any) error {
	return setCustom(&f.anyModel.Shared().Meta, name, value)
}

// DeleteCustomProperty removes the custom property name. It fails when the
// file has no custom property of that name.
func (f *file) DeleteCustomProperty(name string) error {
	return deleteCustom(&f.anyModel.Shared().Meta, name)
}

// CustomProperties returns the custom properties of the file, in their
// order. Integers come as int64, floats as float64.
func (f *file) CustomProperties() []CustomProperty { return customOf(&f.anyModel.Shared().Meta) }

// Touch records a save of the file by the person called by, as office
// suites do on each save: the date of modification becomes now, the
// revision goes up by one and, when by is not empty, by becomes the last
// author. Save does not call it.
func (f *file) Touch(by string) { touch(&f.anyModel.Shared().Meta, by) }

// Save writes the file to path, in the format its extension names, of the
// kind of the file: .odt or .docx for a document, .odp or .pptx for a
// presentation, .ods or .xlsx for a workbook. When that format is not the
// format of the file, Save converts it; the file keeps its format. In a
// docx or pptx file, linked pictures at a relative path point to the full
// path from the folder of the file, as Word and PowerPoint find them only
// so. A file read, saved in its format, keeps what kells does not model:
// see Document, Presentation and Workbook. It keeps the password asked
// before the file is changed, in a format of the same family. A file
// opened with its password is saved with it, unless opts give another,
// WithPassword, or none, WithoutPassword: see WithEncryption too.
func (f *file) Save(path string, opts ...Option) error {
	format, err := saveFormat(path, f.format.kind())
	if err != nil {
		return err
	}
	dir := saveDir(path)
	p, err := f.protection.with(optionsOf(opts))
	if err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	if err := saveFile(path, func(w io.Writer) error {
		return p.write(w, format, func(w io.Writer) error { return writeModel(w, f.anyModel, format, dir) })
	}); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the file to w, in its format, with what it keeps of the file
// it was read from and the protection opts give, as Save. Not knowing where
// the file goes, it keeps relative links to pictures as they are, which
// Word and PowerPoint do not find: save the file with Save, or link to full
// paths or URLs.
func (f *file) Write(w io.Writer, opts ...Option) error {
	p, err := f.protection.with(optionsOf(opts))
	if err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	if err := p.write(w, f.format, func(w io.Writer) error { return writeModel(w, f.anyModel, f.format, "") }); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}

// writeModel writes m to w in f, a format kells writes files of its kind in;
// dir is the folder of the file written, "" when unknown.
func writeModel(w io.Writer, m anyModel, f Format, dir string) error {
	switch m := m.(type) {
	case *model.Document:
		switch f {
		case Docx:
			return docx.Write(w, m, dir)
		case Odt:
			return odt.Write(w, m)
		}
	case *model.Presentation:
		switch f {
		case Pptx:
			return pptx.Write(w, m, dir)
		case Odp:
			return odp.Write(w, m)
		}
	case *model.Workbook:
		switch f {
		case Xlsx:
			return xlsx.Write(w, m, dir)
		case Ods:
			return ods.Write(w, m)
		}
	}
	return fmt.Errorf("writing %v: %w", f, ErrUnsupported)
}
