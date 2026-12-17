package odp

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// pictures names the pictures a presentation holds Pictures/image1.png...,
// each picture once.
type pictures struct {
	list []*model.Picture
}

func picturesOf(p *model.Presentation) *pictures {
	ps := &pictures{}
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			if sh.Picture != nil {
				ps.name(sh.Picture)
			}
		}
	}
	return ps
}

// name returns the path of pic in the package, adding it the first time.
func (ps *pictures) name(pic *model.Picture) string {
	i := 0
	for ; i < len(ps.list); i++ {
		if p := ps.list[i]; p == pic || bytes.Equal(p.Data, pic.Data) {
			break
		}
	}
	if i == len(ps.list) {
		ps.list = append(ps.list, pic)
	}
	return "Pictures/image" + strconv.Itoa(i+1) + "." + ps.list[i].Type.Extension()
}

// parts returns the files of the pictures.
func (ps *pictures) parts() []odf.Part {
	parts := make([]odf.Part, len(ps.list))
	for i, p := range ps.list {
		data := p.Data
		parts[i] = odf.Part{Name: ps.name(p), MediaType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}

// href returns the xlink:href of the picture of sh, "" for none.
func (ps *pictures) href(sh *model.Shape) string {
	if sh.Picture != nil {
		return ps.name(sh.Picture)
	}
	return odf.Href(sh.PictureLink)
}

// writeDesc writes the alternative text of sh, when it has one.
func writeDesc(x *xmlx.Writer, sh *model.Shape) {
	if sh.Alt != "" {
		x.Start("svg:desc")
		x.Text(sh.Alt)
		x.End()
	}
}
