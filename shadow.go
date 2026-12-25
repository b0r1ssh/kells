package kells

import (
	"fmt"
	"math"

	"github.com/b0r1ssh/kells/internal/model"
)

// ShadowKind is the kind of a shadow.
type ShadowKind int

// The kinds of shadows.
const (
	OuterShadow ShadowKind = iota // cast by the shape, behind it
	InnerShadow                   // inside the shape, along its edges
)

// FramePoint is a point of the frame of a shape: its bottom center, the
// zero FramePoint, one of its corners, the middle of another side, or its
// center.
type FramePoint int

// The points of a frame.
const (
	BottomPoint FramePoint = iota
	TopLeftPoint
	TopPoint
	TopRightPoint
	LeftPoint
	CenterPoint
	RightPoint
	BottomLeftPoint
	BottomRightPoint
)

// Shadow is the shadow of a shape, as Office's Shadow menu sets it.
type Shadow struct {
	Kind ShadowKind
	// Color and Transparency paint the shadow, of a transparency from 0,
	// opaque, to 1, invisible.
	Color        Color
	Transparency float64
	// Blur is the radius over which the edges of the shadow blur.
	Blur Length
	// Distance casts the shadow away from the shape at Angle, in degrees
	// clockwise from left to right, as the angle of a gradient: 45 casts
	// it to the bottom right, however the shape is turned.
	Distance Length
	Angle    float64
	// ScaleX and ScaleY stretch an outer shadow, 1 or 0 its size, and
	// SkewX and SkewY slant it, in degrees from -89 to 89, about the
	// point Align of the frame of the shape: a shadow in perspective, as
	// Office casts one in front of or behind a shape. A negative scale
	// mirrors it. An inner shadow has none.
	ScaleX, ScaleY float64
	SkewX, SkewY   float64
	Align          FramePoint
}

// SetShadow gives the shape the shadow s, in place of the one it has. It
// fails for a kind of shadow or a point of a frame kells does not know, a
// transparency out of the range 0 to 1, a negative blur or distance, a
// scale out of the range -100 to 100 or a slant out of the range -89 to
// 89 degrees, for a table, which casts none, and for a group, whose
// shapes cast their own.
func (sh *Shape) SetShadow(s Shadow) error {
	if sh.model.Kind == model.TableShape || sh.model.Kind == model.GroupShape {
		return fmt.Errorf("kells: a shadow for a %v, which casts none of its own", sh.Kind())
	}
	if s.Kind < OuterShadow || s.Kind > InnerShadow {
		return fmt.Errorf("kells: unknown shadow kind %d", s.Kind)
	}
	if s.Align < BottomPoint || s.Align > BottomRightPoint {
		return fmt.Errorf("kells: unknown point of a frame %d", s.Align)
	}
	if err := unitRange("shadow transparency", s.Transparency); err != nil {
		return err
	}
	if s.Blur < 0 || s.Distance < 0 {
		return fmt.Errorf("kells: a shadow of blur %d and distance %d, negative", s.Blur, s.Distance)
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !finite(s.Angle) {
		return fmt.Errorf("kells: shadow angle %g", s.Angle)
	}
	if !(s.ScaleX >= -100 && s.ScaleX <= 100 && s.ScaleY >= -100 && s.ScaleY <= 100) {
		return fmt.Errorf("kells: shadow scale %g, %g out of the range -100 to 100", s.ScaleX, s.ScaleY)
	}
	if !(s.SkewX >= -89 && s.SkewX <= 89 && s.SkewY >= -89 && s.SkewY <= 89) {
		return fmt.Errorf("kells: shadow slant %g, %g out of the range -89 to 89", s.SkewX, s.SkewY)
	}
	degrees := func(v float64) int32 { return int32(math.Round(math.Mod(v, 360) * 60000)) }
	m := model.Shadow{
		Kind: model.OuterShadow, Color: model.Color(s.Color.rgb()), Transparency: s.Transparency,
		Blur: int64(s.Blur), Distance: int64(s.Distance), Angle: degrees(s.Angle),
		ScaleX: s.ScaleX, ScaleY: s.ScaleY, SkewX: degrees(s.SkewX), SkewY: degrees(s.SkewY), Align: model.FramePoint(s.Align),
	}
	if s.Kind == InnerShadow {
		m.Kind = model.InnerShadow
	}
	model.SettleShadow(&m)
	sh.model.Shadow = m
	return nil
}

// Shadow returns the shadow of the shape, and false when it has none.
func (sh *Shape) Shadow() (Shadow, bool) {
	m := sh.model.Shadow
	if m.Kind == model.NoShadow {
		return Shadow{}, false
	}
	c, _ := color(model.Some(m.Color))
	s := Shadow{
		Color: c, Transparency: m.Transparency, Blur: Length(m.Blur), Distance: Length(m.Distance),
		Angle: float64(m.Angle) / 60000, ScaleX: m.ScaleX, ScaleY: m.ScaleY,
		SkewX: float64(m.SkewX) / 60000, SkewY: float64(m.SkewY) / 60000, Align: FramePoint(m.Align),
	}
	if m.Kind == model.InnerShadow {
		s.Kind = InnerShadow
	}
	return s, true
}

// RemoveShadow leaves the shape without shadow.
func (sh *Shape) RemoveShadow() { sh.model.Shadow = model.Shadow{} }
