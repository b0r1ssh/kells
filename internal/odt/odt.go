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

func writeContent(x *xmlx.Writer, d *model.Document) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("office:version", odf.Version)
	x.Start("office:body")
	x.Start("office:text")
	for _, b := range d.Body {
		if p, ok := b.(*model.Paragraph); ok {
			writeParagraph(x, p)
		}
	}
	x.End()
	x.End()
	x.End()
}

func writeParagraph(x *xmlx.Writer, p *model.Paragraph) {
	x.Start("text:p")
	afterSpace := true
	for _, r := range p.Runs {
		afterSpace = odf.WriteText(x, r.Text, afterSpace)
	}
	x.End()
}
