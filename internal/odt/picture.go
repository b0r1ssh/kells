package odt

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// pictureSet names the pictures of one use in the package, each once:
// Pictures/<base>1.png...
type pictureSet struct {
	base string
	list []*model.Picture
}

// name returns the path of pic in the package, adding it the first time.
func (ps *pictureSet) name(pic *model.Picture) string {
	if name := ps.find(pic); name != "" {
		return name
	}
	ps.list = append(ps.list, pic)
	return ps.find(pic)
}

// find returns the path of pic in the package, "" when it has none.
func (ps *pictureSet) find(pic *model.Picture) string {
	for i, p := range ps.list {
		if p == pic || bytes.Equal(p.Data, pic.Data) {
			return "Pictures/" + ps.base + strconv.Itoa(i+1) + "." + p.Type.Extension()
		}
	}
	return ""
}

// parts returns the files of the pictures.
func (ps *pictureSet) parts() []odf.Part {
	parts := make([]odf.Part, len(ps.list))
	for i, p := range ps.list {
		data := p.Data
		parts[i] = odf.Part{Name: ps.find(p), MediaType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}

// shared is what the body and the headers and footers of a document share:
// the pictures of the drawings, Pictures/picture1.png..., and of the
// bullets, Pictures/image1.png..., and the counts of the frames and of the
// pieces of lists, which name them.
type shared struct {
	drawings, bullets pictureSet
	frames, lists     int
}

func newShared() *shared {
	return &shared{drawings: pictureSet{base: "picture"}, bullets: pictureSet{base: "image"}}
}

// parts returns the files of the pictures.
func (sh *shared) parts() []odf.Part { return append(sh.bullets.parts(), sh.drawings.parts()...) }
