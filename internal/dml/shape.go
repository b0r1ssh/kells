package dml

import (
	"cmp"
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Look is what the shape properties and the style of a shape give it,
// before the shape takes it with Apply.
type Look struct {
	Framed            bool   // whether the shape properties give a frame
	geometry          string // the preset of a:prstGeom, "custom" for a:custGeom
	adjust            map[string]int64
	custom            *geom.Def // that of a:custGeom
	fillSet, lineFill bool      // whether they set the fill, and the fill of the outline
	lineSet           bool      // whether they have an outline element
	effectsSet        bool      // whether they have an a:effectLst
	threeDSet         bool      // whether they have an a:scene3d or an a:sp3d
	effects           effectsSpec
	styleFill         int64
	styleLine         int64
	styleEffects      int64
	styleFillColor    model.Color
	styleLineColor    model.Color
	styleEffectsColor model.Color
	bareGradient      *model.Gradient // an a:gradFill of no stops, which takes those of the style
	text              bool            // whether it has text of DrawingML
	// Levels are those of the list style of its text.
	Levels model.TextLevels
	// FontColor is the color the style gives the text.
	FontColor model.Opt[model.Color]
	// Pictures gives the pictures of the part of the shape, those of its
	// picture fill.
	Pictures Pictures
	// GroupFill is the fill of the group of the shape, which it may take.
	GroupFill model.Filling
	// Text3D is the 3D look of its text, that of its body properties,
	// which WordArt takes but where its own properties set one.
	Text3D model.ThreeD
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
			look.geometry = attr(se, "prst")
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("avLst") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if v, ok := strings.CutPrefix(attr(se, "fmla"), "val "); ok && se.Name == an("gd") {
						if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
							if look.adjust == nil {
								look.adjust = map[string]int64{}
							}
							look.adjust[attr(se, "name")] = n
						}
					}
					return nil
				})
			})
		case an("effectLst"):
			look.effectsSet = true
			t.readEffectList(x, &look.effects)
		case an("scene3d"), an("sp3d"):
			look.threeDSet = true
			t.read3D(x, se, &look.effects)
		case an("custGeom"):
			look.geometry = "custom"
			var err error
			look.custom, err = readCustomGeometry(x)
			return err
		case an("ln"):
			look.lineSet = true
			sh.LineWidth = number(se, "w")
			sh.LineWidth = max(sh.LineWidth, 0)
			sh.Cap = caps[attr(se, "cap")]
			return x.Children(func(se xml.StartElement) error {
				if se.Name == an("solidFill") {
					c, ok := t.readSolid(x)
					look.lineFill, sh.HasLine, sh.Line, sh.LineTransparency = true, ok, c.resolve(0), c.transparency()
					return nil
				}
				if known, fills, c := t.Fill(x, se); known {
					look.lineFill, sh.HasLine, sh.Line = true, fills, c
					return nil
				}
				switch se.Name {
				case an("headEnd"):
					sh.HeadEnd, sh.HeadSize = arrowheadKinds[attr(se, "type")], arrowSize(se)
				case an("tailEnd"):
					sh.TailEnd, sh.TailSize = arrowheadKinds[attr(se, "type")], arrowSize(se)
				case an("prstDash"):
					sh.Dash = dashes[attr(se, "val")]
				case an("custDash"):
					sh.Dash = model.Dash // a dash of its own, which the model has not
				case an("round"):
					sh.Join = model.RoundJoin
				case an("bevel"):
					sh.Join = model.BevelJoin
				case an("miter"):
					sh.Join = model.MiterJoin
				}
				return nil
			})
		case an("grpFill"):
			look.fillSet, sh.Filling = true, look.GroupFill.Clone()
		default:
			known, bare := t.ReadFilling(x, se, &sh.Filling, look.Pictures)
			switch {
			case bare != nil:
				look.bareGradient = bare // the style fills it with its stops
			case known:
				look.fillSet = true
			}
		}
		return nil
	})
}

