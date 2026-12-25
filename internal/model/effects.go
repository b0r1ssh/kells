package model

import "math"

// Effects are the effects drawn with a shape, as Office's Shape Effects
// menu sets them: a shadow, a glow around it, edges that fade out and a
// reflection below it. The zero Effects has none.
type Effects struct {
	Shadow Shadow
	Glow   Glow
	// SoftEdges is the width of the band along the edges of the shape
	// over which it fades out, in EMUs; 0 for none.
	SoftEdges  int64
	Reflection Reflection
}

// Glow is a blurred color around the edges of a shape.
type Glow struct {
	// Radius is how far it spreads out of the shape, in EMUs; 0 for none.
	Radius int64
	// Color and Transparency paint it, of a transparency from 0, opaque,
	// to 1, invisible.
	Color        Color
	Transparency float64
}

// Reflection is a mirror image of a shape below it, which fades out
// downwards, as those of Office's Reflection menu.
type Reflection struct {
	// Size is the part of the shape it shows, from its bottom edge: 1
	// all of it; 0 is no reflection.
	Size float64
	// Transparency is that of the reflection next to the shape, from
	// where it fades out to invisible at its end.
	Transparency float64
	// Distance is the gap between the shape and its reflection, and Blur
	// the radius over which it blurs, in EMUs.
	Distance, Blur int64
}

// SettleEffects makes e effects the formats agree on: each within its
// ranges, none of the zero size.
func SettleEffects(e *Effects) {
	SettleShadow(&e.Shadow)
	if e.Glow.Radius <= 0 {
		e.Glow = Glow{}
	}
	e.Glow.Transparency = Transparency(e.Glow.Transparency)
	e.SoftEdges = max(e.SoftEdges, 0)
	r := &e.Reflection
	if !(r.Size > 0) {
		*r = Reflection{}
	}
	r.Size = min(r.Size, 1)
	r.Transparency = Transparency(r.Transparency)
	r.Distance, r.Blur = max(r.Distance, 0), max(r.Blur, 0)
}

// ShadowKind is the kind of a shadow.
type ShadowKind uint8

// The kinds of shadows.
const (
	NoShadow    ShadowKind = iota
	OuterShadow            // cast by the shape, behind it
	InnerShadow            // inside the shape, along its edges
)

// Shadow is the shadow of a shape.
type Shadow struct {
	Kind ShadowKind
	// Color and Transparency paint the shadow, of a transparency from 0,
	// opaque, to 1, invisible.
	Color        Color
	Transparency float64
	// Blur is the radius over which its edges blur; Distance how far it
	// is cast, at the angle Angle, in 60,000ths of a degree clockwise
	// from left to right, as that of a gradient: 45 degrees cast it to
	// the bottom right, on the page, however the shape is turned.
	Blur, Distance int64
	Angle          int32
	// ScaleX and ScaleY stretch an outer shadow, 1 its size, and SkewX
	// and SkewY slant it, in 60,000ths of a degree, about the point Align
	// of the frame of the shape: a shadow in perspective, as Office casts
	// one in front of or behind a shape.
	ScaleX, ScaleY float64
	SkewX, SkewY   int32
	Align          FramePoint
}

// FramePoint is a point of a frame: its bottom center, the zero
// FramePoint, one of its corners, the middle of another side, or its
// center.
type FramePoint uint8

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

// MaxSkew is the largest slant of a shadow, 89 degrees, short of a slant
// that would stretch it endlessly.
const MaxSkew = 89 * 60000

// SettleShadow makes s one the formats agree on: none of the zero kind,
// within its ranges, a scale of 0 taken as 1, and no perspective on an
// inner shadow, which has none, nor the point of a perspective on one of
// none.
func SettleShadow(s *Shadow) {
	if s.Kind != OuterShadow && s.Kind != InnerShadow {
		*s = Shadow{}
		return
	}
	s.Transparency = Transparency(s.Transparency)
	s.Blur, s.Distance = max(s.Blur, 0), max(s.Distance, 0)
	s.Angle = Turn(s.Angle, 0)
	if s.Kind == InnerShadow {
		s.ScaleX, s.ScaleY, s.SkewX, s.SkewY, s.Align = 1, 1, 0, 0, BottomPoint
		return
	}
	for _, v := range []*float64{&s.ScaleX, &s.ScaleY} {
		if math.IsNaN(*v) || math.IsInf(*v, 0) || *v == 0 {
			*v = 1
		}
		*v = min(max(*v, -100), 100)
	}
	for _, v := range []*int32{&s.SkewX, &s.SkewY} {
		*v = min(max(*v, -MaxSkew), MaxSkew)
	}
	if s.Align > BottomRightPoint || s.ScaleX == 1 && s.ScaleY == 1 && s.SkewX == 0 && s.SkewY == 0 {
		s.Align = BottomPoint // it places the perspective only
	}
}

// Offset returns how far s is cast across and down, in EMUs, from its
// distance and its angle.
func (s Shadow) Offset() (dx, dy int64) {
	a := float64(s.Angle) / 60000 * math.Pi / 180
	d := float64(s.Distance)
	return int64(math.Round(d * math.Cos(a))), int64(math.Round(d * math.Sin(a)))
}

// ShadowAt returns the distance and the angle of a shadow cast dx across
// and dy down, which Office keeps as such.
func ShadowAt(dx, dy int64) (distance int64, angle int32) {
	distance = int64(math.Round(math.Hypot(float64(dx), float64(dy))))
	if distance == 0 {
		return 0, 0
	}
	return distance, Turn(int32(math.Round(math.Atan2(float64(dy), float64(dx))*180/math.Pi*60000)), 0)
}
