package docx

import (
	"cmp"
	"encoding/xml"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

func wp(local string) xml.Name  { return xml.Name{Space: nsWP, Local: local} }
func a(local string) xml.Name   { return xml.Name{Space: opc.NSDrawing, Local: local} }
func wps(local string) xml.Name { return xml.Name{Space: nsWPS, Local: local} }
func wpg(local string) xml.Name { return xml.Name{Space: nsWPG, Local: local} }
func wpc(local string) xml.Name { return xml.Name{Space: nsWPC, Local: local} }
func pic(local string) xml.Name { return xml.Name{Space: nsPic, Local: local} }

// readDrawing reads a w:drawing: a picture in the line of the text or
// anchored to its paragraph, at its offsets, with its wrap, its alt text,
// its picture held or linked and its outline; nil for another drawing, as
// a chart or a shape, which come in later steps, or a picture of a format
// kells does not take.
func (r *reader) readDrawing(x *xmlx.Reader) (*model.Shape, error) {
	var sh *model.Shape
	err := x.Children(func(se xml.StartElement) error {
		if se.Name != wp("inline") && se.Name != wp("anchor") {
			return nil
		}
		s := &model.Shape{Kind: model.PictureShape}
		if se.Name == wp("anchor") {
			s.Wrap = model.WrapInFront
			if v, _ := xmlx.Attr(se, "", "behindDoc"); v == "1" || v == "true" {
				s.Wrap = model.WrapBehind
			}
			z, _ := strconv.ParseUint(attrNS(se, "relativeHeight"), 10, 32)
			s.Z = int(z)
		}
		picture := false
		err := x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case wp("extent"):
				s.Frame.Width, s.Frame.Height = emu(se, "cx"), emu(se, "cy")
			case wp("positionH"):
				return readPosition(x, se, &s.Across, &s.Frame.X)
			case wp("positionV"):
				return readPosition(x, se, &s.Down, &s.Frame.Y)
			case wp("wrapSquare"):
				s.Wrap = model.WrapSquare
			case wp("wrapTight"):
				s.Wrap = model.WrapTight
			case wp("wrapThrough"):
				s.Wrap = model.WrapThrough
			case wp("wrapTopAndBottom"):
				s.Wrap = model.WrapTopBottom
			case wp("docPr"):
				dml.ReadNonVisual(se, s)
				return r.readClick(x, s)
			case a("graphic"):
				var err error
				picture, err = r.readGraphic(x, s)
				return err
			}
			return nil
		})
		if err == nil && picture {
			sh = s
		}
		return err
	})
	return sh, err
}

// emu returns the attribute local, without namespace, of se as EMU.
func emu(se xml.StartElement, local string) int64 {
	v, _ := xmlx.Attr(se, "", local)
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return max(n, 0)
}

// readGraphic reads the a:graphic of a drawing into s: a shape of Word, a
// group of them, or a picture, that of a locked canvas of DrawingML
// included. It reports whether the graphic is one kells keeps.
func (r *reader) readGraphic(x *xmlx.Reader, s *model.Shape) (bool, error) {
	frame, alt, hidden, action := s.Frame, s.Alt, s.Hidden, s.Action
	found := false
	err := walk(x, func(se xml.StartElement) error {
		var err error
		switch se.Name {
		case wps("wsp"):
			found, err = true, r.readShape(x, s)
		case wpg("wgp"), wpc("wpc"):
			// A group, or a canvas, whose shapes are in its space from its
			// top left corner, as a group of no space of its own.
			err = r.readGroup(x, s, 0)
			found = len(s.Shapes) > 0
		case pic("pic"), a("pic"):
			if !found {
				found, err = r.readPicture(x, s)
				s.Alt = "" // the name of its file in old files
			}
		}
		return err
	})
	// Those of the drawing: its graphic is at its origin, and may repeat the
	// others.
	s.Frame, s.Alt, s.Hidden = frame, cmp.Or(alt, s.Alt), hidden || s.Hidden
	if action.Kind != model.NoAction {
		s.Action = action
	}
	return found, err
}

// readPicture reads a pic:pic, or the a:pic of a canvas, into sh: its
// alternative text, its picture, held or linked, its frame, its fill, its
// outline and its effects. It reports whether it has a picture kells takes.
func (r *reader) readPicture(x *xmlx.Reader, sh *model.Shape) (bool, error) {
	look := dml.Look{Pictures: dml.Pictures{Zip: r.zr, Rels: r.rels}}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name.Local {
		case "nvPicPr":
			return x.Children(func(se xml.StartElement) error {
				if se.Name.Local != "cNvPr" {
					return nil
				}
				dml.ReadNonVisual(se, sh)
				return r.readClick(x, sh)
			})
		case "blipFill":
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case a("blip"):
					embed, link, transparency := dml.ReadBlip(x, se)
					sh.PictureTransparency = transparency
					if rel := r.rels[link]; !r.setPicture(sh, embed) && rel.External {
						sh.PictureLink = rel.Target
					}
				case a("srcRect"):
					sh.Crop = dml.ReadCrop(se)
				}
				return nil
			})
		case "spPr":
			return dml.ReadShapeProperties(x, sh, &look, r.theme)
		case "style":
			return dml.ReadStyle(x, &look, r.theme)
		}
		return nil
	})
	look.Apply(sh, r.theme)
	return sh.Picture != nil || sh.PictureLink != "", err
}

// attrNS returns the attribute local, without namespace, of se.
func attrNS(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, "", local)
	return v
}

