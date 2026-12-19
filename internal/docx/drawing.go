package docx

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsWP  = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	nsA   = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsPic = "http://schemas.openxmlformats.org/drawingml/2006/picture"
)

// drawings gives the drawings of a document their IDs, unique in the
// document, their pictures their parts in word/media, each picture once,
// and their relationships, from the part of text they are in.
type drawings struct {
	dir      string                  // the folder of the file, for links
	ids      map[*model.Shape]int    // the docPr IDs, from 1
	rels     map[*model.Shape]string // the relationship of the picture
	pictures []*model.Picture
	parts    []opc.Part
}

func newDrawings(dir string) *drawings {
	return &drawings{dir: dir, ids: map[*model.Shape]int{}, rels: map[*model.Shape]string{}}
}

// add numbers the drawings of blocks, the text of one part, and returns
// the relationships of that part to their pictures.
func (dr *drawings) add(blocks []model.Block) []opc.Rel {
	var rels []opc.Rel
	targets := map[string]string{}
	model.Drawings(blocks, func(sh *model.Shape) {
		dr.ids[sh] = len(dr.ids) + 1
		target, external := opc.LinkTarget(sh.PictureLink, dr.dir), true
		if sh.Picture != nil {
			target, external = dr.media(sh.Picture), false
		}
		if target == "" {
			return
		}
		if targets[target] == "" {
			targets[target] = "rIdPicture" + strconv.Itoa(len(targets)+1)
			rels = append(rels, opc.Rel{ID: targets[target], Type: relImage, Target: target, External: external})
		}
		dr.rels[sh] = targets[target]
	})
	return rels
}

// media returns the target of pic from the document, media/picture1.png...,
// adding its part the first time.
func (dr *drawings) media(pic *model.Picture) string {
	i := 0
	for ; i < len(dr.pictures); i++ {
		if p := dr.pictures[i]; p == pic || bytes.Equal(p.Data, pic.Data) {
			break
		}
	}
	name := "media/picture" + strconv.Itoa(i+1) + "." + pic.Type.Extension()
	if i == len(dr.pictures) {
		dr.pictures = append(dr.pictures, pic)
		data := pic.Data
		dr.parts = append(dr.parts, opc.Part{Name: "word/" + name, ContentType: pic.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}})
	}
	return name
}

// writeDrawing writes the drawing sh in a run: a picture in the line of
// the text, or anchored to its paragraph, positioned from the column and
// the paragraph, the text flowing around it as its wrap says.
func (dr *drawings) writeDrawing(x *xmlx.Writer, sh *model.Shape) {
	rel := dr.rels[sh]
	if rel == "" {
		return
	}
	id := strconv.Itoa(dr.ids[sh])
	x.Start("w:r")
	x.Start("w:drawing")
	if sh.Wrap == model.WrapInline {
		x.Start("wp:inline")
		for _, a := range []string{"distT", "distB", "distL", "distR"} {
			x.Attr(a, "0")
		}
	} else {
		x.Start("wp:anchor")
		x.Attr("distT", "0")
		x.Attr("distB", "0")
		side := "114300" // an eighth of an inch on either side, as Word does
		if sh.Wrap != model.WrapSquare {
			side = "0"
		}
		x.Attr("distL", side)
		x.Attr("distR", side)
		x.Attr("simplePos", "0")
		x.AttrInt("relativeHeight", int64(251658240+dr.ids[sh]))
		if sh.Wrap == model.WrapBehind {
			x.Attr("behindDoc", "1")
		} else {
			x.Attr("behindDoc", "0")
		}
		x.Attr("locked", "0")
		x.Attr("layoutInCell", "1")
		x.Attr("allowOverlap", "1")
		x.Raw(`<wp:simplePos x="0" y="0"/>`)
		x.Raw(`<wp:positionH relativeFrom="column"><wp:posOffset>` + strconv.FormatInt(sh.Frame.X, 10) + `</wp:posOffset></wp:positionH>`)
		x.Raw(`<wp:positionV relativeFrom="paragraph"><wp:posOffset>` + strconv.FormatInt(sh.Frame.Y, 10) + `</wp:posOffset></wp:positionV>`)
	}
	x.Start("wp:extent")
	x.AttrInt("cx", sh.Frame.Width)
	x.AttrInt("cy", sh.Frame.Height)
	x.End()
	x.Raw(`<wp:effectExtent l="0" t="0" r="0" b="0"/>`)
	switch sh.Wrap {
	case model.WrapSquare:
		x.Raw(`<wp:wrapSquare wrapText="bothSides"/>`)
	case model.WrapTopBottom:
		x.Raw(`<wp:wrapTopAndBottom/>`)
	case model.WrapInFront, model.WrapBehind:
		x.Raw(`<wp:wrapNone/>`)
	}
	x.Start("wp:docPr")
	x.Attr("id", id)
	x.Attr("name", "Picture "+id)
	if sh.Alt != "" {
		x.Attr("descr", sh.Alt)
	}
	x.End()
	x.Raw(`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`)
	x.Raw(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>`)
	x.Raw(`<pic:nvPicPr><pic:cNvPr id="0" name="Picture ` + id + `"/><pic:cNvPicPr/></pic:nvPicPr>`)
	x.Start("pic:blipFill")
	x.Start("a:blip")
	if sh.Picture != nil {
		x.Attr("r:embed", rel)
	} else {
		x.Attr("r:link", rel)
	}
	x.End()
	x.Raw(`<a:stretch><a:fillRect/></a:stretch>`)
	x.End()
	x.Start("pic:spPr")
	x.Raw(`<a:xfrm><a:off x="0" y="0"/>`)
	x.Start("a:ext")
	x.AttrInt("cx", sh.Frame.Width)
	x.AttrInt("cy", sh.Frame.Height)
	x.End()
	x.Raw(`</a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`)
	if sh.HasLine {
		x.Start("a:ln")
		x.AttrInt("w", sh.LineWidth)
		x.Raw(`<a:solidFill><a:srgbClr val="` + sh.Line.Hex() + `"/></a:solidFill>`)
		x.End()
	}
	x.End()
	x.Raw(`</pic:pic></a:graphicData></a:graphic>`)
	x.End()
	x.End()
	x.End()
}
