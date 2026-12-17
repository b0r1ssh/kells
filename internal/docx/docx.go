// Package docx writes the documents of Word: docx.
package docx

import (
	"io"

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
		{Name: documentName, ContentType: ContentType, Write: opc.XML(writeDocument)},
	}
	return opc.Write(w, append(parts, props...))
}

func writeDocument(x *xmlx.Writer) {
	x.Start("w:document")
	x.Attr("xmlns:w", nsW)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Start("w:body")
	x.End()
	x.End()
}