// setPicture gives s the picture of the relationship id of the part, and
// reports whether it is one kells takes: PNG, JPEG, GIF, TIFF, BMP, WebP,
// EMF, WMF or PICT.
func (r *reader) setPicture(s *model.Shape, id string) bool {
	rel := r.rels[id]
	if rel.External || rel.Target == "" || r.zr.File(rel.Target) == nil {
		return false
	}
	data, err := r.zr.ReadFile(rel.Target)
	if err != nil {
		return false
	}
	pic, err := model.DecodePicture(data)
	if err != nil {
		return false
	}
	s.Picture = pic
	return true
}

// readGroup reads a wpg:wgp or a wpg:grpSp, at depth among groups, into
// the group g: its alternative text, its frame and its shapes, from its top
// left corner, turned and flipped as it is.
func (r *reader) readGroup(x *xmlx.Reader, g *model.Shape, depth int) error {
	var gs dml.GroupSpace
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case wpg("cNvPr"):
			if depth == 0 {
				return nil // that of the drawing is its docPr
			}
			dml.ReadNonVisual(se, g)
			return r.readClick(x, g)
		case wpg("grpSpPr"):
			var err error
			gs, err = dml.ReadGroupProperties(x, r.theme)
			return err
		case wps("wsp"):
			sh := &model.Shape{}
			g.Shapes = append(g.Shapes, sh)
			return r.readShape(x, sh)
		case pic("pic"):
			sh := &model.Shape{Kind: model.PictureShape}
			found, err := r.readPicture(x, sh)
			if found {
				g.Shapes = append(g.Shapes, sh)
			}
			return err
		case wpg("grpSp"):
			if depth+1 >= model.MaxGroupDepth {
				return nil
			}
			sh := &model.Shape{Kind: model.GroupShape}
			err := r.readGroup(x, sh, depth+1)
			if len(sh.Shapes) > 0 {
				g.Shapes = append(g.Shapes, sh)
			}
			return err
		}
		return nil
	})
	gs.Settle(g)
	return err
}

// readShape reads a wps:wsp into sh: its frame, its kind, its fill and
// outline, from its properties or the style of the theme, its arrowheads,
// its alternative text and the paragraphs of its text, those of the cells
// of its tables included.
func (r *reader) readShape(x *xmlx.Reader, sh *model.Shape) error {
	look := dml.Look{Pictures: dml.Pictures{Zip: r.zr, Rels: r.rels}}
	textBox, connector := false, false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case wps("cNvPr"):
			dml.ReadNonVisual(se, sh)
			return r.readClick(x, sh)
		case wps("cNvSpPr"):
			v, _ := xmlx.Attr(se, "", "txBox")
			textBox = v == "1" || v == "true" || v == "on"
		case wps("cNvCnPr"):
			connector = true
		case wps("spPr"):
			return dml.ReadShapeProperties(x, sh, &look, r.theme)
		case wps("style"):
			return dml.ReadStyle(x, &look, r.theme)
		case wps("txbx"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != w("txbxContent") {
					return nil
				}
				return r.readTextBox(x, sh)
			})
		case wps("bodyPr"):
			_, _, err := r.theme.ReadBodyProperties(x, se, &sh.Text, &look.Text3D)
			return err
		}
		return nil
	})
	look.SetKind(sh, connector, textBox)
	model.SettleText(sh)
	look.Apply(sh, r.theme)
	color := look.FontColor
	if !color.Set {
		color.Value = model.AutoColor(sh.Filling, r.d.Background)
	}
	r.d.SettleParagraphs(sh, r.index, model.AlignLeft, color.Value)
	if sh.Kind == model.LineShape {
		sh.HasFill, sh.Fill, sh.Paragraphs = false, 0, nil
	}
	return err
}

// readTextBox reads a w:txbxContent, inside a run of the paragraph read,
// into the paragraphs of sh, saving the state of that paragraph meanwhile.
func (r *reader) readTextBox(x *xmlx.Reader, sh *model.Shape) error {
	fields, breaks, watermarked, breaker, ends := r.fields, slices.Clone(r.breaks), r.watermarked, r.breaker, r.sectionEnds
	r.breaks, r.breaker = nil, model.Breaker{}
	var blocks []model.Block
	err := r.readBlocks(x, &blocks)
	r.breaker.End(&blocks)
	r.fields, r.breaks, r.watermarked, r.breaker, r.sectionEnds = fields, breaks, watermarked, breaker, ends
	sh.Paragraphs = append(sh.Paragraphs, model.FlatParagraphs(blocks)...)
	if len(sh.Paragraphs) == 1 && isEmpty(sh.Paragraphs[0]) {
		sh.Paragraphs = nil // the paragraph a text box holds at least
	}
	return err
}

// understood reports whether kells reads what the mc:Choice se requires:
// the shapes of Word and their groups alone, under the prefixes Word gives
// them.
func understood(se xml.StartElement) bool {
	v, _ := xmlx.Attr(se, "", "Requires")
	for p := range strings.FieldsSeq(v) {
		if p != "wps" && p != "wpg" {
			return false
		}
	}
	return v != ""
}

// readClick reads what a click on sh does, from the a:hlinkClick of its
// docPr or its cNvPr: the link it opens.
func (r *reader) readClick(x *xmlx.Reader, sh *model.Shape) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name == a("hlinkClick") {
			if act, _ := dml.ReadClick(se, r.rel); act.Kind == model.LinkAction {
				sh.Action = act
			}
		}
		return nil
	})
}

// rel returns the relationship of ID id of the part read.
func (r *reader) rel(id string) (opc.Rel, bool) {
	rel, ok := r.rels[id]
	return rel, ok
}
