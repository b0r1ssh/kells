package kells

import (
	"fmt"
	"math"

	"github.com/b0r1ssh/kells/internal/model"
)

// Glow is a blurred color around the edges of a shape, as Office's Glow
// menu sets it.
type Glow struct {
	// Radius is how far the glow spreads out of the shape.
	Radius Length
	// Color and Transparency paint the glow, of a transparency from 0,
	// opaque, to 1, invisible.
	Color        Color
	Transparency float64
}

// Reflection is a mirror image of a shape below it, which fades out
// downwards, as Office's Reflection menu sets it.
type Reflection struct {
	// Size is the part of the shape the reflection shows, from its bottom
	// edge, from 0 to 1: all of it.
	Size float64
	// Transparency is that of the reflection next to the shape, from 0 to
	// 1; it fades out to invisible at its end.
	Transparency float64
	// Distance is the gap between the shape and its reflection, and Blur
	// the radius over which it blurs.
	Distance, Blur Length
}

// effected fails for a shape that draws no effect of its own: a table,
// and a group, whose shapes draw theirs.
func (sh *Shape) effected(what string) error {
	if sh.model.Kind == model.TableShape || sh.model.Kind == model.GroupShape {
		return fmt.Errorf("kells: %s for a %v, which draws none of its own", what, sh.Kind())
	}
	return nil
}

// SetGlow gives the shape the glow g, in place of the one it has. It fails
// for a radius that is not positive, a transparency out of the range 0 to
// 1, and for a table or a group.
func (sh *Shape) SetGlow(g Glow) error {
	if err := sh.effected("a glow"); err != nil {
		return err
	}
	if g.Radius <= 0 {
		return fmt.Errorf("kells: a glow of radius %d, not positive", g.Radius)
	}
	if err := unitRange("glow transparency", g.Transparency); err != nil {
		return err
	}
	glow := model.Glow{Radius: int64(g.Radius), Color: sh.own(g.Color), Transparency: g.Transparency}
	sh.restyle(model.ClearsEffects, func(m *model.Shape) { m.Glow = glow })
	return nil
}

// Glow returns the glow of the shape, and false when it has none.
func (sh *Shape) Glow() (Glow, bool) {
	m := sh.shown().Glow
	if m.Radius <= 0 {
		return Glow{}, false
	}
	return Glow{Radius: Length(m.Radius), Color: colorOf(m.Color), Transparency: m.Transparency}, true
}

// RemoveGlow leaves the shape without glow.
func (sh *Shape) RemoveGlow() {
	sh.restyle(model.ClearsEffects, func(m *model.Shape) { m.Glow = model.Glow{} })
}

// SetSoftEdges makes the edges of the shape fade out over radius, 0 for
// sharp edges. It fails for a negative radius, and for a table or a
// group.
func (sh *Shape) SetSoftEdges(radius Length) error {
	if err := sh.effected("soft edges"); err != nil {
		return err
	}
	if radius < 0 {
		return fmt.Errorf("kells: soft edges of radius %d, negative", radius)
	}
	sh.restyle(model.ClearsEffects, func(m *model.Shape) { m.SoftEdges = int64(radius) })
	return nil
}

// SoftEdges returns the radius over which the edges of the shape fade out,
// 0 for sharp edges.
func (sh *Shape) SoftEdges() Length { return Length(sh.shown().SoftEdges) }

// SetReflection gives the shape the reflection r, in place of the one it
// has. It fails for a size out of the range 0 to 1 or of 0, a
// transparency out of the range 0 to 1, a negative distance or blur, and
// for a table or a group.
func (sh *Shape) SetReflection(r Reflection) error {
	if err := sh.effected("a reflection"); err != nil {
		return err
	}
	if !(r.Size > 0 && r.Size <= 1) {
		return fmt.Errorf("kells: a reflection of size %g, out of the range 0 to 1", r.Size)
	}
	if err := unitRange("reflection transparency", r.Transparency); err != nil {
		return err
	}
	if r.Distance < 0 || r.Blur < 0 {
		return fmt.Errorf("kells: a reflection of distance %d and blur %d, negative", r.Distance, r.Blur)
	}
	reflection := model.Reflection{Size: r.Size, Transparency: r.Transparency, Distance: int64(r.Distance), Blur: int64(r.Blur)}
	sh.restyle(model.ClearsEffects, func(m *model.Shape) { m.Reflection = reflection })
	return nil
}

