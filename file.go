package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
)

// fileModel is the model of a kind of file, by pointer.
type fileModel interface {
	codec.Model
	anyModel
}

// anyModel is the model of a file of any kind: it gives what they all hold,
// tells the names its styles take, and removes the styles of its tables.
type anyModel interface {
	model.Colored
	HasStyle(name string) bool
	RemoveTableStyle(s *model.TableStyle)
}

// file is what documents, presentations and workbooks share: their format,
// their model, the protection their package is saved with, and the formats
// of their kind, which they are saved in.
type file[M fileModel] struct {
	format     Format
	model      M
	protection protection
	formats    map[Format]codec.Reader[M]
}

// shared returns what the model holds as the models of every kind do.
func (f *file[M]) shared() *model.File { return f.model.Shared() }

// Format returns the format of the file, the one it was created in.
func (f *file[M]) Format() Format { return f.format }

// SetProperties replaces the properties of the file by p, after checking
// them: a field left empty is cleared. To change one property, read them
// with Properties, change it, then set them back.
func (f *file[M]) SetProperties(p Properties) error { return setProperties(&f.shared().Meta, p) }

// Properties returns the properties of the file.
func (f *file[M]) Properties() Properties { return propertiesOf(&f.shared().Meta) }

// SetCustomProperty sets the custom property name to value, which is a
// string, an integer, a float, a bool or a time.Time. A property of that
// name keeps its place; a new one goes after the others.
func (f *file[M]) SetCustomProperty(name string, value any) error {
	return setCustom(&f.shared().Meta, name, value)
}

// DeleteCustomProperty removes the custom property name. It fails when the
// file has no custom property of that name.
func (f *file[M]) DeleteCustomProperty(name string) error {
	return deleteCustom(&f.shared().Meta, name)
}

// CustomProperties returns the custom properties of the file, in their
// order. Integers come as int64, floats as float64.
func (f *file[M]) CustomProperties() []CustomProperty { return customOf(&f.shared().Meta) }

// Touch records a save of the file by the person called by, as office
// suites do on each save: the date of modification becomes now, the
// revision goes up by one and, when by is not empty, by becomes the last
// author. Save does not call it.
func (f *file[M]) Touch(by string) { touch(&f.shared().Meta, by) }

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
func (f *file[M]) Save(path string, opts ...Option) error {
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
		return p.write(w, format, func(w io.Writer) error { return writeModel(w, f.model, format, f.formats, dir) })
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
func (f *file[M]) Write(w io.Writer, opts ...Option) error {
	p, err := f.protection.with(optionsOf(opts))
	if err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	if err := p.write(w, f.format, func(w io.Writer) error { return writeModel(w, f.model, f.format, f.formats, "") }); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}
