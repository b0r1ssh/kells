package odt

import (
	"github.com/b0r1ssh/kells/internal/odf"
)

// shared is what the body and the headers and footers of a document share:
// the pictures of the drawings, Pictures/picture1.png..., and of the
// bullets, Pictures/image1.png..., and the counts of the frames and of the
// pieces of lists, which name them.
type shared struct {
	drawings, bullets odf.Pictures
	frames, lists     int
}

func newShared() *shared {
	return &shared{drawings: odf.Pictures{Base: "picture"}, bullets: odf.Pictures{Base: "image"}}
}

// parts returns the files of the pictures.
func (sh *shared) parts() []odf.Part { return append(sh.bullets.Parts(), sh.drawings.Parts()...) }