// Reflection returns the reflection of the shape, and false when it has
// none.
func (sh *Shape) Reflection() (Reflection, bool) {
	m := sh.shown().Reflection
	if m.Size <= 0 {
		return Reflection{}, false
	}
	return Reflection{Size: m.Size, Transparency: m.Transparency, Distance: Length(m.Distance), Blur: Length(m.Blur)}, true
}

// RemoveReflection leaves the shape without reflection.
func (sh *Shape) RemoveReflection() {
	sh.restyle(model.ClearsEffects, func(m *model.Shape) { m.Reflection = model.Reflection{} })
}

// ThreeD is the 3D look of a shape, as Office's 3-D Format and 3-D
// Rotation set it: bevels on its edges, a depth and a contour, the
// material of its surface, and the camera and the lights it is seen with.
// Presets are named as DrawingML names them (ECMA-376 Part 1, 20.1.10).
type ThreeD struct {
	// Camera is the preset camera, "" for "orthographicFront", the front
	// view: "perspectiveFront", "isometricTopUp", "obliqueBottomRight",
	// "legacyPerspectiveTopLeft" and the like. Rotation, when not nil,
	// turns it in place of the turn of its preset; FieldOfView, in
	// degrees, widens a camera in perspective, 0 for that of its preset.
	Camera      string
	Rotation    *Rotation3D
	FieldOfView float64
	// LightRig is the preset light rig, "" for "threePt": "balanced",
	// "soft", "harsh", "flood", "contrasting", "morning", "sunrise",
	// "sunset", "chilly", "freezing", "flat", "twoPt", "glow",
	// "brightRoom", and the legacy ones, "legacyFlat1" to "legacyHarsh4".
	// LightDirection is the side its lights come from, "" for "t", the
	// top: "tl", "tr", "l", "r", "bl", "b" or "br"; LightRotation, when
	// not nil, turns them.
	LightRig       string
	LightDirection string
	LightRotation  *Rotation3D
	// Material is the preset material of its surface, "" for "warmMatte":
	// "matte", "plastic", "metal", "translucentPowder", "powder", "dkEdge",
	// "softEdge", "clear", "flat", "softmetal", and the legacy ones,
	// "legacyMatte", "legacyPlastic", "legacyMetal" and "legacyWireframe".
	Material string
	// Depth is how far the shape extends backwards, in DepthColor, that of
	// its fill when nil; Contour the width of the band drawn around its
	// edges, in ContourColor, that of its outline when nil.
	Depth        Length
	DepthColor   *Color
	Contour      Length
	ContourColor *Color
	// BevelTop shapes the edges of the face of the shape, BevelBottom
	// those of its back.
	BevelTop, BevelBottom Bevel3D
}

// Rotation3D turns a camera or lights in 3D, in degrees: by Latitude,
// about the axis across, Longitude, about the axis down, and Revolution,
// about the axis toward the viewer.
type Rotation3D struct {
	Latitude, Longitude, Revolution float64
}

// Bevel3D is the shape of an edge of a 3D shape.
type Bevel3D struct {
	// Kind is the preset bevel, "" for none: "circle", "relaxedInset",
	// "cross", "coolSlant", "angle", "softRound", "convex", "slope",
	// "divot", "riblet", "hardEdge" or "artDeco".
	Kind string
	// Width is how far the bevel goes into the face of the shape, Height
	// how far it rises from it.
	Width, Height Length
}

