package odf

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
)

// Pictures names the pictures of one use in the package, each once:
// Pictures/ then Base and their number, Pictures/image1.png...
type Pictures struct {
	Base string
	list []*model.Picture
}

// Name returns the path of pic in the package, adding it the first time.
func (ps *Pictures) Name(pic *model.Picture) string {
	if name := ps.Find(pic); name != "" {
		return name
	}
	ps.list = append(ps.list, pic)
	return ps.Find(pic)
}

// Find returns the path of pic in the package, "" when it has none.
func (ps *Pictures) Find(pic *model.Picture) string {
	for i, p := range ps.list {
		if p == pic || bytes.Equal(p.Data, pic.Data) {
			return "Pictures/" + ps.Base + strconv.Itoa(i+1) + "." + p.Type.Extension()
		}
	}
	return ""
}

// Href returns the xlink:href of the picture of sh, held in the package or
// linked to, "" for none.
func (ps *Pictures) Href(sh *model.Shape) string {
	if sh.Picture != nil {
		return ps.Name(sh.Picture)
	}
	return Href(sh.PictureLink)
}

// Parts returns the files of the pictures.
func (ps *Pictures) Parts() []Part {
	parts := make([]Part, len(ps.list))
	for i, p := range ps.list {
		data := p.Data
		parts[i] = Part{Name: ps.Find(p), MediaType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}
