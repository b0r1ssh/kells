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
}

// readEffects reads the a:effectLst x is in: its shadow, its glow, its
// soft edges, and its reflection, as a mirror image below the shape, as
// those of Office's menu.
func (t *Theme) readEffects(x *xmlx.Reader) effectsSpec {
	var e effectsSpec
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
	return e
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
// its soft edges, as PowerPoint writes those of its menu.
func WriteEffects(x *xmlx.Writer, e *model.Effects) {
	if *e == (model.Effects{}) {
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