// SetThreeD gives the shape the 3D look t, in place of the one it has; the
// zero ThreeD leaves it flat. It fails for a preset kells does not know,
// an angle that is not a number, a field of view out of the range 0 to
// 180 degrees, a negative length, and for a table or a group.
func (sh *Shape) SetThreeD(t ThreeD) error {
	if err := sh.effected("a 3D look"); err != nil {
		return err
	}
	for _, p := range []struct {
		what, name string
		set        map[string]bool
	}{
		{"camera", t.Camera, model.Cameras}, {"light rig", t.LightRig, model.LightRigs},
		{"light direction", t.LightDirection, model.LightDirections}, {"material", t.Material, model.Materials},
		{"bevel", t.BevelTop.Kind, model.Bevels}, {"bevel", t.BevelBottom.Kind, model.Bevels},
	} {
		if p.name != "" && !p.set[p.name] {
			return fmt.Errorf("kells: unknown %s %q", p.what, p.name)
		}
	}
	if !(t.FieldOfView >= 0 && t.FieldOfView <= 180) {
		return fmt.Errorf("kells: field of view %g out of the range 0 to 180", t.FieldOfView)
	}
	if t.Depth < 0 || t.Contour < 0 || t.BevelTop.Width < 0 || t.BevelTop.Height < 0 || t.BevelBottom.Width < 0 || t.BevelBottom.Height < 0 {
		return fmt.Errorf("kells: a 3D look of a negative length")
	}
	degrees := func(v float64) int32 { return int32(math.Round(math.Mod(v, 360) * 60000)) }
	rotation := func(r *Rotation3D) (model.Opt[model.Rotation3D], error) {
		if r == nil {
			return model.Opt[model.Rotation3D]{}, nil
		}
		for _, v := range []float64{r.Latitude, r.Longitude, r.Revolution} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return model.Opt[model.Rotation3D]{}, fmt.Errorf("kells: 3D rotation %g", v)
			}
		}
		return model.Some(model.Rotation3D{Latitude: degrees(r.Latitude), Longitude: degrees(r.Longitude), Revolution: degrees(r.Revolution)}), nil
	}
	m := model.ThreeD{
		Camera: t.Camera, FieldOfView: int32(math.Round(t.FieldOfView * 60000)), LightRig: t.LightRig, LightDirection: t.LightDirection,
		Material: t.Material, Depth: int64(t.Depth), Contour: int64(t.Contour),
		BevelTop:    model.Bevel{Kind: t.BevelTop.Kind, Width: int64(t.BevelTop.Width), Height: int64(t.BevelTop.Height)},
		BevelBottom: model.Bevel{Kind: t.BevelBottom.Kind, Width: int64(t.BevelBottom.Width), Height: int64(t.BevelBottom.Height)},
	}
	var err error
	if m.Rotation, err = rotation(t.Rotation); err != nil {
		return err
	}
	if m.LightRotation, err = rotation(t.LightRotation); err != nil {
		return err
	}
	if t.DepthColor != nil {
		m.DepthColor = model.Some(sh.own(*t.DepthColor))
	}
	if t.ContourColor != nil {
		m.ContourColor = model.Some(sh.own(*t.ContourColor))
	}
	model.SettleThreeD(&m)
	sh.restyle(model.ClearsEffects, func(of *model.Shape) { of.ThreeD = m })
	return nil
}

// ThreeD returns the 3D look of the shape, and false when it is flat.
func (sh *Shape) ThreeD() (ThreeD, bool) {
	m := sh.shown().ThreeD
	if m == (model.ThreeD{}) {
		return ThreeD{}, false
	}
	rotation := func(r model.Opt[model.Rotation3D]) *Rotation3D {
		if !r.Set {
			return nil
		}
		return &Rotation3D{Latitude: float64(r.Value.Latitude) / 60000, Longitude: float64(r.Value.Longitude) / 60000,
			Revolution: float64(r.Value.Revolution) / 60000}
	}
	pointed := func(o model.Opt[model.Color]) *Color {
		c, ok := color(o)
		if !ok {
			return nil
		}
		return &c
	}
	return ThreeD{
		Camera: m.Camera, Rotation: rotation(m.Rotation), FieldOfView: float64(m.FieldOfView) / 60000,
		LightRig: m.LightRig, LightDirection: m.LightDirection, LightRotation: rotation(m.LightRotation),
		Material: m.Material, Depth: Length(m.Depth), DepthColor: pointed(m.DepthColor),
		Contour: Length(m.Contour), ContourColor: pointed(m.ContourColor),
		BevelTop:    Bevel3D{Kind: m.BevelTop.Kind, Width: Length(m.BevelTop.Width), Height: Length(m.BevelTop.Height)},
		BevelBottom: Bevel3D{Kind: m.BevelBottom.Kind, Width: Length(m.BevelBottom.Width), Height: Length(m.BevelBottom.Height)},
	}, true
}

// RemoveThreeD leaves the shape flat.
func (sh *Shape) RemoveThreeD() {
	sh.restyle(model.ClearsEffects, func(m *model.Shape) { m.ThreeD = model.ThreeD{} })
}
