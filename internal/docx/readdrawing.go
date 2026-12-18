package docx

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// nsMC is the namespace of the markup compatibility of Office Open XML.
const nsMC = "http://schemas.openxmlformats.org/markup-compatibility/2006"

func wp(local string) xml.Name { return xml.Name{Space: nsWP, Local: local} }
func a(local string) xml.Name  { return xml.Name{Space: nsA, Local: local} }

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
		}
		picture := false
		err := x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case wp("extent"):
				s.Frame.Width, s.Frame.Height = emu(se, "cx"), emu(se, "cy")
			case wp("positionH"), wp("positionV"):
				horizontal := se.Name == wp("positionH")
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

// readGraphic reads the a:graphic of a drawing into s: its picture and its
// outline. It reports whether the graphic is a picture kells keeps.
func (r *reader) readGraphic(x *xmlx.Reader, s *model.Shape) (bool, error) {
	found := false
	err := walk(x, func(se xml.StartElement) error {
		switch se.Name {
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
						if c, ok := parseHex(attrNS(se, "val")); ok {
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
// reports whether it is one kells takes: PNG, JPEG or GIF.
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
					s.Frame.Width, s.Frame.Height = int64(s.Picture.PixelWidth)*12700, int64(s.Picture.PixelHeight)*12700
				}
				sh = s
			}
		}
		return nil
	})
	return sh, err
}

// cssUnits are the EMU of the units of the lengths of VML styles.
var cssUnits = map[string]float64{"pt": 12700, "in": 914400, "cm": 360000, "mm": 36000, "px": 9525, "pc": 152400}

// cssLength returns the length of property name in the CSS style s, in
// EMU, 0 for none.
func cssLength(s, name string) int64 {
	for _, decl := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok || strings.TrimSpace(k) != name {
			continue
		}
		v = strings.TrimSpace(v)
		for unit, f := range cssUnits {
			if n, err := strconv.ParseFloat(strings.TrimSuffix(v, unit), 64); err == nil && strings.HasSuffix(v, unit) && n > 0 && n < 1e6 {
				return int64(math.Round(n * f))
			}
		}
	}
	return 0
}
