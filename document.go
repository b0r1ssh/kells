package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/docx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odt"
)

// Document is a text document: Odt or Docx, which kells writes and reads,
// or Doc, which it reads.
type Document struct {
	format     Format
	model      model.Document
	protection protection
}

// NewDocument returns an empty document in format, Odt or Docx. Its
// properties give the time it was created as its dates of creation and of
// modification, revision 1 and kells as its application. It has the styles
// that Word and LibreOffice both build in: Normal, Heading 1 to 9, Title
// and Subtitle, which render the same in both: Calibri of 11 points,
// which LibreOffice shows with Carlito, of the same size.
func NewDocument(format Format) (*Document, error) {
	if err := checkNew(format, document); err != nil {
		return nil, err
	}
	return &Document{format: format, model: model.Document{
		Meta:             newMeta(),
		DefaultRun:       model.DefaultRun,
		DefaultParagraph: model.DefaultParagraph,
		Styles:           model.BuiltinStyles(),
	}}, nil
}

// Format returns the format of the document, the one it was created in.
func (d *Document) Format() Format { return d.format }

// SetPassword sets the password that Save and Write encrypt the document
// with: a docx file as AgileAES256 does, an odt file as ODFAES256GCM does,
// unless enc chooses another encryption for the format it is saved in;
// each encryption applies to the formats of its family. An empty password
// removes the protection. A document opened with its password keeps it
// until SetPassword changes it, and the encryption it was read with,
// unless enc chooses another.
func (d *Document) SetPassword(password string, enc ...Encryption) { d.protection.set(password, enc) }

// AddParagraph adds a paragraph of text at the end of the document. In
// text, "\t" is a tab, and "\n", "\r\n" or "\r" a line break.
func (d *Document) AddParagraph(text string) *Paragraph {
	p := newParagraph(text)
	d.model.Body = append(d.model.Body, p)
	return wrapParagraph(p, &d.model)
}

// Paragraphs returns the paragraphs of the document, in order.
func (d *Document) Paragraphs() []*Paragraph {
	var ps []*Paragraph
	for _, b := range d.model.Body {
		if p, ok := b.(*model.Paragraph); ok {
			ps = append(ps, wrapParagraph(p, &d.model))
		}
	}
	return ps
}

// SetProperties replaces the properties of the document by p, after
// checking them: a field left empty is cleared. To change one property,
// read them with Properties, change it, then set them back.
func (d *Document) SetProperties(p Properties) error { return setProperties(&d.model.Meta, p) }

// Properties returns the properties of the document.
func (d *Document) Properties() Properties { return propertiesOf(&d.model.Meta) }

// SetCustomProperty sets the custom property name to value, which is a
// string, an integer, a float, a bool or a time.Time. A property of that
// name keeps its place; a new one goes after the others.
func (d *Document) SetCustomProperty(name string, value any) error {
	return setCustom(&d.model.Meta, name, value)
}

// DeleteCustomProperty removes the custom property name. It fails when the
// document has no custom property of that name.
func (d *Document) DeleteCustomProperty(name string) error {
	return deleteCustom(&d.model.Meta, name)
}

// CustomProperties returns the custom properties of the document, in their
// order. Integers come as int64, floats as float64.
func (d *Document) CustomProperties() []CustomProperty { return customOf(&d.model.Meta) }

// Touch records a save of the document by the person called by, as office
// suites do on each save: the date of modification becomes now, the
// revision goes up by one and, when by is not empty, by becomes the last
// author. Save does not call it.
func (d *Document) Touch(by string) { touch(&d.model.Meta, by) }

// Save writes the document to the file at path, in the format its
// extension names: .odt or .docx. When that format is not the format of
// the document, Save converts the document; the document keeps its format.
// In a docx file, linked pictures at a relative path point to the full path
// from the folder of the file, as Word finds them only so. A document read
// from a file, saved in the format of that file, keeps the parts of it
// kells does not model and nothing in its text points to: the theme, the
// font table, the web settings, the custom XML and the building blocks of
// a docx file; the settings, the configuration of the user interface, the
// macros and the RDF metadata of an odt file.
func (d *Document) Save(path string) error {
	f, err := saveFormat(path, document)
	if err != nil {
		return err
	}
	dir := saveDir(path)
	if err := saveFile(path, func(w io.Writer) error {
		return d.protection.write(w, f, func(w io.Writer) error { return writeDocument(w, &d.model, f, dir) })
	}); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the document to w, in its format, with the parts kept of
// the file it was read from, as Save. Not knowing where the file goes, it
// keeps relative links to pictures as they are, which Word does not find:
// save the file with Save, or link to full paths or URLs.
func (d *Document) Write(w io.Writer) error {
	if err := d.protection.write(w, d.format, func(w io.Writer) error { return writeDocument(w, &d.model, d.format, "") }); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}

// writeDocument writes m to w in f, a format kells writes documents in.
func writeDocument(w io.Writer, m *model.Document, f Format, dir string) error {
	switch f {
	case Docx:
		return docx.Write(w, m, dir)
	case Odt:
		return odt.Write(w, m)
	}
	return fmt.Errorf("writing %v: %w", f, ErrUnsupported)
}
