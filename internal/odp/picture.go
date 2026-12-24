package odp

import (
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// picturesOf names the pictures of the shapes of p: Pictures/image1.png...
func picturesOf(p *model.Presentation) *odf.Pictures {
	ps := &odf.Pictures{Base: "image"}
	for _, s := range p.Slides {
		for sh := range model.AllShapes(s.Shapes) {
			if sh.Picture != nil {
				ps.Name(sh.Picture)
			}
		}
	}
	return ps
}
