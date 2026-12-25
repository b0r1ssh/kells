package odf

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// shadowColor is the color of a shadow whose styles name none, as
// LibreOffice draws it.
const shadowColor model.Color = 0x808080

// outerShadow returns the shadow of sh that ODF casts: an outer shadow,
// without its perspective, which ODF has not; an inner one is lost.
func outerShadow(sh *model.Shape) model.Shadow {
	s := sh.Shadow
	if s.Kind != model.OuterShadow {
		return model.Shadow{}
	}
	s.ScaleX, s.ScaleY, s.SkewX, s.SkewY, s.Align = 1, 1, 0, 0, model.BottomPoint
	return s
}

// writeShadow writes the shadow s, outer or none: its offset across and
// down, its color and its opacity, its blur that of LibreOffice.
func writeShadow(x *xmlx.Writer, s model.Shadow) {
	if s.Kind != model.OuterShadow {
		return
	}
	dx, dy := s.Offset()
	x.Attr("draw:shadow", "visible")
	x.Attr("draw:shadow-offset-x", Length(dx))
	x.Attr("draw:shadow-offset-y", Length(dy))
	x.Attr("draw:shadow-color", Color(s.Color))
	x.Attr("draw:shadow-opacity", opacityAttr(s.Transparency))
	if s.Blur > 0 {
		x.Attr("loext:shadow-blur", Length(s.Blur))
	}
}

// shadowStyle is the shadow a graphic style sets.
type shadowStyle struct {
	shadow, opacity model.Opt[string]
	dx, dy, blur    model.Opt[int64]
	color           model.Opt[model.Color]
}

// read reads the shadow of the style:graphic-properties se into s.
func (s *shadowStyle) read(se xml.StartElement) {
	if v, ok := xmlx.Attr(se, NSDraw, "shadow"); ok {
		s.shadow = model.Some(v)
	}
	if v, ok := xmlx.Attr(se, NSDraw, "shadow-opacity"); ok {
		s.opacity = model.Some(v)
	}
	for _, l := range []struct {
		o           *model.Opt[int64]
		space, name string
	}{{&s.dx, NSDraw, "shadow-offset-x"}, {&s.dy, NSDraw, "shadow-offset-y"}, {&s.blur, NSLoext, "shadow-blur"}} {
		if v, ok := ParseLength(attr(se, l.space, l.name)); ok {
			*l.o = model.Some(v)
		}
	}
	if c, ok := ParseColor(attr(se, NSDraw, "shadow-color")); ok {
		s.color = model.Some(c)
	}
}

// merge gives s what from sets and s does not.
func (s *shadowStyle) merge(from shadowStyle) {
	for _, o := range []struct{ to, from *model.Opt[string] }{{&s.shadow, &from.shadow}, {&s.opacity, &from.opacity}} {
		if !o.to.Set {
			*o.to = *o.from
		}
	}
	for _, o := range []struct{ to, from *model.Opt[int64] }{{&s.dx, &from.dx}, {&s.dy, &from.dy}, {&s.blur, &from.blur}} {
		if !o.to.Set {
			*o.to = *o.from
		}
	}
	if !s.color.Set {
		s.color = from.color
	}
}

// model returns the shadow s casts: an outer one when visible, gray as
// LibreOffice's when of no color.
func (s shadowStyle) model() model.Shadow {
	if s.shadow.Value != "visible" {
		return model.Shadow{}
	}
	m := model.Shadow{Kind: model.OuterShadow, Color: shadowColor, ScaleX: 1, ScaleY: 1, Blur: s.blur.Value}
	if s.color.Set {
		m.Color = s.color.Value
	}
	if s.opacity.Set {
		m.Transparency = model.Transparency(1 - percent(s.opacity.Value, 1))
	}
	m.Distance, m.Angle = model.ShadowAt(s.dx.Value, s.dy.Value)
	model.SettleShadow(&m)
	return m
}
