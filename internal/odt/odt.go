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
		{Name: "content.xml", Write: odf.XML(writeContent)},
		odf.MetaPart(&d.Meta),
	})
}

func writeContent(x *xmlx.Writer) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("office:version", odf.Version)
	x.Start("office:body")
	x.Start("office:text")
	x.End()
	x.End()
	x.End()
}