// ReadFilling reads the fill element se into f, its pictures from pics:
// whether it is one. A gradient of no stops, which takes those of the
// style of a shape, leaves f as it is: it returns it.
func (t *Theme) ReadFilling(x *xmlx.Reader, se xml.StartElement, f *model.Filling, pics Pictures) (known bool, bare *model.Gradient) {
	switch se.Name {
	case an("solidFill"):
		c, ok := t.readSolid(x)
		*f = model.Filling{HasFill: ok, Fill: c.resolve(0), FillTransparency: c.transparency()}
	case an("pattFill"):
		p, transparency := t.readPattern(x, se)
		*f = model.Filling{HasFill: true, Fill: p.Foreground, Pattern: p, FillTransparency: transparency}
	case an("blipFill"):
		pf, transparency := readPictureFill(x, pics)
		*f = model.Filling{HasFill: pf != nil, FillPicture: pf, FillTransparency: transparency}
	case an("gradFill"):
		g := t.ReadGradient(x)
		if len(g.Stops) == 0 {
			return false, g
		}
		*f = model.Filling{HasFill: true, Fill: g.Stops[0].Color, FillTransparency: g.Stops[0].Transparency}
		if len(g.Stops) >= 2 {
			f.Gradient, f.FillTransparency = g, 0
		}
	default:
		known, fills, c := t.Fill(x, se)
		if known {
			*f = model.Filling{HasFill: fills, Fill: c}
		}
		return known, nil
	}
	return true, nil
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
		case an("effectRef"):
			idx, c = &look.styleEffects, &look.styleEffectsColor
		case an("fontRef"):
			// The color of the text, its font one of the theme.
			return x.Children(func(se xml.StartElement) error {
				if v, ok := t.Color(x, se); ok {
					look.FontColor = model.Some(v)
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

// Apply gives sh its effects, and the fill, the outline, the effects and
// the color of the text of the style of t that l names, where its own
// properties, and the styles of the paragraphs and the runs of a
// document, set none. A placeholder clears those that they set to none.
func (l *Look) Apply(sh *model.Shape, t *Theme) {
	// Its own effects, and its own 3D look, take the place of those of
	// the style.
	own, style := l.effects.resolve(0, sh.Rotation), t.StyleEffects(l.styleEffects, l.styleEffectsColor, sh.Rotation)
	sh.Effects = style
	if l.effectsSet {
		sh.Effects, sh.ThreeD = own, style.ThreeD
	}
	if l.threeDSet {
		sh.ThreeD = own.ThreeD
	}
	if !l.threeDSet && WordArt(sh) && l.Text3D != (model.ThreeD{}) {
		sh.ThreeD = l.Text3D
	}
	l.applyText(sh, t)
	if !l.fillSet && l.styleFill > 0 {
		sh.Filling = t.StyleFill(l.styleFill, l.styleFillColor)
		if g := l.bareGradient; g != nil && sh.Gradient != nil {
			sh.Gradient.Kind, sh.Gradient.Angle, sh.Gradient.FocusX, sh.Gradient.FocusY = g.Kind, g.Angle, g.FocusX, g.FocusY
		}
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
	model.SettleOutline(sh)
	if sh.Placeholder == model.NoPlaceholder {
		return
	}
	if l.fillSet && !sh.HasFill {
		sh.Clears |= model.ClearsFill
	}
	if l.lineFill && !sh.HasLine {
		sh.Clears |= model.ClearsLine
	}
	if l.effectsSet && sh.Effects == (model.Effects{}) {
		sh.Clears |= model.ClearsEffects
	}
}

// applyText gives the text of sh the color of the style that l names, where
// neither it nor its list style sets one, and settles its paragraphs with
// what that list style, or the default text style of t, gives them.
func (l *Look) applyText(sh *model.Shape, t *Theme) {
	for _, p := range sh.Paragraphs {
		own := l.Levels.At(p.ListLevel)
		if l.FontColor.Set && !own.Run.Color.Set && p.Style == "" {
			for i := range p.Runs {
				if !p.Runs[i].Format.Color.Set && p.Runs[i].Style == "" {
					p.Runs[i].Format.Color = l.FontColor
				}
			}
		}
		if l.text {
			own = t.Text.At(p.ListLevel).Overlay(own)
			if !own.Run.Color.Set {
				own.Run.Color.Value = t.colors["tx1"]
			}
			model.SettleParagraph(sh, p, own.Paragraph.Align.Value, own.Run.Color.Value)
		}
	}
}

// geometries are the preset geometries of the kinds of shapes but those
// of a preset geometry of their own.
var geometries = [...]string{
	model.TextBoxShape: "rect", model.LineShape: "line", model.PictureShape: "rect",
}

// The values of the attributes and the elements of the outlines of
// DrawingML, by those of the model: dashes, ends of lines and extents of
// arrowheads.
var (
	dashNames = [...]string{
		model.SolidLine: "solid", model.ShortDash: "sysDash", model.ShortDot: "sysDot", model.ShortDashDot: "sysDashDot",
		model.ShortDashDotDot: "sysDashDotDot", model.Dot: "dot", model.Dash: "dash", model.LongDash: "lgDash",
		model.DashDot: "dashDot", model.LongDashDot: "lgDashDot", model.LongDashDotDot: "lgDashDotDot",
	}
	capNames    = [...]string{model.FlatCap: "flat", model.RoundCap: "rnd", model.SquareCap: "sq"}
	extentNames = [...]string{model.MediumArrow: "med", model.SmallArrow: "sm", model.LargeArrow: "lg"}
	dashes      = invert[model.LineDash](dashNames[:])
	caps        = invert[model.LineCap](capNames[:])
	extents     = invert[model.ArrowExtent](extentNames[:])
)

// invert returns the values of names by their names, but the empty ones.
func invert[T ~uint8](names []string) map[string]T {
	m := make(map[string]T, len(names))
	for i, n := range names {
		if n != "" {
			m[n] = T(i)
		}
	}
	return m
}

// arrowSize returns the size of the arrowhead of a:headEnd or a:tailEnd se.
func arrowSize(se xml.StartElement) model.ArrowSize {
	return model.ArrowSize{Width: extents[attr(se, "w")], Length: extents[attr(se, "len")]}
}

// arrowheads are the types of a:headEnd and a:tailEnd of the arrowheads.
var arrowheads = [...]string{
	model.NoArrowhead: "none", model.TriangleArrowhead: "triangle", model.StealthArrowhead: "stealth",
	model.DiamondArrowhead: "diamond", model.OvalArrowhead: "oval", model.OpenArrowhead: "arrow",
}

// WriteShapeProperties writes the shape properties of sh, element, p:spPr
// or another: the frame, flipped as the shape is, the geometry, the fill,
// its picture that of the relationship fillRel, the outline, its dashes,
// joins and ends, with the arrowheads of a line and their sizes, and the
// effects. A text box without outline writes none, and a picture neither
// fill nor outline it lacks, as PowerPoint does.
func WriteShapeProperties(x *xmlx.Writer, element string, sh *model.Shape, fillRel string) {
	x.Start(element)
	WriteFrame(x, sh)
	WriteGeometry(x, sh)
	if sh.Kind != model.LineShape && (sh.HasFill || sh.Kind != model.PictureShape) {
		WriteFill(x, &sh.Filling, fillRel)
	}
	if sh.HasLine || sh.Kind != model.TextBoxShape && sh.Kind != model.PictureShape {
		WriteOutline(x, sh)
	}
	effects := sh.Effects
	if WordArt(sh) {
		effects.ThreeD = model.ThreeD{} // that of its text, in its body properties
	}
	WriteEffects(x, &effects)
	x.End()
}

// WriteFrame writes the a:xfrm of sh: its frame, turned and flipped as it is.
func WriteFrame(x *xmlx.Writer, sh *model.Shape) {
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
}

// WriteFill writes the fill f: its gradient, its pattern, its picture,
// that of the relationship fillRel, its color, or none.
func WriteFill(x *xmlx.Writer, f *model.Filling, fillRel string) {
	switch {
	case f.HasFill && f.Gradient != nil:
		WriteGradient(x, f.Gradient)
	case f.HasFill && f.Pattern != nil:
		writePattern(x, f.Pattern, f.FillTransparency)
	case f.HasFill && f.FillPicture != nil && fillRel != "":
		writePictureFill(x, f.FillPicture, fillRel, f.FillTransparency)
	case f.HasFill:
		solidFill(x, "a:solidFill", f.Fill, f.FillTransparency)
	default:
		x.Raw(`<a:noFill/>`)
	}
}

// WriteOutline writes the a:ln of sh: its width, ends, color, dashes and
// joins, or none, and the arrowheads of a line.
func WriteOutline(x *xmlx.Writer, sh *model.Shape) {
	x.Start("a:ln")
	if sh.HasLine {
		x.AttrInt("w", sh.LineWidth)
		if sh.Cap != model.DefaultCap {
			x.Attr("cap", capNames[sh.Cap])
		}
		solidFill(x, "a:solidFill", sh.Line, sh.LineTransparency)
		if sh.Dash != model.SolidLine {
			x.Start("a:prstDash")
			x.Attr("val", dashNames[sh.Dash])
			x.End()
		}
		switch sh.Join {
		case model.RoundJoin:
			x.Raw(`<a:round/>`)
		case model.BevelJoin:
			x.Raw(`<a:bevel/>`)
		case model.MiterJoin:
			x.Raw(`<a:miter lim="800000"/>`)
		}
	} else {
		x.Raw(`<a:noFill/>`)
	}
	if sh.Kind == model.LineShape {
		for _, end := range []struct {
			name string
			head model.Arrowhead
			size model.ArrowSize
		}{{"a:headEnd", sh.HeadEnd, sh.HeadSize}, {"a:tailEnd", sh.TailEnd, sh.TailSize}} {
			if end.head != model.NoArrowhead {
				x.Start(end.name)
				x.Attr("type", arrowheads[end.head])
				if end.size.Width != model.MediumArrow {
					x.Attr("w", extentNames[end.size.Width])
				}
				if end.size.Length != model.MediumArrow {
					x.Attr("len", extentNames[end.size.Length])
				}
				x.End()
			}
		}
	}
	x.End()
}

// ShapeName returns the name Office gives sh before its number: by its
// kind from names, those of a format, or after its preset for a shape of a
// preset geometry, a rectangle and an ellipse being "Rectangle" and
// "Oval" ("RightArrow" for "rightArrow").
func ShapeName(names []string, sh *model.Shape) string {
	switch {
	case sh.Kind != model.DrawnShape:
		if int(sh.Kind) < len(names) {
			return names[sh.Kind]
		}
		return ""
	case sh.Geometry.Path != nil:
		return "Freeform"
	case sh.Geometry.Preset == "":
		return "Rectangle"
	case sh.Geometry.Preset == "ellipse":
		return "Oval"
	}
	return strings.ToUpper(sh.Geometry.Preset[:1]) + sh.Geometry.Preset[1:]
}

// WriteGeometry writes the custom geometry of a freeform shape sh, or its
// preset geometry, with the adjust values of a shape of a preset geometry
// that sets some, in the order of its
// definition: all of them, the defaults it leaves included, as PowerPoint
// writes them, which takes a star5 or a hexagon missing its hf or its vf
// for a damaged file.
func WriteGeometry(x *xmlx.Writer, sh *model.Shape) {
	if sh.Kind == model.DrawnShape && sh.Geometry.Path != nil {
		writeCustomGeometry(x, sh.Geometry.Path)
		return
	}
	x.Start("a:prstGeom")
	switch {
	case sh.Kind == model.DrawnShape:
		x.Attr("prst", cmp.Or(sh.Geometry.Preset, "rect"))
	case sh.Kind == model.LineShape && sh.Geometry.Preset != "":
		x.Attr("prst", sh.Geometry.Preset) // a bent or a curved connector
	default:
		x.Attr("prst", geometries[sh.Kind])
		x.Raw(`<a:avLst/>`)
		x.End()
		return
	}
	x.Start("a:avLst")
	if len(sh.Geometry.Adjust) > 0 {
		names, defaults := geom.Adjusts(sh.Geometry.Preset)
		for i, n := range names {
			v, ok := sh.Geometry.Adjust[n]
			if !ok {
				v = defaults[i]
			}
			x.Start("a:gd")
			x.Attr("name", n)
			x.Attr("fmla", "val "+strconv.FormatInt(v, 10))
			x.End()
		}
	}
	x.End()
	x.End()
}

// SolidFill writes the fill of color c, in the element name: a:solidFill,
// a:highlight or another.
func SolidFill(x *xmlx.Writer, name string, c model.Color) { solidFill(x, name, c, 0) }

// solidFill writes name, an a:solidFill or another element of a color, of
// the color c and the transparency t.
func solidFill(x *xmlx.Writer, name string, c model.Color, t float64) {
	x.Start(name)
	writeColor(x, c, t)
	x.End()
}

// writeColor writes the element of c, of the transparency t: an a:schemeClr for
// one linked to the theme, an a:srgbClr for another.
func writeColor(x *xmlx.Writer, c model.Color, t float64) {
	change := func(name string, amount int) {
		x.Start(name)
		x.AttrInt("val", int64(amount))
		x.End()
	}
	if l, linked := c.Link(); linked {
		x.Start("a:schemeClr")
		x.Attr("val", themeColors[l.To])
		switch l.Change {
		case model.Lighter:
			change("a:lumMod", model.Whole-l.Amount)
			change("a:lumOff", l.Amount)
		case model.Darker:
			change("a:lumMod", model.Whole-l.Amount)
		case model.Tinted:
			change("a:tint", l.Amount)
		case model.Shaded:
			change("a:shade", l.Amount)
		}
	} else {
		x.Start("a:srgbClr")
		x.Attr("val", c.Hex())
	}
	if t > 0 {
		change("a:alpha", int(math.Round((1-t)*HundredPercent)))
	}
	x.End()
}

// SetKind gives sh, a shape of look l, its kind: a line when it is a
// connector or its geometry that of a line, which "lineInv" flips, of the
// geometry of a bent or a curved connector, a text
// box when textBox and its geometry is a rectangle, a shape of its custom
// geometry drawn on its frame, or of its preset geometry otherwise, one
// kells does not know making a rectangle, which keeps its text.
func (l *Look) SetKind(sh *model.Shape, connector, textBox bool) {
	switch {
	case connector || geom.IsLine(l.geometry):
		sh.Kind = model.LineShape
		if l.geometry == "lineInv" {
			sh.FlipV = !sh.FlipV
		}
		if geom.IsConnector(l.geometry) {
			sh.Geometry = model.Geometry{Preset: l.geometry, Adjust: l.adjust}
		}
	case textBox && (l.geometry == "" || l.geometry == "rect"):
		sh.Kind = model.TextBoxShape
	default:
		sh.Kind = model.DrawnShape
		switch {
		case l.custom != nil:
			p := l.custom.Eval(float64(max(sh.Frame.Width, 1)), float64(max(sh.Frame.Height, 1)), nil)
			if len(p.SubPaths) > 0 {
				sh.Geometry = model.Geometry{Path: &p}
			}
		case geom.Preset(l.geometry) != nil && l.geometry != "rect":
			sh.Geometry = model.Geometry{Preset: l.geometry, Adjust: l.adjust}
		}
	}
}
