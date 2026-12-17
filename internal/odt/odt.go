// Package odt writes the documents of LibreOffice Writer: odt.
package odt

import (
	"io"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Write writes d to w as an odt file.
func Write(w io.Writer, d *model.Document) error {
	return odf.Write(w, odf.MediaText, []odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, d) })},
		odf.MetaPart(&d.Meta),
	})
}

// writeContent writes content.xml: the fonts and the automatic styles of
// the formats of the document, then its body.
func writeContent(x *xmlx.Writer, d *model.Document) {
	styles := odf.NewStyles()
	for _, b := range d.Body {
		if p, ok := b.(*model.Paragraph); ok {
			styles.Add(p)
		}
	}
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:xlink", odf.NSXLink)
	x.Attr("office:version", odf.Version)
	styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	styles.WriteStyles(x)
	x.End()
	x.Start("office:body")
	x.Start("office:text")
	for _, b := range d.Body {
		if p, ok := b.(*model.Paragraph); ok {
			x.Start("text:p")
			if name := styles.Paragraph(p); name != "" {
				x.Attr("text:style-name", name)
			}
			styles.WriteRuns(x, p.Runs)
			x.End()
		}
	}
	x.End()
	x.End()
	x.End()
}
