package dml

import (
	"encoding/xml"
	"math"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The elements of the shadows of an a:effectLst, by their kinds, and the
// points of a frame of their perspective, by those of the model.
var (
	shadowNames = [...]string{model.OuterShadow: "outerShdw", model.InnerShadow: "innerShdw"}
	pointNames  = [...]string{
		model.BottomPoint: "b", model.TopLeftPoint: "tl", model.TopPoint: "t", model.TopRightPoint: "tr",
		model.LeftPoint: "l", model.CenterPoint: "ctr", model.RightPoint: "r", model.BottomLeftPoint: "bl",
		model.BottomRightPoint: "br",
	}
	points = invert[model.FramePoint](pointNames[:])
)

// effectsSpec is an a:effectLst read: its effects, the colors of its
// shadow and its glow perhaps that of the style that picks it, and
// whether the shadow turns with the shape.
type effectsSpec struct {
	effects   model.Effects
	color     colorSpec // of the shadow
	glowColor colorSpec
	rotates   bool
	// The colors of the depth and of the contour of the 3D look, when set.
	depthColor, contourColor *colorSpec
}

// readEffects reads the a:effectLst x is in: its shadow, its glow, its
// soft edges, and its reflection, as a mirror image below the shape, as
// those of Office's menu.
func (t *Theme) readEffects(x *xmlx.Reader) effectsSpec {
	var e effectsSpec
	t.readEffectList(x, &e)
	return e
}

// readEffectList reads the a:effectLst x is in into e, as readEffects
// does, keeping its 3D look.
func (t *Theme) readEffectList(x *xmlx.Reader, e *effectsSpec) {
	threeD, depth, contour := e.effects.ThreeD, e.depthColor, e.contourColor
	*e = effectsSpec{}
	e.effects.ThreeD, e.depthColor, e.contourColor = threeD, depth, contour
	_ = x.Children(func(se xml.StartElement) error {
		proportion := func(local string, def float64) float64 {
			if attr(se, local) == "" {
				return def
			}
			return float64(number(se, local)) / HundredPercent
		}
		switch se.Name {
		case an("glow"):
			e.effects.Glow.Radius = number(se, "rad")
			e.glowColor, _ = t.readSolid(x)
			return nil
		case an("softEdge"):
			e.effects.SoftEdges = number(se, "rad")
			return nil
		case an("reflection"):
			e.effects.Reflection = model.Reflection{Size: proportion("endPos", 1) - proportion("stPos", 0),
				Transparency: 1 - proportion("stA", 1), Distance: number(se, "dist"), Blur: number(se, "blurRad")}
			return nil
		}
		s := model.Shadow{ScaleX: 1, ScaleY: 1, Blur: number(se, "blurRad"), Distance: number(se, "dist"), Angle: int32(number(se, "dir"))}
		switch se.Name {
		case an("outerShdw"):
			s.Kind = model.OuterShadow
			s.ScaleX, s.ScaleY = proportion("sx", 1), proportion("sy", 1)
			s.SkewX, s.SkewY = int32(number(se, "kx")), int32(number(se, "ky"))
			s.Align = points[attr(se, "algn")]
			e.rotates = attr(se, "rotWithShape") == "" || on(attr(se, "rotWithShape"))
		case an("innerShdw"):
			s.Kind = model.InnerShadow
		default:
			return nil
		}
		c, ok := t.readSolid(x)
		if !ok {
			c = colorSpec{} // black
		}
		e.effects.Shadow, e.color = s, c
		return nil
	})
}

// read3D reads the a:scene3d or the a:sp3d se into e: the camera and the
// lights of the 3D look, or its depth, its contour, its material and its
// bevels.
func (t *Theme) read3D(x *xmlx.Reader, se xml.StartElement, e *effectsSpec) {
	d := &e.effects.ThreeD
	rotation := func() model.Opt[model.Rotation3D] {
		var r model.Opt[model.Rotation3D]
		_ = x.Children(func(se xml.StartElement) error {
			if se.Name == an("rot") {
				r = model.Some(model.Rotation3D{Latitude: int32(number(se, "lat")), Longitude: int32(number(se, "lon")), Revolution: int32(number(se, "rev"))})
			}
			return nil
		})
		return r
	}
	if se.Name == an("scene3d") {
		_ = x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case an("camera"):
				d.Camera, d.FieldOfView = attr(se, "prst"), int32(number(se, "fov"))
				d.Rotation = rotation()
			case an("lightRig"):
				d.LightRig, d.LightDirection = attr(se, "rig"), attr(se, "dir")
				d.LightRotation = rotation()
			}
			return nil
		})
		return
	}
	d.Depth, d.Contour, d.Material = number(se, "extrusionH"), number(se, "contourW"), attr(se, "prstMaterial")
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("bevelT"), an("bevelB"):
			b := model.Bevel{Kind: "circle", Width: 76200, Height: 76200}
			if v := attr(se, "prst"); v != "" {
				b.Kind = v
			}
			if attr(se, "w") != "" {
				b.Width = number(se, "w")
			}
			if attr(se, "h") != "" {
				b.Height = number(se, "h")
			}
			if se.Name.Local == "bevelT" {
				d.BevelTop = b
			} else {
				d.BevelBottom = b
			}
		case an("extrusionClr"), an("contourClr"):
			c, ok := t.readSolid(x)
			if !ok {
				return nil
			}
			if se.Name.Local == "extrusionClr" {
				e.depthColor = &c
			} else {
				e.contourColor = &c
			}
		}
		return nil
	})
}

