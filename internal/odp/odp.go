// Package odp writes the presentations of LibreOffice Impress: odp.
package odp

import (
	"io"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Write writes p to w as an odp file.
func Write(w io.Writer, p *model.Presentation) error {
	return odf.Write(w, odf.MediaPresentation, []odf.Part{
		{Name: "content.xml", Write: odf.XML(writeContent)},
		odf.MetaPart(&p.Meta),
	})
}

func writeContent(x *xmlx.Writer) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:draw", odf.NSDraw)
	x.Attr("xmlns:presentation", odf.NSPresentation)
	x.Attr("office:version", odf.Version)
	x.Start("office:body")
	x.Start("office:presentation")
	x.End()
	x.End()
	x.End()
}
