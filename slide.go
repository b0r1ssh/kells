package kells

import (
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Slide is a slide of a presentation.
type Slide struct {
	model *model.Slide
}

// AddTextBox adds a text box of frame to the slide, holding text: one
// paragraph per line. A negative width or height counts as zero.
func (s *Slide) AddTextBox(frame Rect, text string) *TextBox {
	sh := &model.Shape{Frame: model.Rect{
		X:      int64(frame.X),
		Y:      int64(frame.Y),
		Width:  max(0, int64(frame.Width)),
		Height: max(0, int64(frame.Height)),
	}}
	for _, line := range strings.Split(normalizeNewlines(text), "\n") {
		sh.Paragraphs = append(sh.Paragraphs, newParagraph(line))
	}
	s.model.Shapes = append(s.model.Shapes, sh)
	return &TextBox{model: sh}
}

// TextBoxes returns the text boxes of the slide, from back to front.
func (s *Slide) TextBoxes() []*TextBox {
	boxes := make([]*TextBox, len(s.model.Shapes))
	for i, sh := range s.model.Shapes {
		boxes[i] = &TextBox{model: sh}
	}
	return boxes
}

// TextBox is a box of text on a slide.
type TextBox struct {
	model *model.Shape
}

// Frame returns the position and the size of the text box.
func (b *TextBox) Frame() Rect {
	f := b.model.Frame
	return Rect{X: Length(f.X), Y: Length(f.Y), Width: Length(f.Width), Height: Length(f.Height)}
}

// Text returns the text of the text box: its paragraphs, one per line.
func (b *TextBox) Text() string {
	lines := make([]string, len(b.model.Paragraphs))
	for i, p := range b.model.Paragraphs {
		lines[i] = p.Text()
	}
	return strings.Join(lines, "\n")
}

// AddParagraph adds a paragraph of text at the end of the text box. In
// text, "\t" is a tab and "\n" a line break, within the paragraph.
func (b *TextBox) AddParagraph(text string) *Paragraph {
	p := newParagraph(text)
	b.model.Paragraphs = append(b.model.Paragraphs, p)
	return wrapParagraph(p, nil)
}

// Paragraphs returns the paragraphs of the text box.
func (b *TextBox) Paragraphs() []*Paragraph {
	ps := make([]*Paragraph, len(b.model.Paragraphs))
	for i, p := range b.model.Paragraphs {
		ps[i] = wrapParagraph(p, nil)
	}
	return ps
}
