// Package docx writes the documents of Word: docx.
package docx

import (
	"io"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsW = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

	documentName = "word/document.xml"
	// ContentType is the content type of the main part of a docx file.
	ContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
)

// Write writes d to w as a docx file.
func Write(w io.Writer, d *model.Document) error {
	props, rels := opc.Properties(&d.Meta)
	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: documentName}}, rels...)),
		{Name: documentName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writeDocument(x, d) })},
	}
	return opc.Write(w, append(parts, props...))
}

func writeDocument(x *xmlx.Writer, d *model.Document) {
	x.Start("w:document")
	x.Attr("xmlns:w", nsW)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Start("w:body")
	for _, b := range d.Body {
		if p, ok := b.(*model.Paragraph); ok {
			writeParagraph(x, p)
		}
	}
	x.End()
	x.End()
}

func writeParagraph(x *xmlx.Writer, p *model.Paragraph) {
	x.Start("w:p")
	for _, r := range p.Runs {
		if r.Text == "" {
			continue
		}
		x.Start("w:r")
		writeText(x, r.Text)
		x.End()
	}
	x.End()
}

// writeText writes the text of a run: w:t for its pieces of text, w:tab
// for its tabs and w:br for its line breaks.
func writeText(x *xmlx.Writer, text string) {
	start := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c != '\t' && c != '\n' {
			continue
		}
		writeT(x, text[start:i])
		if c == '\t' {
			x.Start("w:tab")
		} else {
			x.Start("w:br")
		}
		x.End()
		start = i + 1
	}
	writeT(x, text[start:])
}

// writeT writes a piece of text without tabs nor line breaks. Word drops
// the spaces at the ends of a w:t unless told to keep them.
func writeT(x *xmlx.Writer, s string) {
	if s == "" {
		return
	}
	x.Start("w:t")
	if s[0] == ' ' || s[len(s)-1] == ' ' || strings.Contains(s, "  ") {
		x.Attr("xml:space", "preserve")
	}
	x.Text(s)
	x.End()
}
