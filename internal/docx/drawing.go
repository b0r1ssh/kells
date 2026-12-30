package docx

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsWP  = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	nsPic = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	nsWPS = "http://schemas.microsoft.com/office/word/2010/wordprocessingShape"
	nsWPG = "http://schemas.microsoft.com/office/word/2010/wordprocessingGroup"
	nsWPC = "http://schemas.microsoft.com/office/word/2010/wordprocessingCanvas"
)

// drawings gives the drawings of a document their IDs, unique in the
// document, their pictures their parts in word/media, each picture once,
// and their relationships, from the part of text they are in.
type drawings struct {
	dir      string                  // the folder of the file, for links
	ids      map[*model.Shape]int    // the docPr IDs, from 1
	rels     map[*model.Shape]string // the relationship of the picture
	fills    map[*model.Shape]string // that of the picture of its fill
	clicks   map[*model.Shape]string // the relationship of the link a click opens
	stack    map[*model.Shape]int    // the place of each floating drawing, back to front
	num      *numbering              // the lists of the document
	pictures []*model.Picture
	parts    []opc.Part
}

// newDrawings returns the drawings of d, whose lists num numbers, the file in
// the folder dir.
func newDrawings(dir string, d *model.Document, num *numbering) *drawings {
	dr := &drawings{dir: dir, num: num, ids: map[*model.Shape]int{}, rels: map[*model.Shape]string{}, fills: map[*model.Shape]string{},
		clicks: map[*model.Shape]string{}, stack: map[*model.Shape]int{}}
	for i, sh := range d.Floating() {
		dr.stack[sh] = i
	}
	return dr
}

