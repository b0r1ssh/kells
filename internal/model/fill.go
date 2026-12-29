package model

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
)

// GradientKind is how a gradient runs: along a line, or out from its
// focus.
type GradientKind uint8

// The kinds of gradients.
const (
	// LinearGradient runs along a line, turned by its angle.
	LinearGradient GradientKind = iota
	// RadialGradient runs out from its focus in circles.
	RadialGradient
	// RectangularGradient runs out from its focus in rectangles.
	RectangularGradient
	// PathGradient runs out from the middle along the outline of the
	// shape.
	PathGradient
)

// Filling is how the inside of a shape, or a background, is painted, when
// HasFill: in Fill, or by a gradient, a pattern or a picture in its place,
// one of them at most, Fill then the first color of a gradient, the
// foreground of a pattern. FillTransparency is that of the fill but a
// gradient, whose stops have their own, from 0, opaque, to 1.
type Filling struct {
	Fill             Color
	HasFill          bool
	Gradient         *Gradient
	Pattern          *PatternFill
	FillPicture      *PictureFill
	FillTransparency float64
}

// Clone returns a copy of f, its gradient and pattern copied.
func (f Filling) Clone() Filling {
	f.Gradient = f.Gradient.Clone()
	if f.Pattern != nil {
		p := *f.Pattern
		f.Pattern = &p
	}
	if f.FillPicture != nil {
		p := *f.FillPicture
		f.FillPicture = &p
	}
	return f
}

// luminance returns how light f is, from 0 for black to 1 for white: the
// mean of the stops of a gradient, or of the pixels of a pattern. A picture
// counts as dark, as most are.
func (f Filling) luminance() float64 {
	switch {
	case f.FillPicture != nil:
		return 0
	case f.Gradient != nil:
		sum := 0.0
		for _, st := range f.Gradient.Stops {
			sum += st.Color.luminance()
		}
		return sum / float64(len(f.Gradient.Stops))
	case f.Pattern != nil:
		drawn := 0
		for _, row := range f.Pattern.Pattern.Bits() {
			drawn += bits.OnesCount8(row)
		}
		part := float64(drawn) / 64
		return part*f.Pattern.Foreground.luminance() + (1-part)*f.Pattern.Background.luminance()
	}
	return Mix(f.Fill, 0xFFFFFF, 1-f.FillTransparency).luminance()
}

// AutoColor returns the color of a text that sets none, which office suites
// choose to be read on what is behind it, the first of fills that fills:
// white on a dark one, black on the others and on the blue LibreOffice
// fills new shapes with. It is what LibreOffice chooses, which takes a fill
// of some transparency for one over white, whatever is behind it.
func AutoColor(fills ...Filling) Color {
	for _, f := range fills {
		if !f.HasFill {
			continue
		}
		if f.luminance() <= 0.345 && (f.Fill != 0x729FCF || f.FillPicture != nil) {
			return 0xFFFFFF
		}
		break
	}
	return 0
}

// White reports whether f fills with plain opaque white, as the masters of
// kells do.
func (f Filling) White() bool {
	return f.HasFill && f.Fill == 0xFFFFFF && f.FillTransparency == 0 && f.Gradient == nil && f.Pattern == nil && f.FillPicture == nil
}

// MaxGradientStops bounds the colors of a gradient readers keep.
const MaxGradientStops = 256

// A Gradient fills a shape with colors that run into one another: from its
// first stop to its last, along a line or out from its focus to the edges.
type Gradient struct {
	Kind GradientKind
	// Angle turns a linear gradient clockwise from left to right, in the
	// units of Shape.Rotation: a quarter turn runs from top to bottom.
	Angle int32
	// FocusX and FocusY place where a gradient other than linear starts,
	// from the left and the top of the shape, in proportion to its width
	// and its height: 0.5 and 0.5 is the middle.
	FocusX, FocusY float64
	// Stops are the colors, by position.
	Stops []GradientStop
}

// A GradientStop is a color of a gradient, at its position from 0, the
// start, to 1, the end, and its transparency, from 0, opaque, to 1.
type GradientStop struct {
	Position     float64
	Color        Color
	Transparency float64
}

// Clone returns a copy of g, nil for none.
func (g *Gradient) Clone() *Gradient {
	if g == nil {
		return nil
	}
	c := *g
	c.Stops = slices.Clone(g.Stops)
	return &c
}

// SettleGradient leaves g as readers keep it: its stops sorted, at most
// MaxGradientStops of them, within 0 and 1, its focus in the shape, its
// angle within a turn; and reports whether it holds two stops at least,
// which a gradient needs.
func SettleGradient(g *Gradient) bool {
	if len(g.Stops) > MaxGradientStops {
		g.Stops = g.Stops[:MaxGradientStops]
	}
	unit := func(v float64) float64 {
		if math.IsNaN(v) {
			return 0
		}
		return min(max(v, 0), 1)
	}
	for i := range g.Stops {
		g.Stops[i].Position, g.Stops[i].Transparency = unit(g.Stops[i].Position), unit(g.Stops[i].Transparency)
	}
	slices.SortStableFunc(g.Stops, func(a, b GradientStop) int { return cmp.Compare(a.Position, b.Position) })
	if math.IsNaN(g.FocusX) || math.IsNaN(g.FocusY) {
		g.FocusX, g.FocusY = 0.5, 0.5
	}
	g.FocusX, g.FocusY = unit(g.FocusX), unit(g.FocusY)
	if g.Kind == LinearGradient {
		g.FocusX, g.FocusY = 0, 0
	} else {
		g.Angle = 0
	}
	g.Angle = Turn(g.Angle, 0)
	return len(g.Stops) >= 2
}
