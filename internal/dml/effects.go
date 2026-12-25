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

// effectsSpec is an a:effectLst read: its shadow, of a color perhaps that
// of the style that picks it, and whether that turns with the shape.
type effectsSpec struct {
	shadow  model.Shadow
	color   colorSpec
	rotates bool
}

// readEffects reads the a:effectLst x is in.
func (t *Theme) readEffects(x *xmlx.Reader) effectsSpec {
	var e effectsSpec
	_ = x.Children(func(se xml.StartElement) error {
		s := model.Shadow{ScaleX: 1, ScaleY: 1, Blur: number(se, "blurRad"), Distance: number(se, "dist"), Angle: int32(number(se, "dir"))}
		switch se.Name {
		case an("outerShdw"):
			s.Kind = model.OuterShadow
			proportion := func(local string) float64 {
				if attr(se, local) == "" {
					return 1
				}
				return float64(number(se, local)) / HundredPercent
			}
			s.ScaleX, s.ScaleY = proportion("sx"), proportion("sy")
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
		e.shadow, e.color = s, c
		return nil
	})
	return e
}

// resolve returns the effects of e, the color of the style style, on a
// shape turned by rotation, which a shadow that turns with it takes.
func (e effectsSpec) resolve(style model.Color, rotation int32) model.Effects {
	s := e.shadow
	if s.Kind == model.NoShadow {
		return model.Effects{}
	}
	s.Color, s.Transparency = e.color.resolve(style), e.color.transparency()
	if e.rotates {
		s.Angle = model.Turn(s.Angle, rotation)
	}
	model.SettleShadow(&s)
	return model.Effects{Shadow: s}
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

// WriteEffects writes the a:effectLst of e, when it has an effect: an
// outer shadow cast on the page, however the shape is turned, as
// PowerPoint casts those of its menu.
func WriteEffects(x *xmlx.Writer, e *model.Effects) {
	s := e.Shadow
	if s.Kind == model.NoShadow {
		return
	}
	x.Start("a:effectLst")
	x.Start("a:" + shadowNames[s.Kind])
	nonzero := func(local string, v int64) {
		if v != 0 {
			x.AttrInt(local, v)
		}
	}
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
	x.End()
}
