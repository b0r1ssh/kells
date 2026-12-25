package pptx

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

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

// slideLinks are the relationships the shapes of a slide refer to, by
// their IDs: those of the hyperlinks of their text, by target, and those
// of their pictures and of what a click on them does, by shape; a jump of
// the slide show, which needs none, has "".
type slideLinks struct {
	text     map[string]string
	pictures map[*model.Shape]string
	fills    map[*model.Shape]string // the pictures of their fills
	clicks   map[*model.Shape]string
	ids      map[*model.Shape]int // the IDs of the shapes, which connectors join them by
}

// slideRelsOf returns the relationships of slide s after the first, which
// goes to its layout: those of the targets of its hyperlinks, then those
// of its pictures, in the presentation or out of it, then those of the
// clicks on its shapes, to links, programs and the slides of slides; with
// their IDs.
func slideRelsOf(s *model.Slide, m *media, dir string, slides map[*model.Slide]int) (sl *slideLinks, rels []opc.Rel) {
	sl = &slideLinks{text: map[string]string{}, pictures: map[*model.Shape]string{}, fills: map[*model.Shape]string{},
		clicks: map[*model.Shape]string{}}
	links, pictures := sl.text, sl.pictures
	next := func() string { return "rId" + strconv.Itoa(len(rels)+2) }
	for sh := range model.AllShapes(s.Shapes) {
		for _, p := range shapeParagraphs(sh) {
			for _, r := range p.Runs {
				if r.Link != "" && links[r.Link] == "" {
					links[r.Link] = next()
					rels = append(rels, opc.Rel{ID: links[r.Link], Type: opc.RelHyperlink, Target: r.Link, External: true})
				}
			}
		}
	}
	targets := map[string]string{}
	for sh := range model.AllShapes(s.Shapes) {
		if pic := model.FilledPicture(sh); pic != nil {
			target := "../media/" + m.name(pic)[len("ppt/media/"):]
			if targets[target] == "" {
				targets[target] = next()
				rels = append(rels, opc.Rel{ID: targets[target], Type: opc.RelImage, Target: target})
			}
			sl.fills[sh] = targets[target]
		}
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
			rels = append(rels, opc.Rel{ID: targets[target], Type: opc.RelImage, Target: target, External: external})
		}
		pictures[sh] = targets[target]
	}
	clicks := map[string]string{}
	for sh := range model.AllShapes(s.Shapes) {
		a := sh.Action
		key := ""
		switch a.Kind {
		case model.NoAction:
			continue
		case model.LinkAction, model.ProgramAction:
			key = "\x00" + a.Target
		case model.SlideAction:
			i, ok := slides[a.Slide]
			if !ok {
				continue // a slide no longer in the presentation
			}
			key = slideName(i)
		default:
			sl.clicks[sh] = "" // a jump of the slide show
			continue
		}
		if clicks[key] == "" {
			clicks[key] = next()
			rel := dml.ClickRel(clicks[key], a)
			if a.Kind == model.SlideAction {
				rel = opc.Rel{ID: clicks[key], Type: relSlide, Target: key[len("ppt/slides/"):]}
			}
			rels = append(rels, rel)
		}
		sl.clicks[sh] = clicks[key]
	}
	return sl, rels
}

// writePicture writes the picture sh, of shape ID id, its picture held in
// the presentation or linked to.
func writePicture(x *xmlx.Writer, sh *model.Shape, id int, rel string, sl *slideLinks) {
	x.Start("p:pic")
	x.Start("p:nvPicPr")
	writeNonVisual(x, id, "Picture "+strconv.Itoa(id-1), sh, sl)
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
	dml.WriteShapeProperties(x, "p:spPr", sh, sl.fills[sh])
	x.End()
}
