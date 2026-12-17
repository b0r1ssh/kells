package kells

import (
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Paragraph is a paragraph of text, of a document or of a text box.
type Paragraph struct {
	model *model.Paragraph
}

// Text returns the text of the paragraph, with its tabs ("\t") and line
// breaks ("\n").
func (p *Paragraph) Text() string { return p.model.Text() }

// newParagraph returns a paragraph of text, in which "\t" is a tab and
// "\n", "\r\n" or "\r" a line break.
func newParagraph(text string) *model.Paragraph {
	text = normalizeNewlines(text)
	if text == "" {
		return &model.Paragraph{}
	}
	return &model.Paragraph{Runs: []model.Run{{Text: text}}}
}

// normalizeNewlines turns the line breaks of text into "\n".
func normalizeNewlines(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}
