package model

import "math"

// Effects are the effects drawn with a shape, as Office's Shape Effects
// menu sets them: a shadow, a glow around it, edges that fade out, a
// reflection below it and a 3D look. The zero Effects has none.
type Effects struct {
	Shadow Shadow
	Glow   Glow
	// SoftEdges is the width of the band along the edges of the shape
	// over which it fades out, in EMUs; 0 for none.
	SoftEdges  int64
	Reflection Reflection
	ThreeD     ThreeD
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
	SettleThreeD(&e.ThreeD)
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

// ThreeD is the 3D look of a shape, as DrawingML describes it (ECMA-376
// Part 1, 20.1.5): bevels on its edges, a depth and a contour, the
// material of its surface, and the camera and the lights it is seen with,
// presets named as DrawingML names them. The zero ThreeD is none: a flat
// shape.
type ThreeD struct {
	// Camera is the preset camera, "" for orthographicFront; Rotation, when
	// set, turns it in place of the turn of the preset, and FieldOfView,
	// in 60,000ths of a degree, widens a camera in perspective, 0 for that
	// of the preset.
	Camera      string
	Rotation    Opt[Rotation3D]
	FieldOfView int32
	// LightRig is the preset light rig, "" for threePt, its lights from
	// LightDirection, "" for t, the top, or turned by LightRotation.
	LightRig       string
	LightDirection string
	LightRotation  Opt[Rotation3D]
	// Material is the preset material of the surface, "" for warmMatte.
	Material string
	// Depth is how far the shape extends backwards, in EMUs, in the color
	// DepthColor, that of its fill when unset; Contour the width of the
	// band drawn around its edges, in ContourColor, that of its outline
	// when unset.
	Depth        int64
	DepthColor   Opt[Color]
	Contour      int64
	ContourColor Opt[Color]
	// BevelTop shapes the edges of the face of the shape, BevelBottom
	// those of its back.
	BevelTop, BevelBottom Bevel
}

// Rotation3D turns a camera or the lights of a 3D look, in 60,000ths of a
// degree: by Latitude, about the axis across, Longitude, about the axis
// down, and Revolution, about the axis toward the viewer.
type Rotation3D struct {
	Latitude, Longitude, Revolution int32
}

// Bevel is the shape of an edge of a 3D shape.
type Bevel struct {
	// Kind is the preset of DrawingML, "" for none.
	Kind string
	// Width is how far the bevel goes into the face of the shape, Height
	// how far it rises from it, in EMUs.
	Width, Height int64
}

// The presets of DrawingML of the 3D looks of shapes: cameras, light rigs,
// directions of lights, materials and bevels.
var (
	Cameras = names("legacyObliqueTopLeft", "legacyObliqueTop", "legacyObliqueTopRight", "legacyObliqueLeft",
		"legacyObliqueFront", "legacyObliqueRight", "legacyObliqueBottomLeft", "legacyObliqueBottom",
		"legacyObliqueBottomRight", "legacyPerspectiveTopLeft", "legacyPerspectiveTop", "legacyPerspectiveTopRight",
		"legacyPerspectiveLeft", "legacyPerspectiveFront", "legacyPerspectiveRight", "legacyPerspectiveBottomLeft",
		"legacyPerspectiveBottom", "legacyPerspectiveBottomRight", "orthographicFront", "isometricTopUp",
		"isometricTopDown", "isometricBottomUp", "isometricBottomDown", "isometricLeftUp", "isometricLeftDown",
		"isometricRightUp", "isometricRightDown", "isometricOffAxis1Left", "isometricOffAxis1Right",
		"isometricOffAxis1Top", "isometricOffAxis2Left", "isometricOffAxis2Right", "isometricOffAxis2Top",
		"isometricOffAxis3Left", "isometricOffAxis3Right", "isometricOffAxis3Bottom", "isometricOffAxis4Left",
		"isometricOffAxis4Right", "isometricOffAxis4Bottom", "obliqueTopLeft", "obliqueTop", "obliqueTopRight",
		"obliqueLeft", "obliqueRight", "obliqueBottomLeft", "obliqueBottom", "obliqueBottomRight", "perspectiveFront",
		"perspectiveLeft", "perspectiveRight", "perspectiveAbove", "perspectiveBelow", "perspectiveAboveLeftFacing",
		"perspectiveAboveRightFacing", "perspectiveContrastingLeftFacing", "perspectiveContrastingRightFacing",
		"perspectiveHeroicLeftFacing", "perspectiveHeroicRightFacing", "perspectiveHeroicExtremeLeftFacing",
		"perspectiveHeroicExtremeRightFacing", "perspectiveRelaxed", "perspectiveRelaxedModerately")
	LightRigs = names("legacyFlat1", "legacyFlat2", "legacyFlat3", "legacyFlat4", "legacyNormal1", "legacyNormal2",
		"legacyNormal3", "legacyNormal4", "legacyHarsh1", "legacyHarsh2", "legacyHarsh3", "legacyHarsh4", "threePt",
		"balanced", "soft", "harsh", "flood", "contrasting", "morning", "sunrise", "sunset", "chilly", "freezing", "flat",
		"twoPt", "glow", "brightRoom")
	LightDirections = names("tl", "t", "tr", "l", "r", "bl", "b", "br")
	Materials       = names("legacyMatte", "legacyPlastic", "legacyMetal", "legacyWireframe", "matte", "plastic",
		"metal", "warmMatte", "translucentPowder", "powder", "dkEdge", "softEdge", "clear", "flat", "softmetal")
	Bevels = names("relaxedInset", "circle", "slope", "cross", "angle", "softRound", "convex", "coolSlant", "divot",
		"riblet", "hardEdge", "artDeco")
)

// names returns the set of names.
func names(list ...string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, n := range list {
		m[n] = true
	}
	return m
}

// SettleThreeD makes t a 3D look the formats agree on: the presets it
// names known or their defaults, the defaults unset, lengths not
// negative, and no bevel of no size.
func SettleThreeD(t *ThreeD) {
	known := func(s *string, set map[string]bool, def string) {
		if !set[*s] || *s == def {
			*s = ""
		}
	}
	known(&t.Camera, Cameras, "orthographicFront")
	known(&t.LightRig, LightRigs, "threePt")
	known(&t.LightDirection, LightDirections, "t")
	known(&t.Material, Materials, "warmMatte")
	if t.Rotation.Set {
		r := &t.Rotation.Value
		r.Latitude, r.Longitude, r.Revolution = Turn(r.Latitude, 0), Turn(r.Longitude, 0), Turn(r.Revolution, 0)
	}
	if t.LightRotation.Set {
		r := &t.LightRotation.Value
		r.Latitude, r.Longitude, r.Revolution = Turn(r.Latitude, 0), Turn(r.Longitude, 0), Turn(r.Revolution, 0)
	}
	t.FieldOfView = min(max(t.FieldOfView, 0), 180*60000)
	t.Depth, t.Contour = max(t.Depth, 0), max(t.Contour, 0)
	for _, b := range []*Bevel{&t.BevelTop, &t.BevelBottom} {
		b.Width, b.Height = max(b.Width, 0), max(b.Height, 0)
		if !Bevels[b.Kind] || b.Width == 0 && b.Height == 0 {
			*b = Bevel{}
		}
	}
}
