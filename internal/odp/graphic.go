package odp

import (
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// newGraphicStyles names the graphic styles of the shapes of p but its
// placeholders, which take presentation styles.
func newGraphicStyles(p *model.Presentation) *odf.Graphics {
	g := odf.NewGraphics("", false)
	for _, s := range p.Slides {
		for sh := range model.AllShapes(s.Shapes) {
			if sh.Placeholder == model.NoPlaceholder && sh.Kind != model.GroupShape {
				g.Add(sh)
			}
		}
	}
	return g
}
