package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/model"
)

// Document is a text document: Odt or Docx, which kells writes and reads,
// or Doc, which it reads.
type Document struct {
	format Format
	model  model.Document
}

// NewDocument returns an empty document in format, Odt or Docx.
func NewDocument(format Format) (*Document, error) {
	if err := checkNew(format, document); err != nil {
		return nil, err
	}
	return &Document{format: format}, nil
}

// Format returns the format of the document, the one it was created in.
func (d *Document) Format() Format { return d.format }

// Save writes the document to the file at path, in the format its
// extension names: .odt or .docx. When that format is not the format of
// the document, Save converts the document; the document keeps its format.
func (d *Document) Save(path string) error {
	f, err := saveFormat(path, document)
	if err != nil {
		return err
	}
	if err := saveFile(path, func(w io.Writer) error { return writeDocument(w, &d.model, f) }); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the document to w, in its format.
func (d *Document) Write(w io.Writer) error {
	if err := writeDocument(w, &d.model, d.format); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}

// writeDocument writes m to w in f, a format kells writes documents in.
func writeDocument(w io.Writer, m *model.Document, f Format) error {
	return notWritten(f)
}
