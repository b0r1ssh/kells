package pptx

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const relImage = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"

// media names the pictures of a presentation ppt/media/image1.png...,
// each picture once.
type media struct {
	pictures []*model.Picture
}

// name returns the part of pic, adding it the first time.
func (m *media) name(pic *model.Picture) string {
	i := 0
	for ; i < len(m.pictures); i++ {
		if p := m.pictures[i]; p == pic || bytes.Equal(p.Data, pic.Data) {
			break
		}
	}
	if i == len(m.pictures) {
		m.pictures = append(m.pictures, pic)
	}
	return "ppt/media/image" + strconv.Itoa(i+1) + "." + m.pictures[i].Type.Extension()
}

// parts returns the parts of the pictures.
func (m *media) parts() []opc.Part {
	parts := make([]opc.Part, len(m.pictures))
	for i, p := range m.pictures {
		data := p.Data
		parts[i] = opc.Part{Name: m.name(p), ContentType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}

// slideRelsOf returns the relationships of slide s after the first, which
// goes to its layout: those of the targets of its hyperlinks, then those
// of its pictures, in the presentation or out of it; with their IDs, by
// target and by picture.
func slideRelsOf(s *model.Slide, m *media, dir string) (links map[string]string, pictures map[*model.Shape]string, rels []opc.Rel) {
	links, pictures = map[string]string{}, map[*model.Shape]string{}
	next := func() string { return "rId" + strconv.Itoa(len(rels)+2) }
	for _, sh := range s.Shapes {
		for _, p := range shapeParagraphs(sh) {
			for _, r := range p.Runs {
				if r.Link != "" && links[r.Link] == "" {
					links[r.Link] = next()
					rels = append(rels, opc.Rel{ID: links[r.Link], Type: relHyperlink, Target: r.Link, External: true})
				}
			}
		}
	}
	targets := map[string]string{}
	for _, sh := range s.Shapes {
		if sh.Kind != model.PictureShape {
			continue
		}
		target, external := opc.LinkTarget(sh.PictureLink, dir), true
		if sh.Picture != nil {
			target, external = "../media/"+m.name(sh.Picture)[len("ppt/media/"):], false
		}
		if target == "" {
			continue
		}
		if targets[target] == "" {
			targets[target] = next()
			rels = append(rels, opc.Rel{ID: targets[target], Type: relImage, Target: target, External: external})
		}
		pictures[sh] = targets[target]
	}
	return links, pictures, rels
}

// writePicture writes the picture sh, of shape ID id, its picture held in
// the presentation or linked to.
func writePicture(x *xmlx.Writer, sh *model.Shape, id int, rel string) {
	x.Start("p:pic")
	x.Start("p:nvPicPr")
	writeNonVisual(x, id, "Picture "+strconv.Itoa(id-1), sh.Alt)
	x.Raw(`<p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/>`)
	x.End()
	x.Start("p:blipFill")
	x.Start("a:blip")
	if sh.Picture != nil {
		x.Attr("r:embed", rel)
	} else {
		x.Attr("r:link", rel)
	}
	x.End()
	x.Raw(`<a:stretch><a:fillRect/></a:stretch>`)
	x.End()
	writeShapeProperties(x, sh)
	x.End()
}
