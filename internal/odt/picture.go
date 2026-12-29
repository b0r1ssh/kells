package odt

import (
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// shared is what the body and the headers and footers of a document share:
// the pictures of the drawings, Pictures/picture1.png..., and of the
// bullets, Pictures/image1.png..., and the counts of the frames and of the
// pieces of lists, which name them.
type shared struct {
	theme             *model.Theme
	drawings, bullets odf.Pictures
	frames, lists     int
	// stack is the place of each floating drawing among those of the
	// document, back to front, which its draw:z-index says.
	stack map[*model.Shape]int
}

func newShared(d *model.Document) *shared {
	sh := &shared{theme: d.Theme, drawings: odf.Pictures{Base: "picture"}, bullets: odf.Pictures{Base: "image"}, stack: map[*model.Shape]int{}}
	for i, s := range d.Floating() {
		sh.stack[s] = i
	}
	return sh
}

// parts returns the files of the pictures.
func (sh *shared) parts() []odf.Part { return append(sh.bullets.Parts(), sh.drawings.Parts()...) }
