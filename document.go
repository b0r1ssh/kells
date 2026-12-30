package kells

import (
	"github.com/b0r1ssh/kells/internal/model"
)

// Document is a text document: Odt or Docx, which kells writes and reads,
// or Doc, which it reads. A document read from a file, saved in the format
// of that file, keeps the parts of it kells does not model and nothing in
// its text points to: the effects of the theme, the font table, the web
// settings, the custom XML and the building blocks of a docx file, with the
// settings and the latent styles it does not model; the settings, the
// configuration of the user interface, the macros and the RDF metadata of an
// odt file.
type Document struct {
	file
	model *model.Document
}

// newDocument returns the document of the model m, of a file in format saved
// again with the protection prot.
func newDocument(format Format, m *model.Document, prot protection) *Document {
	return &Document{file: file{format: format, protection: prot, anyModel: m}, model: m}
}

// NewDocument returns an empty document in format, Odt or Docx. Its
// properties give the time it was created as its dates of creation and of
// modification, revision 1 and kells as its application. It has the styles
// that Word and LibreOffice both build in: Normal, Heading 1 to 9, Title
// and Subtitle, which render the same in both, in the fonts of its theme:
// Calibri, of 11 points in Normal, which LibreOffice shows with Carlito, of
// the same size.
func NewDocument(format Format) (*Document, error) {
	if err := checkNew(format, document); err != nil {
		return nil, err
	}
	theme := model.DocumentTheme
	return newDocument(format, &model.Document{
		File:             model.File{Meta: newMeta(), Theme: &theme},
		DefaultRun:       model.DefaultRun,
		DefaultParagraph: model.DefaultParagraph,
		Styles:           model.BuiltinStyles(),
	}, protection{}), nil
}

// AddParagraph adds a paragraph of text at the end of the document. In
// text, "\t" is a tab, and "\n", "\r\n" or "\r" a line break.
func (d *Document) AddParagraph(text string) *Paragraph {
	p := newParagraph(text)
	d.model.Body = append(d.model.Body, p)
	return wrapParagraph(p, d.model)
}

// Paragraphs returns the paragraphs of the document, in order.
func (d *Document) Paragraphs() []*Paragraph {
	var ps []*Paragraph
	for _, b := range d.model.Body {
		if p, ok := b.(*model.Paragraph); ok {
			ps = append(ps, wrapParagraph(p, d.model))
		}
	}
	return ps
}
