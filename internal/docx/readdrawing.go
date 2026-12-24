package docx

import (
	"encoding/xml"
	"math"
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
			case wp("positionH"), wp("positionV"):
				horizontal := se.Name == wp("positionH")
				if v, _ := xmlx.Attr(se, "", "relativeFrom"); v == "page" {
					s.Anchor = model.AnchorPage
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name != wp("posOffset") {
						return nil
					}
					text, err := x.Text()
					v, _ := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
					if horizontal {
						s.Frame.X = v
					} else {
						s.Frame.Y = v
					}
					return err
				})
			case wp("wrapSquare"), wp("wrapTight"), wp("wrapThrough"):
				s.Wrap = model.WrapSquare
			case wp("wrapTopAndBottom"):
				s.Wrap = model.WrapTopBottom
			case wp("docPr"):
				s.Alt, _ = xmlx.Attr(se, "", "descr")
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
// group of them, or a picture, turned and flipped as it is, and its
// outline. It reports whether the graphic is a shape, a group or a picture
// kells keeps.
func (r *reader) readGraphic(x *xmlx.Reader, s *model.Shape) (bool, error) {
	found := false
	err := walk(x, func(se xml.StartElement) error {
		switch se.Name {
		case wps("wsp"):
			found = true
			frame := s.Frame
			err := r.readShape(x, s)
			s.Frame = frame // the frame of the drawing; that of the shape is at its origin
			return err
		case wpg("wgp"):
			frame := s.Frame
			err := r.readGroup(x, s, 0)
			found = len(s.Shapes) > 0
			s.Frame = frame // the frame of the drawing, of the group at its origin
			return err
		case a("xfrm"):
			s.Rotation, s.FlipH, s.FlipV = dml.Rotation(se), attrNS(se, "flipH") == "1", attrNS(se, "flipV") == "1"
		case a("hlinkClick"):
			if act, _ := dml.ReadClick(se, r.rel); act.Kind == model.LinkAction && s.Action.Kind == model.NoAction {
				s.Action = act // a drawing of its own has it on its docPr
			}
		case a("blip"):
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "embed"); ok && !found {
				found = r.setPicture(s, id)
			}
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "link"); ok && !found {
				if rel := r.rels[id]; rel.External && rel.Target != "" {
					s.PictureLink, found = rel.Target, true
				}
			}
		case a("ln"):
			if w, ok := xmlx.Attr(se, "", "w"); ok {
				s.LineWidth, _ = strconv.ParseInt(w, 10, 64)
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name != a("solidFill") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name == a("srgbClr") {
						if c, ok := model.ParseHex(attrNS(se, "val")); ok {
							s.Line, s.HasLine = c, true
						}
					}
					return nil
				})
			})
		}
		return nil
	})
	return found, err
}

// attrNS returns the attribute local, without namespace, of se.
func attrNS(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, "", local)
	return v
}

// setPicture gives s the picture of the relationship id of the part, and
// reports whether it is one kells takes: PNG, JPEG, GIF, TIFF, BMP or WebP.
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

// readVMLPicture reads a w:pict, or a v:shape, of the documents of older
// Word: a picture in the line of the text, of the size its style gives,
// its picture that of its v:imagedata; nil for other shapes. The text of
// WordArt is the watermark of the document, as Word writes watermarks.
func (r *reader) readVMLPicture(x *xmlx.Reader) (*model.Shape, error) {
	var sh *model.Shape
	style := ""
	err := walk(x, func(se xml.StartElement) error {
		if text, ok := watermarkOf(se); ok {
			if r.d.Watermark == "" {
				r.d.Watermark = text
			}
			r.watermarked = true
			return nil
		}
		switch {
		case se.Name == xml.Name{Space: nsV, Local: "shape"}:
			style, _ = xmlx.Attr(se, "", "style")
		case se.Name == xml.Name{Space: nsV, Local: "imagedata"} && sh == nil:
			id, ok := xmlx.Attr(se, opc.NSRelationship, "id")
			s := &model.Shape{Kind: model.PictureShape}
			if ok && r.setPicture(s, id) {
				s.Frame.Width, s.Frame.Height = cssLength(style, "width"), cssLength(style, "height")
				if s.Frame.Width == 0 || s.Frame.Height == 0 {
					// A point a pixel, as Word sizes a picture of no size.
					s.Frame.Width, s.Frame.Height = int64(s.Picture.PixelWidth)*model.Point, int64(s.Picture.PixelHeight)*model.Point
				}
				sh = s
			}
		}
		return nil
	})
	return sh, err
}

// cssLength returns the length of property name in the CSS style s, in
// EMU, 0 for none.
func cssLength(s, name string) int64 {
	for decl := range strings.SplitSeq(s, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok || strings.TrimSpace(k) != name {
			continue
		}
		v = strings.TrimSpace(v)
		for unit, f := range model.Units {
			if n, err := strconv.ParseFloat(strings.TrimSuffix(v, unit), 64); err == nil && strings.HasSuffix(v, unit) && n > 0 && n < 1e6 {
				return int64(math.Round(n * f))
			}
		}
	}
	return 0
}

// readGroup reads a wpg:wgp or a wpg:grpSp, at depth among groups, into
// the group g: its frame and its shapes, from its top left corner, turned
// and flipped as it is.
func (r *reader) readGroup(x *xmlx.Reader, g *model.Shape, depth int) error {
	var gs dml.GroupSpace
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case wpg("grpSpPr"):
			var err error
			gs, err = dml.ReadGroupProperties(x)
			return err
		case wps("wsp"):
			sh := &model.Shape{}
			g.Shapes = append(g.Shapes, sh)
			return r.readShape(x, sh)
		case pic("pic"):
			sh := &model.Shape{Kind: model.PictureShape}
			found, err := r.readGraphic(x, sh)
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
	var look dml.Look
	textBox, connector := false, false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case wps("cNvPr"):
			sh.Alt = attrNS(se, "descr")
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
		}
		return nil
	})
	sh.Kind = look.Kind(connector, textBox)
	look.Apply(sh, r.theme)
	if sh.Kind == model.LineShape {
		sh.HasFill, sh.Fill, sh.Paragraphs = false, 0, nil
	} else {
		sh.HeadEnd, sh.TailEnd = model.NoArrowhead, model.NoArrowhead
	}
	return err
}

// readTextBox reads a w:txbxContent, inside a run of the paragraph read,
// into the paragraphs of sh, saving the state of that paragraph meanwhile.
func (r *reader) readTextBox(x *xmlx.Reader, sh *model.Shape) error {
	field, breaks, watermarked, breaker := r.field, slices.Clone(r.breaks), r.watermarked, r.breaker
	r.breaks, r.breaker = nil, model.Breaker{}
	var blocks []model.Block
	err := r.readBlocks(x, &blocks)
	r.breaker.End(&blocks)
	r.field, r.breaks, r.watermarked, r.breaker = field, breaks, watermarked, breaker
	for _, b := range blocks {
		switch b := b.(type) {
		case *model.Paragraph:
			sh.Paragraphs = append(sh.Paragraphs, b)
		case *model.Table:
			for _, row := range b.Cells {
				for _, c := range row {
					sh.Paragraphs = append(sh.Paragraphs, c.Paragraphs...)
				}
			}
		}
	}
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
