package pptx

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// writePicture writes the picture sh, of shape ID id, its picture held in
// the presentation or linked to.
func writePicture(x *xmlx.Writer, sh *model.Shape, id int, rel string, pl *pageLinks) {
	x.Start("p:pic")
	x.Start("p:nvPicPr")
	writeNonVisual(x, id, "Picture "+strconv.Itoa(id-1), sh, pl)
	x.Raw(`<p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr>`)
	writeRole(x, sh, pl)
	x.End()
	dml.WritePictureFill(x, "p:blipFill", sh, rel)
	dml.WriteShapeProperties(x, "p:spPr", sh, pl.fills[sh])
	x.End()
}
