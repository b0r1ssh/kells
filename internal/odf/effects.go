package odf

import (
	"encoding/xml"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// shadowColor is the color of a shadow whose styles name none, as
// LibreOffice draws it.
const shadowColor model.Color = 0x808080

// EffectsOf returns the effects of sh that ODF draws: an outer shadow,
// without its perspective, which ODF has not, and the glow and the soft
// edges of LibreOffice; an inner shadow and a reflection are lost.
func EffectsOf(sh *model.Shape) model.Effects {
	e := model.Effects{Glow: sh.Glow, SoftEdges: sh.SoftEdges}
	if s := sh.Shadow; s.Kind == model.OuterShadow {
		s.ScaleX, s.ScaleY, s.SkewX, s.SkewY, s.Align = 1, 1, 0, 0, model.BottomPoint
		e.Shadow = s
	}
	return e
}

// WriteEffects writes the effects e that ODF draws: the offset across and
// down of the shadow, its color and its opacity, and the blur of the
// shadow, the glow and the soft edges of LibreOffice.
func WriteEffects(x *xmlx.Writer, e model.Effects) {
	if s := e.Shadow; s.Kind == model.OuterShadow {
		dx, dy := s.Offset()
		x.Attr("draw:shadow", "visible")
		x.Attr("draw:shadow-offset-x", Length(dx))
		x.Attr("draw:shadow-offset-y", Length(dy))
		x.Attr("draw:shadow-color", Color(s.Color))
		x.Attr("draw:shadow-opacity", Opacity(s.Transparency))
		if s.Blur > 0 {
			x.Attr("loext:shadow-blur", Length(s.Blur))
		}
	}
	if g := e.Glow; g.Radius > 0 {
		x.Attr("loext:glow-radius", Length(g.Radius))
		x.Attr("loext:glow-color", Color(g.Color))
		x.Attr("loext:glow-transparency", number(g.Transparency*100)+"%")
	}
	if e.SoftEdges > 0 {
		x.Attr("loext:softedge-radius", Length(e.SoftEdges))
	}
}

// effectStyle is the effects a graphic style sets.
type effectStyle struct {
	shadow, opacity, glowTransparency model.Opt[string]
	dx, dy, blur, glow, softEdges     model.Opt[int64]
	color, glowColor                  model.Opt[model.Color]
}

// read reads the effects of the style:graphic-properties se into s.
func (s *effectStyle) read(se xml.StartElement) {
	for _, o := range []struct {
		o           *model.Opt[string]
		space, name string
	}{{&s.shadow, NSDraw, "shadow"}, {&s.opacity, NSDraw, "shadow-opacity"}, {&s.glowTransparency, NSLoext, "glow-transparency"}} {
		if v, ok := xmlx.Attr(se, o.space, o.name); ok {
			*o.o = model.Some(v)
		}
	}
	for _, l := range []struct {
		o           *model.Opt[int64]
		space, name string
	}{{&s.dx, NSDraw, "shadow-offset-x"}, {&s.dy, NSDraw, "shadow-offset-y"}, {&s.blur, NSLoext, "shadow-blur"},
		{&s.glow, NSLoext, "glow-radius"}, {&s.softEdges, NSLoext, "softedge-radius"}} {
		if v, ok := ParseLength(attr(se, l.space, l.name)); ok {
			*l.o = model.Some(v)
		}
	}
	for _, c := range []struct {
		o           *model.Opt[model.Color]
		space, name string
	}{{&s.color, NSDraw, "shadow-color"}, {&s.glowColor, NSLoext, "glow-color"}} {
		if v, ok := ParseColor(attr(se, c.space, c.name)); ok {
			*c.o = model.Some(v)
		}
	}
	if s.shadow.Set {
		return
	}
	// The shadow of a frame of Writer, as "#808080 0.18cm 0.18cm", or none.
	switch f := strings.Fields(attr(se, NSStyle, "shadow")); len(f) {
	case 1:
		s.shadow = model.Some("hidden")
	case 3:
		c, colored := ParseColor(f[0])
		dx, across := ParseLength(f[1])
		dy, down := ParseLength(f[2])
		if colored && across && down {
			s.shadow, s.color, s.dx, s.dy = model.Some("visible"), model.Some(c), model.Some(dx), model.Some(dy)
		}
	}
}

// merge gives s what from sets and s does not.
func (s *effectStyle) merge(from effectStyle) {
	for _, o := range []struct{ to, from *model.Opt[string] }{
		{&s.shadow, &from.shadow}, {&s.opacity, &from.opacity}, {&s.glowTransparency, &from.glowTransparency},
	} {
		if !o.to.Set {
			*o.to = *o.from
		}
	}
	for _, o := range []struct{ to, from *model.Opt[int64] }{
		{&s.dx, &from.dx}, {&s.dy, &from.dy}, {&s.blur, &from.blur}, {&s.glow, &from.glow}, {&s.softEdges, &from.softEdges},
	} {
		if !o.to.Set {
			*o.to = *o.from
		}
	}
	for _, o := range []struct{ to, from *model.Opt[model.Color] }{{&s.color, &from.color}, {&s.glowColor, &from.glowColor}} {
		if !o.to.Set {
			*o.to = *o.from
		}
	}
}

// model returns the effects s draws: an outer shadow when visible, gray as
// LibreOffice's when of no color, a glow and soft edges.
func (s effectStyle) model() model.Effects {
	var e model.Effects
	if s.shadow.Value == "visible" {
		m := model.Shadow{Kind: model.OuterShadow, Color: shadowColor, ScaleX: 1, ScaleY: 1, Blur: s.blur.Value}
		if s.color.Set {
			m.Color = s.color.Value
		}
		if s.opacity.Set {
			m.Transparency = transparencyOf(s.opacity.Value)
		}
		m.Distance, m.Angle = model.ShadowAt(s.dx.Value, s.dy.Value)
		e.Shadow = m
	}
	e.Glow = model.Glow{Radius: s.glow.Value, Color: s.glowColor.Value, Transparency: percent(s.glowTransparency.Value, 0)}
	e.SoftEdges = s.softEdges.Value
	model.SettleEffects(&e)
	return e
}
