package dml

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Look is what the shape properties and the style of a shape give it,
// before the shape takes it with Apply.
type Look struct {
	Framed            bool // whether the shape properties give a frame
	Geometry          string
	fillSet, lineFill bool // whether they set the fill, and the fill of the outline
	lineSet           bool // whether they have an outline element
	styleFill         int64
	styleLine         int64
	styleFillColor    model.Color
	styleLineColor    model.Color
	styleFontColor    model.Opt[model.Color]
}

// GeometryKinds gives the kind of the shapes of each preset geometry kells
// models; the others are read as rectangles, which keep their text.
var GeometryKinds = map[string]model.ShapeKind{
	"rect": model.RectangleShape, "ellipse": model.EllipseShape,
	"line": model.LineShape, "straightConnector1": model.LineShape,
}

// arrowheadKinds gives the arrowhead of each type of a:headEnd and
// a:tailEnd.
var arrowheadKinds = map[string]model.Arrowhead{
	"triangle": model.TriangleArrowhead, "stealth": model.StealthArrowhead, "diamond": model.DiamondArrowhead,
	"oval": model.OvalArrowhead, "arrow": model.OpenArrowhead,
}

// ReadShapeProperties reads the shape properties of sh, p:spPr, wps:spPr
// or another: its frame, its geometry, its fill and its outline, the
// colors from t.
func ReadShapeProperties(x *xmlx.Reader, sh *model.Shape, look *Look, t *Theme) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("xfrm"):
			look.Framed = true
			sh.FlipH, sh.FlipV = on(attr(se, "flipH")), on(attr(se, "flipV"))
			sh.Rotation = Rotation(se)
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case an("off"):
					sh.Frame.X = number(se, "x")
					sh.Frame.Y = number(se, "y")
				case an("ext"):
					w := number(se, "cx")
					h := number(se, "cy")
					sh.Frame.Width, sh.Frame.Height = max(w, 0), max(h, 0)
				}
				return nil
			})
		case an("prstGeom"):
			look.Geometry = attr(se, "prst")
		case an("custGeom"):
			look.Geometry = "custom"
		case an("ln"):
			look.lineSet = true
			sh.LineWidth = number(se, "w")
			sh.LineWidth = max(sh.LineWidth, 0)
			return x.Children(func(se xml.StartElement) error {
				if known, fills, c := t.Fill(x, se); known {
					look.lineFill, sh.HasLine, sh.Line = true, fills, c
					return nil
				}
				switch se.Name {
				case an("headEnd"):
					sh.HeadEnd = arrowheadKinds[attr(se, "type")]
				case an("tailEnd"):
					sh.TailEnd = arrowheadKinds[attr(se, "type")]
				}
				return nil
			})
		default:
			if known, fills, c := t.Fill(x, se); known {
				look.fillSet, sh.HasFill, sh.Fill = true, fills, c
			}
		}
		return nil
	})
}

// ReadStyle reads the style of a shape, p:style, wps:style or another:
// the fill and the line of t it takes, by their index, with their colors.
func ReadStyle(x *xmlx.Reader, look *Look, t *Theme) error {
	return x.Children(func(se xml.StartElement) error {
		var idx *int64
		var c *model.Color
		switch se.Name {
		case an("fillRef"):
			idx, c = &look.styleFill, &look.styleFillColor
		case an("lnRef"):
			idx, c = &look.styleLine, &look.styleLineColor
		case an("fontRef"):
			// The color of the text, its font one of the theme.
			return x.Children(func(se xml.StartElement) error {
				if v, ok := t.Color(x, se); ok {
					look.styleFontColor = model.Some(v)
				}
				return nil
			})
		default:
			return nil
		}
		*idx = number(se, "idx")
		return x.Children(func(se xml.StartElement) error {
			if v, ok := t.Color(x, se); ok {
				*c = v
			}
			return nil
		})
	})
}

