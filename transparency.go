package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// unitRange fails for a value of what out of the range 0 to 1.
func unitRange(what string, v float64) error {
	if !(v >= 0 && v <= 1) {
		return fmt.Errorf("kells: %s %g out of the range 0 to 1", what, v)
	}
	return nil
}

// SetFillTransparency makes the fill of the shape show what is behind it,
// from 0, opaque, to 1, invisible: its color, pattern or picture, or each
// stop of its gradient. It fails out of that range, and for a line, a
// group or a table, which have no fill.
func (sh *Shape) SetFillTransparency(t float64) error {
	if err := unitRange("fill transparency", t); err != nil {
		return err
	}
	if err := sh.filled("a fill transparency"); err != nil {
		return err
	}
	sh.restyle(model.ClearsFill, func(m *model.Shape) {
		m.FillTransparency = t
		if g := m.Gradient; g != nil {
			for i := range g.Stops {
				g.Stops[i].Transparency = t
			}
		}
	})
	return nil
}

// FillTransparency returns the transparency of the fill of the shape, that
// of the first stop of a gradient, 0 for an opaque fill or none.
func (sh *Shape) FillTransparency() float64 {
	f := sh.shown().Filling
	switch {
	case !f.HasFill:
		return 0
	case f.Gradient != nil:
		return f.Gradient.Stops[0].Transparency
	}
	return f.FillTransparency
}

// SetOutlineTransparency makes the outline of the shape, or a line, show
// what is behind it, from 0, opaque, to 1, invisible. It fails out of that
// range, and for a group or a table.
func (sh *Shape) SetOutlineTransparency(t float64) error {
	if err := unitRange("outline transparency", t); err != nil {
		return err
	}
	if err := sh.outlined("an outline transparency"); err != nil {
		return err
	}
	sh.restyle(model.ClearsLine, func(m *model.Shape) { m.LineTransparency = t })
	return nil
}

// OutlineTransparency returns the transparency of the outline of the
// shape, or a line, 0 for none.
func (sh *Shape) OutlineTransparency() float64 {
	m := sh.shown()
	if !m.HasLine {
		return 0
	}
	return m.LineTransparency
}

// SetPictureTransparency makes a picture show what is behind it, from 0,
// opaque, to 1, invisible. It fails out of that range, and for shapes other
// than pictures.
func (sh *Shape) SetPictureTransparency(t float64) error {
	if err := unitRange("picture transparency", t); err != nil {
		return err
	}
	if sh.model.Kind != model.PictureShape {
		return fmt.Errorf("kells: a picture transparency for a %v", sh.Kind())
	}
	sh.model.PictureTransparency = t
	return nil
}

// PictureTransparency returns the transparency of a picture.
func (sh *Shape) PictureTransparency() float64 { return sh.model.PictureTransparency }

// Crop is how much of each edge of a picture its frame cuts off, in
// proportion to the width or the height of the picture: 0.1 cuts a tenth.
// A negative value adds an empty margin to that side.
type Crop struct {
	Left, Top, Right, Bottom float64
}

// SetCrop cuts the edges of a picture off, as c says, what is left of the
// picture stretched over its frame. It fails for a side out of the range
// -10 to 1, for sides that leave nothing of the picture, and for shapes
// other than pictures.
func (sh *Shape) SetCrop(c Crop) error {
	if sh.model.Kind != model.PictureShape {
		return fmt.Errorf("kells: a crop for a %v", sh.Kind())
	}
	for _, v := range []float64{c.Left, c.Top, c.Right, c.Bottom} {
		if !(v >= -model.MaxCrop && v <= 1) {
			return fmt.Errorf("kells: crop %g out of the range %d to 1", v, -model.MaxCrop)
		}
	}
	if c.Left+c.Right >= 1 || c.Top+c.Bottom >= 1 {
		return fmt.Errorf("kells: crop %+v leaves nothing of the picture", c)
	}
	sh.model.Crop = model.Crop(c)
	return nil
}

// Crop returns how much of each edge of a picture its frame cuts off.
func (sh *Shape) Crop() Crop { return Crop(sh.model.Crop) }
