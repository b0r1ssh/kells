package odp

import (
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// newGraphicStyles names the graphic styles of the shapes of p but its
// placeholders, which take presentation styles: of those, and of the
// backgrounds of the slides, it keeps the gradients, dashes and pictures
// of their paint, the pictures in pics.
func newGraphicStyles(p *model.Presentation, pics *odf.Pictures) *odf.Graphics {
	g := odf.NewGraphics(p.Theme, "", false, pics)
	for _, s := range p.Slides {
		g.AddFill(&s.Background)
		for sh := range model.AllShapes(s.Shapes) {
			switch {
			case sh.Placeholder != model.NoPlaceholder:
				g.AddPaint(sh)
			case sh.Kind != model.GroupShape:
				g.Add(sh)
			}
		}
	}
	return g
}