// add numbers the drawings of blocks, the text of one part, and returns
// the relationships of that part to their pictures and to the links a
// click on them opens.
func (dr *drawings) add(blocks []model.Block) []opc.Rel {
	var rels []opc.Rel
	targets, clicks := map[string]string{}, map[string]string{}
	model.Drawings(blocks, func(sh *model.Shape) {
		dr.ids[sh] = len(dr.ids) + 1
		if a := sh.Action; a.Kind == model.LinkAction {
			if clicks[a.Target] == "" {
				clicks[a.Target] = "rIdClick" + strconv.Itoa(len(clicks)+1)
				rels = append(rels, dml.ClickRel(clicks[a.Target], a))
			}
			dr.clicks[sh] = clicks[a.Target]
		}
		if pic := sh.FilledPicture(); pic != nil {
			target := dr.media(pic)
			if targets[target] == "" {
				targets[target] = "rIdPicture" + strconv.Itoa(len(targets)+1)
				rels = append(rels, opc.Rel{ID: targets[target], Type: opc.RelImage, Target: target})
			}
			dr.fills[sh] = targets[target]
		}
		target, external := opc.LinkTarget(sh.PictureLink, dr.dir), true
		if sh.Picture != nil {
			target, external = dr.media(sh.Picture), false
		}
		if target == "" {
			return
		}
		if targets[target] == "" {
			targets[target] = "rIdPicture" + strconv.Itoa(len(targets)+1)
			rels = append(rels, opc.Rel{ID: targets[target], Type: opc.RelImage, Target: target, External: external})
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

// The names Word gives the drawings it adds, before their number.
var drawingNames = [...]string{
	model.TextBoxShape: "Text Box", model.LineShape: "Straight Connector", model.PictureShape: "Picture",
	model.GroupShape: "Group",
}

// writeDrawing writes the drawing sh in a run: in the line of the text,
// where Word has all those of the text of a shape, inShape, or floating
// from its paragraph or its page, the text flowing around it as its wrap
// says; a picture as pic:pic, the other shapes as wps:wsp, whose
// paragraphs, and the lists they are items of, text writes.
func (dr *drawings) writeDrawing(x *xmlx.Writer, sh *model.Shape, inShape bool, text func(p *model.Paragraph, num numPr)) {
	picture := sh.Kind == model.PictureShape
	rel := dr.rels[sh]
	if picture && rel == "" || sh.Kind == model.TableShape {
		return
	}
	id := strconv.Itoa(dr.ids[sh])
	name := dml.ShapeName(drawingNames[:], sh) + " " + id
	wrap := sh.Wrap
	if inShape {
		wrap = model.WrapInline
	}
	at := *sh
	at.Frame.X, at.Frame.Y = 0, 0 // the graphic at the origin of the drawing
	x.Start("w:r")
	if sh.Hidden && wrap == model.WrapInline {
		// As the text of its line, where LibreOffice and the command of Word
		// that shows hidden text look for it.
		writeRunFormat(x, "", model.RunFormat{Hidden: model.Some(true)})
		at.Hidden = false
	}
	x.Start("w:drawing")
	if wrap == model.WrapInline {
		x.Start("wp:inline")
		for _, a := range []string{"distT", "distB", "distL", "distR"} {
			x.Attr(a, "0")
		}
	} else {
		x.Start("wp:anchor")
		x.Attr("distT", "0")
		x.Attr("distB", "0")
		side := "114300" // an eighth of an inch on either side, as Word does
		if wrap != model.WrapSquare && wrap != model.WrapTight && wrap != model.WrapThrough {
			side = "0"
		}
		x.Attr("distL", side)
		x.Attr("distR", side)
		x.Attr("simplePos", "0")
		x.AttrInt("relativeHeight", int64(251658240+1024*(dr.stack[sh]+1)))
		if wrap == model.WrapBehind {
			x.Attr("behindDoc", "1")
		} else {
			x.Attr("behindDoc", "0")
		}
		x.Attr("locked", "0")
		x.Attr("layoutInCell", "1")
		x.Attr("allowOverlap", "1")
		x.Raw(`<wp:simplePos x="0" y="0"/>`)
		writePosition(x, "wp:positionH", sh.Across, sh.Frame.X, true)
		writePosition(x, "wp:positionV", sh.Down, sh.Frame.Y, false)
	}
	x.Start("wp:extent")
	x.AttrInt("cx", sh.Frame.Width)
	x.AttrInt("cy", sh.Frame.Height)
	x.End()
	x.Raw(`<wp:effectExtent l="0" t="0" r="0" b="0"/>`)
	switch wrap {
	case model.WrapSquare:
		x.Raw(`<wp:wrapSquare wrapText="bothSides"/>`)
	case model.WrapTopBottom:
		x.Raw(`<wp:wrapTopAndBottom/>`)
	case model.WrapInFront, model.WrapBehind:
		x.Raw(`<wp:wrapNone/>`)
	case model.WrapTight, model.WrapThrough:
		// Along the outline the model has not: that of the frame, in the
		// space of 21600 by 21600 of the polygons of Word.
		element := map[model.Wrap]string{model.WrapTight: "wp:wrapTight", model.WrapThrough: "wp:wrapThrough"}[wrap]
		x.Raw(`<` + element + ` wrapText="bothSides"><wp:wrapPolygon edited="0"><wp:start x="0" y="0"/><wp:lineTo x="0" y="21600"/>` +
			`<wp:lineTo x="21600" y="21600"/><wp:lineTo x="21600" y="0"/><wp:lineTo x="0" y="0"/></wp:wrapPolygon></` + element + `>`)
	}
	x.Start("wp:docPr")
	x.Attr("id", id)
	x.Attr("name", name)
	dml.WriteNonVisual(x, &at)
	dr.writeClick(x, sh)
	x.End()
	switch {
	case picture:
		x.Raw(`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`)
		x.Raw(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`)
		dr.writePicture(x, &at, 0, name, rel, dr.fills[sh])
		x.Raw(`</a:graphicData></a:graphic>`)
	case sh.Kind == model.GroupShape:
		x.Raw(`<wp:cNvGraphicFramePr/><a:graphic><a:graphicData uri="` + nsWPG + `"><wpg:wgp><wpg:cNvGrpSpPr/>`)
		dml.WriteGroupProperties(x, "wpg:grpSpPr", &at)
		dr.writeMembers(x, sh.Shapes, text, 0)
		x.Raw(`</wpg:wgp></a:graphicData></a:graphic>`)
	default:
		x.Raw(`<wp:cNvGraphicFramePr/><a:graphic><a:graphicData uri="` + nsWPS + `">`)
		dr.writeShape(x, &at, 0, "", dr.fills[sh], text)
		x.Raw(`</a:graphicData></a:graphic>`)
	}
	x.End()
	x.End()
	x.End()
}

// writeMembers writes the shapes of a group, at depth among groups, as
// the shapes of a wpg:wgp or a wpg:grpSp, at their frames in the space of
// the group, which is that of its frame from its top left corner.
func (dr *drawings) writeMembers(x *xmlx.Writer, shapes []*model.Shape, text func(p *model.Paragraph, num numPr), depth int) {
	for _, sh := range shapes {
		id := dr.ids[sh]
		name := dml.ShapeName(drawingNames[:], sh) + " " + strconv.Itoa(id)
		switch sh.Kind {
		case model.PictureShape:
			if rel := dr.rels[sh]; rel != "" {
				dr.writePicture(x, sh, id, name, rel, dr.fills[sh])
			}
		case model.GroupShape:
			if depth < model.MaxGroupDepth {
				x.Raw(`<wpg:grpSp>`)
				dr.writeNonVisual(x, "wpg:cNvPr", sh, id, name)
				x.Raw(`<wpg:cNvGrpSpPr/>`)
				dml.WriteGroupProperties(x, "wpg:grpSpPr", sh)
				dr.writeMembers(x, sh.Shapes, text, depth+1)
				x.Raw(`</wpg:grpSp>`)
			}
		case model.TableShape:
		default:
			dr.writeShape(x, sh, id, name, dr.fills[sh], text)
		}
	}
}

// writeNonVisual writes element, the wps:cNvPr of a shape sh of a group or
// another: its ID, its name, its alternative text, that it is hidden and the
// link a click on it opens, which are on the docPr of a drawing of its own, of
// ID 0.
func (dr *drawings) writeNonVisual(x *xmlx.Writer, element string, sh *model.Shape, id int, name string) {
	x.Start(element)
	x.AttrInt("id", int64(id))
	x.Attr("name", name)
	if id != 0 {
		dml.WriteNonVisual(x, sh)
		dr.writeClick(x, sh)
	}
	x.End()
}

// writePicture writes the picture sh, of ID id, as pic:pic: its picture,
// which rel points to, held or linked, at its frame, turned and flipped as
// it is, with its fill, whose picture is that of the relationship fillRel,
// its outline and its effects.
func (dr *drawings) writePicture(x *xmlx.Writer, sh *model.Shape, id int, name, rel, fillRel string) {
	x.Raw(`<pic:pic><pic:nvPicPr>`)
	dr.writeNonVisual(x, "pic:cNvPr", sh, id, name)
	x.Raw(`<pic:cNvPicPr/></pic:nvPicPr>`)
	dml.WritePictureFill(x, "pic:blipFill", sh, rel)
	dml.WriteShapeProperties(x, "pic:spPr", sh, fillRel)
	x.Raw(`</pic:pic>`)
}

// writeShape writes the shape sh, a text box, a rectangle, an ellipse or
// a line, as Word writes it: a wps:wsp, of ID id and named name in a group
// (id 0 for a drawing of its own), at its frame, the picture of its fill
// that of the relationship fillRel, its paragraphs in w:txbxContent,
// those of a rectangle and an ellipse white and centered as Word makes
// them; the text of a text box from its top, that of the others in their
// middle.
func (dr *drawings) writeShape(x *xmlx.Writer, sh *model.Shape, id int, name, fillRel string, text func(p *model.Paragraph, num numPr)) {
	x.Raw(`<wps:wsp>`)
	if id != 0 {
		dr.writeNonVisual(x, "wps:cNvPr", sh, id, name)
	}
	switch sh.Kind {
	case model.LineShape:
		x.Raw(`<wps:cNvCnPr/>`)
	case model.TextBoxShape:
		x.Raw(`<wps:cNvSpPr txBox="1"/>`)
	default:
		x.Raw(`<wps:cNvSpPr/>`)
	}
	dml.WriteShapeProperties(x, "wps:spPr", sh, fillRel)
	if sh.Kind != model.LineShape && (len(sh.Paragraphs) > 0 || sh.Kind == model.TextBoxShape) {
		x.Start("wps:txbx")
		x.Start("w:txbxContent")
		for _, p := range sh.Paragraphs {
			text(model.ShapeParagraph(sh, p), dr.num.of(p))
		}
		if len(sh.Paragraphs) == 0 {
			x.Raw(`<w:p/>`) // a text box holds a paragraph at least
		}
		x.End()
		x.End()
	}
	dml.WriteBodyProperties(x, "wps:bodyPr", sh)
	x.Raw(`</wps:wsp>`)
}

// writeClick writes the a:hlinkClick of the link a click on sh opens,
// nothing for none.
func (dr *drawings) writeClick(x *xmlx.Writer, sh *model.Shape) {
	if rel := dr.clicks[sh]; rel != "" {
		dml.WriteClick(x, sh.Action, rel)
	}
}