// Read3D reads the a:scene3d or the a:sp3d se into t3, the 3D look of a
// shape.
func (t *Theme) Read3D(x *xmlx.Reader, se xml.StartElement, t3 *model.ThreeD) {
	e := effectsSpec{effects: model.Effects{ThreeD: *t3}}
	t.read3D(x, se, &e)
	*t3 = e.resolve(0, 0).ThreeD
}

// resolve returns the effects of e, the color of the style style, on a
// shape turned by rotation, which a shadow that turns with it takes.
func (e effectsSpec) resolve(style model.Color, rotation int32) model.Effects {
	out := e.effects
	if s := &out.Shadow; s.Kind != model.NoShadow {
		s.Color, s.Transparency = e.color.resolve(style), e.color.transparency()
		if e.rotates {
			s.Angle = model.Turn(s.Angle, rotation)
		}
	}
	out.Glow.Color, out.Glow.Transparency = e.glowColor.resolve(style), e.glowColor.transparency()
	if e.depthColor != nil {
		out.ThreeD.DepthColor = model.Some(e.depthColor.resolve(style))
	}
	if e.contourColor != nil {
		out.ThreeD.ContourColor = model.Some(e.contourColor.resolve(style))
	}
	model.SettleEffects(&out)
	return out
}

// Effects reads the a:effectLst x is in: the effects of a shape turned by
// rotation.
func (t *Theme) Effects(x *xmlx.Reader, rotation int32) model.Effects {
	return t.readEffects(x).resolve(0, rotation)
}

// StyleEffects returns the effects of the format scheme of index idx, from
// 1, their colors that of the style c, on a shape turned by rotation;
// none past those of the theme.
func (t *Theme) StyleEffects(idx int64, c model.Color, rotation int32) model.Effects {
	if idx < 1 || idx > int64(len(t.effects)) {
		return model.Effects{}
	}
	return t.effects[idx-1].resolve(c, rotation)
}

// WriteEffects writes the a:effectLst of e, when it has an effect, in the
// order of the schema: its glow, its shadow, an outer one cast on the
// page however the shape is turned, its reflection below the shape and
// its soft edges, as PowerPoint writes those of its menu; then its 3D
// look.
func WriteEffects(x *xmlx.Writer, e *model.Effects) {
	defer write3D(x, &e.ThreeD)
	flat := *e
	flat.ThreeD = model.ThreeD{}
	if flat == (model.Effects{}) {
		return
	}
	nonzero := func(local string, v int64) {
		if v != 0 {
			x.AttrInt(local, v)
		}
	}
	x.Start("a:effectLst")
	if g := e.Glow; g.Radius > 0 {
		x.Start("a:glow")
		x.AttrInt("rad", g.Radius)
		writeColor(x, g.Color, g.Transparency)
		x.End()
	}
	writeShadow(x, e.Shadow, nonzero)
	if r := e.Reflection; r.Size > 0 {
		x.Start("a:reflection")
		nonzero("blurRad", r.Blur)
		x.AttrInt("stA", int64(math.Round((1-r.Transparency)*HundredPercent)))
		x.AttrInt("endPos", int64(math.Round(r.Size*HundredPercent)))
		nonzero("dist", r.Distance)
		x.Attr("dir", "5400000")
		x.Attr("sy", "-100000")
		x.Attr("algn", "bl")
		x.Attr("rotWithShape", "0")
		x.End()
	}
	if e.SoftEdges > 0 {
		x.Start("a:softEdge")
		x.AttrInt("rad", e.SoftEdges)
		x.End()
	}
	x.End()
}

