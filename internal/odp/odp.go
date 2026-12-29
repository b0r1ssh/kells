// Package odp writes and reads the presentations of LibreOffice Impress: odp.
package odp

import (
	"io"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// formatName names odp in the parts a presentation keeps of its file, and evenLines, in
// its fragments, whether the size of the text alone gives the height of its lines.
const formatName, evenLines = "odp", "font-independent-line-spacing"

// Codec reads and writes odp files: see [codec.Codec].
type Codec struct{}

// Write writes p to w as an odp file: a master page for each of its masters and for each
// layout that draws or formats something of its own, with the files p keeps of the odp
// file it was read from.
func (Codec) Write(w io.Writer, p *model.Presentation, _ codec.Options) error {
	d := newDeck(p)
	parts := append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(d.writeContent)},
		{Name: "styles.xml", Write: odf.XML(d.writeStyles)},
		odf.MetaPart(&p.Meta),
	}, d.pictures.Parts()...)
	parts = append(parts, odf.Kept(p.Original, formatName, parts)...)
	return odf.Write(w, odf.MediaPresentation, odf.WithModifyPassword(parts, model.ODFHash(p.ModifyPassword)))
}
