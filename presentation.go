package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/model"
)

// Presentation is a slide show: Odp or Pptx, which kells writes and reads,
// or Ppt, which it reads.
type Presentation struct {
	format Format
	model  model.Presentation
}

// NewPresentation returns an empty presentation in format, Odp or Pptx.
func NewPresentation(format Format) (*Presentation, error) {
	if err := checkNew(format, presentation); err != nil {
		return nil, err
	}
	return &Presentation{format: format}, nil
}

// Format returns the format of the presentation, the one it was created in.
func (p *Presentation) Format() Format { return p.format }

// Save writes the presentation to the file at path, in the format its
// extension names: .odp or .pptx. When that format is not the format of
// the presentation, Save converts the presentation; the presentation keeps its format.
func (p *Presentation) Save(path string) error {
	f, err := saveFormat(path, presentation)
	if err != nil {
		return err
	}
	if err := saveFile(path, func(w io.Writer) error { return writePresentation(w, &p.model, f) }); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the presentation to w, in its format.
func (p *Presentation) Write(w io.Writer) error {
	if err := writePresentation(w, &p.model, p.format); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}

// writePresentation writes m to w in f, a format kells writes presentations in.
func writePresentation(w io.Writer, m *model.Presentation, f Format) error {
	return notWritten(f)
}