// writeShadow writes the shadow s, when it has one, its attributes but 0
// written by nonzero.
func writeShadow(x *xmlx.Writer, s model.Shadow, nonzero func(local string, v int64)) {
	if s.Kind == model.NoShadow {
		return
	}
	x.Start("a:" + shadowNames[s.Kind])
	nonzero("blurRad", s.Blur)
	nonzero("dist", s.Distance)
	nonzero("dir", int64(s.Angle))
	if s.Kind == model.OuterShadow {
		if s.ScaleX != 1 {
			x.AttrInt("sx", int64(math.Round(s.ScaleX*HundredPercent)))
		}
		if s.ScaleY != 1 {
			x.AttrInt("sy", int64(math.Round(s.ScaleY*HundredPercent)))
		}
		nonzero("kx", int64(s.SkewX))
		nonzero("ky", int64(s.SkewY))
		if s.Align != model.BottomPoint {
			x.Attr("algn", pointNames[s.Align])
		}
		x.Attr("rotWithShape", "0")
	}
	writeColor(x, s.Color, s.Transparency)
	x.End()
}

// write3D writes the a:scene3d and the a:sp3d of the 3D look t, when it
// has one: its camera and its lights, the defaults when it sets none,
// then its depth, its contour, its material and its bevels.
func write3D(x *xmlx.Writer, t *model.ThreeD) {
	if *t == (model.ThreeD{}) {
		return
	}
	or := func(s, def string) string {
		if s == "" {
			return def
		}
		return s
	}
	rotation := func(r model.Opt[model.Rotation3D]) {
		if r.Set {
			x.Start("a:rot")
			x.AttrInt("lat", int64(r.Value.Latitude))
			x.AttrInt("lon", int64(r.Value.Longitude))
			x.AttrInt("rev", int64(r.Value.Revolution))
			x.End()
		}
	}
	x.Start("a:scene3d")
	x.Start("a:camera")
	x.Attr("prst", or(t.Camera, "orthographicFront"))
	if t.FieldOfView > 0 {
		x.AttrInt("fov", int64(t.FieldOfView))
	}
	rotation(t.Rotation)
	x.End()
	x.Start("a:lightRig")
	x.Attr("rig", or(t.LightRig, "threePt"))
	x.Attr("dir", or(t.LightDirection, "t"))
	rotation(t.LightRotation)
	x.End()
	x.End()
	shaped := *t
	shaped.Camera, shaped.Rotation, shaped.FieldOfView = "", model.Opt[model.Rotation3D]{}, 0
	shaped.LightRig, shaped.LightDirection, shaped.LightRotation = "", "", model.Opt[model.Rotation3D]{}
	if shaped == (model.ThreeD{}) {
		return
	}
	x.Start("a:sp3d")
	if t.Depth > 0 {
		x.AttrInt("extrusionH", t.Depth)
	}
	if t.Contour > 0 {
		x.AttrInt("contourW", t.Contour)
	}
	if t.Material != "" {
		x.Attr("prstMaterial", t.Material)
	}
	for _, b := range []struct {
		element string
		bevel   model.Bevel
	}{{"a:bevelT", t.BevelTop}, {"a:bevelB", t.BevelBottom}} {
		if b.bevel.Kind == "" {
			continue
		}
		x.Start(b.element)
		x.AttrInt("w", b.bevel.Width)
		x.AttrInt("h", b.bevel.Height)
		x.Attr("prst", b.bevel.Kind)
		x.End()
	}
	for _, c := range []struct {
		element string
		color   model.Opt[model.Color]
	}{{"a:extrusionClr", t.DepthColor}, {"a:contourClr", t.ContourColor}} {
		if c.color.Set {
			x.Start(c.element)
			writeColor(x, c.color.Value, 0)
			x.End()
		}
	}
	x.End()
}