// Apply gives sh the fill, the outline and the color of the text of the
// style of t that l names, where its own properties, and the styles of
// the paragraphs and the runs of a document, set none.
func (l *Look) Apply(sh *model.Shape, t *Theme) {
	if l.styleFontColor.Set {
		for _, p := range sh.Paragraphs {
			if p.Style != "" {
				continue
			}
			for i := range p.Runs {
				if !p.Runs[i].Format.Color.Set && p.Runs[i].Style == "" {
					p.Runs[i].Format.Color = l.styleFontColor
				}
			}
		}
	}
	if !l.fillSet && l.styleFill > 0 {
		sh.HasFill, sh.Fill = true, l.styleFillColor
	}
	if l.lineSet && !l.lineFill || !l.lineSet && l.styleLine > 0 {
		if l.styleLine > 0 {
			sh.HasLine, sh.Line = true, l.styleLineColor
			if sh.LineWidth == 0 {
				sh.LineWidth = model.Point
				if ws := t.lineWidths; int(l.styleLine) <= len(ws) && ws[l.styleLine-1] > 0 {
					sh.LineWidth = ws[l.styleLine-1]
				}
			}
		}
	}
	switch {
	case !sh.HasLine:
		sh.LineWidth = 0
	case sh.LineWidth == 0:
		sh.LineWidth = model.Pixel // the outline PowerPoint draws when it gives no width
	}
}

// geometries are the preset geometries of the kinds of shapes.
var geometries = [...]string{
	model.TextBoxShape: "rect", model.RectangleShape: "rect",
	model.EllipseShape: "ellipse", model.LineShape: "line", model.PictureShape: "rect",
}

// arrowheads are the types of a:headEnd and a:tailEnd of the arrowheads.
var arrowheads = [...]string{
	model.NoArrowhead: "none", model.TriangleArrowhead: "triangle", model.StealthArrowhead: "stealth",
	model.DiamondArrowhead: "diamond", model.OvalArrowhead: "oval", model.OpenArrowhead: "arrow",
}

// WriteShapeProperties writes the shape properties of sh, element, p:spPr
// or another: the frame, flipped as the shape is,
// the geometry, the fill and the outline with the arrowheads of a line. A
// text box without outline writes none, and a picture neither fill nor
// outline it lacks, as PowerPoint does.
func WriteShapeProperties(x *xmlx.Writer, element string, sh *model.Shape) {
	x.Start(element)
	x.Start("a:xfrm")
	if sh.Rotation != 0 {
		x.AttrInt("rot", int64(sh.Rotation))
	}
	if sh.FlipH {
		x.Attr("flipH", "1")
	}
	if sh.FlipV {
		x.Attr("flipV", "1")
	}
	x.Start("a:off")
	x.AttrInt("x", sh.Frame.X)
	x.AttrInt("y", sh.Frame.Y)
	x.End()
	x.Start("a:ext")
	x.AttrInt("cx", sh.Frame.Width)
	x.AttrInt("cy", sh.Frame.Height)
	x.End()
	x.End()
	x.Start("a:prstGeom")
	x.Attr("prst", geometries[sh.Kind])
	x.Raw(`<a:avLst/>`)
	x.End()
	if sh.Kind != model.LineShape && (sh.HasFill || sh.Kind != model.PictureShape) {
		if sh.HasFill {
			SolidFill(x, "a:solidFill", sh.Fill)
		} else {
			x.Raw(`<a:noFill/>`)
		}
	}
	if sh.HasLine || sh.Kind != model.TextBoxShape && sh.Kind != model.PictureShape {
		x.Start("a:ln")
		if sh.HasLine {
			x.AttrInt("w", sh.LineWidth)
			SolidFill(x, "a:solidFill", sh.Line)
		} else {
			x.Raw(`<a:noFill/>`)
		}
		if sh.Kind == model.LineShape {
			for _, end := range []struct {
				name string
				head model.Arrowhead
			}{{"a:headEnd", sh.HeadEnd}, {"a:tailEnd", sh.TailEnd}} {
				if end.head != model.NoArrowhead {
					x.Start(end.name)
					x.Attr("type", arrowheads[end.head])
					x.End()
				}
			}
		}
		x.End()
	}
	x.End()
}

// SolidFill writes the fill of color c, in the element name: a:solidFill,
// a:highlight or another.
func SolidFill(x *xmlx.Writer, name string, c model.Color) {
	x.Start(name)
	x.Start("a:srgbClr")
	x.Attr("val", c.Hex())
	x.End()
	x.End()
}

// Kind returns the kind of a shape of look l: a line when it is a
// connector, a text box when textBox and its geometry is a rectangle, a
// line or an ellipse by its geometry, a rectangle otherwise, which keeps
// its text.
func (l *Look) Kind(connector, textBox bool) model.ShapeKind {
	switch kind, ok := GeometryKinds[l.Geometry]; {
	case connector:
		return model.LineShape
	case ok && (kind == model.LineShape || kind == model.EllipseShape):
		return kind
	case textBox && (l.Geometry == "" || l.Geometry == "rect"):
		return model.TextBoxShape
	}
	return model.RectangleShape
}
