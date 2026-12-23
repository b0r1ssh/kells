package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
)

// file is what documents, presentations and workbooks share: their format,
// their model, the protection their package is saved with, and the formats
// of their kind, which they are saved in.
type file[M codec.Model] struct {
	format     Format
	model      M
	protection protection
	formats    map[Format]codec.Reader[M]
}

// A sharer gives what the models of every kind hold: see model.File.
type sharer interface{ Shared() *model.File }

var (
	_ sharer = (*model.Document)(nil)
	_ sharer = (*model.Presentation)(nil)
	_ sharer = (*model.Workbook)(nil)
)

// shared returns what the model holds as the models of every kind do. The
// assertion holds: M is one of the models, which all give it, as the
// checks above make sure.
func (f *file[M]) shared() *model.File { return any(&f.model).(sharer).Shared() }

// Format returns the format of the file, the one it was created in.
func (f *file[M]) Format() Format { return f.format }

// SetPassword sets the password that Save and Write encrypt the file with:
// a docx, pptx or xlsx file as AgileAES256 does, an odt, odp or ods file as
// ODFAES256GCM does, unless enc chooses another encryption for the format
// it is saved in; each encryption applies to the formats of its family. An
// empty password removes the protection. A file opened with its password
// keeps it until SetPassword changes it, and the encryption it was read
// with, unless enc chooses another.
func (f *file[M]) SetPassword(password string, enc ...Encryption) { f.protection.set(password, enc) }

// SetModifyPassword sets the password office suites ask before they let
// the file be changed: without it, Office and LibreOffice open it
// read-only. The file keeps only a hash of the password, in the form of
// each format, which kells does not check: it keeps it when saved in
// another format. An empty password removes the protection. Unlike
// SetPassword, it encrypts nothing. It fails where Go cannot hash the
// password, in its FIPS 140-only mode, which refuses the SHA-1 of the hash
// of LibreOffice.
func (f *file[M]) SetModifyPassword(password string) error {
	hs, err := modifyPassword(password)
	if err != nil {
		return err
	}
	f.shared().ModifyPassword = hs
	return nil
}

// HasModifyPassword reports whether office suites ask a password before
// they let the file be changed. A file read from one that asks a password
// keeps it when saved in a format of the same family, but not in another,
// whose hash differs, unless SetModifyPassword sets it again.
func (f *file[M]) HasModifyPassword() bool { return len(f.shared().ModifyPassword) > 0 }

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
// see Document, Presentation and Workbook.
func (f *file[M]) Save(path string) error {
	format, err := saveFormat(path, f.format.kind())
	if err != nil {
		return err
	}
	dir := saveDir(path)
	if err := saveFile(path, func(w io.Writer) error {
		return f.protection.write(w, format, func(w io.Writer) error { return writeModel(w, &f.model, format, f.formats, dir) })
	}); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the file to w, in its format, with what it keeps of the file
// it was read from, as Save. Not knowing where the file goes, it keeps
// relative links to pictures as they are, which Word and PowerPoint do not
// find: save the file with Save, or link to full paths or URLs.
func (f *file[M]) Write(w io.Writer) error {
	if err := f.protection.write(w, f.format, func(w io.Writer) error { return writeModel(w, &f.model, f.format, f.formats, "") }); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}
