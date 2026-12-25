package kells

import (
	"fmt"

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
	sh.model.Glow = model.Glow{Radius: int64(g.Radius), Color: model.Color(g.Color.rgb()), Transparency: g.Transparency}
	return nil
}

// Glow returns the glow of the shape, and false when it has none.
func (sh *Shape) Glow() (Glow, bool) {
	m := sh.model.Glow
	if m.Radius <= 0 {
		return Glow{}, false
	}
	c, _ := color(model.Some(m.Color))
	return Glow{Radius: Length(m.Radius), Color: c, Transparency: m.Transparency}, true
}

// RemoveGlow leaves the shape without glow.
func (sh *Shape) RemoveGlow() { sh.model.Glow = model.Glow{} }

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
	sh.model.SoftEdges = int64(radius)
	return nil
}

// SoftEdges returns the radius over which the edges of the shape fade out,
// 0 for sharp edges.
func (sh *Shape) SoftEdges() Length { return Length(sh.model.SoftEdges) }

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
	sh.model.Reflection = model.Reflection{Size: r.Size, Transparency: r.Transparency, Distance: int64(r.Distance), Blur: int64(r.Blur)}
	return nil
}

// Reflection returns the reflection of the shape, and false when it has
// none.
func (sh *Shape) Reflection() (Reflection, bool) {
	m := sh.model.Reflection
	if m.Size <= 0 {
		return Reflection{}, false
	}
	return Reflection{Size: m.Size, Transparency: m.Transparency, Distance: Length(m.Distance), Blur: Length(m.Blur)}, true
}

// RemoveReflection leaves the shape without reflection.
func (sh *Shape) RemoveReflection() { sh.model.Reflection = model.Reflection{} }
