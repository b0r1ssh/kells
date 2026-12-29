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
		if f.luminance() <= 0.345 && (f.Fill.RGB() != 0x729FCF || f.FillPicture != nil) {
			return 0xFFFFFF
		}
		break
	}
	return 0
}

// Plain reports whether f fills with the color c alone, opaque.
func (f Filling) Plain(c Color) bool {
	return f.HasFill && f.Fill.RGB() == c.RGB() && f.FillTransparency == 0 && f.Gradient == nil && f.Pattern == nil && f.FillPicture == nil
}

// MaxGradientStops bounds the colors of a gradient readers keep.
const MaxGradientStops = 256

// A Gradient fills a shape with colors that run into one another: from its
// first stop to its last, along a line or out from its focus to the edges.
type Gradient struct {
	Kind GradientKind
	// Angle turns a linear gradient clockwise from left to right, in the
	// units of Shape.Rotation: a quarter turn runs from top to bottom. The
	// shape mirrors and turns its gradient with it.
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

// Turned returns g, the gradient of the shape sh, as it runs on the page, where ODF and the
// binary formats have theirs: mirrored and turned as sh is, its focus in proportion to the
// box of sh once turned.
func (g *Gradient) Turned(sh *Shape) *Gradient {
	if g == nil || sh.Rotation == 0 && !sh.FlipH && !sh.FlipV {
		return g
	}
	t := g.Clone()
	if g.Kind == LinearGradient {
		t.Angle = Turn(mirroredAngle(g.Angle, sh), sh.Rotation)
		return t
	}
	t.Angle = sh.Rotation // that of the rectangles
	sin, cos := math.Sincos(float64(sh.Rotation) / 60000 * math.Pi / 180)
	w, h := float64(sh.Frame.Width), float64(sh.Frame.Height)
	x, y := (g.FocusX-0.5)*w, (g.FocusY-0.5)*h
	if sh.FlipH {
		x = -x
	}
	if sh.FlipV {
		y = -y
	}
	x, y = x*cos-y*sin, x*sin+y*cos
	t.FocusX = focusAt(x, w*math.Abs(cos)+h*math.Abs(sin))
	t.FocusY = focusAt(y, w*math.Abs(sin)+h*math.Abs(cos))
	return t
}

// Unturned returns the gradient of the shape sh of which Turned returns g.
func (g *Gradient) Unturned(sh *Shape) *Gradient {
	if g == nil || sh.Rotation == 0 && !sh.FlipH && !sh.FlipV {
		return g
	}
	u := g.Clone()
	if g.Kind == LinearGradient {
		u.Angle = mirroredAngle(Turn(g.Angle, -sh.Rotation), sh)
		return u
	}
	u.Angle = 0
	sin, cos := math.Sincos(float64(sh.Rotation) / 60000 * math.Pi / 180)
	w, h := float64(sh.Frame.Width), float64(sh.Frame.Height)
	x := (g.FocusX - 0.5) * (w*math.Abs(cos) + h*math.Abs(sin))
	y := (g.FocusY - 0.5) * (w*math.Abs(sin) + h*math.Abs(cos))
	x, y = x*cos+y*sin, y*cos-x*sin
	if sh.FlipH {
		x = -x
	}
	if sh.FlipV {
		y = -y
	}
	u.FocusX, u.FocusY = focusAt(x, w), focusAt(y, h)
	return u
}

// mirroredAngle returns the angle a of a linear gradient mirrored as sh is.
func mirroredAngle(a int32, sh *Shape) int32 {
	if sh.FlipH {
		a = Turn(FullTurn/2, -a)
	}
	if sh.FlipV {
		a = Turn(0, -a)
	}
	return a
}

// focusAt returns the focus of a gradient at from the middle of a side of the given length,
// in proportion to it, within the side.
func focusAt(at, side float64) float64 {
	if side <= 0 {
		return 0.5
	}
	return min(max(math.Round((0.5+at/side)*1e6)/1e6, 0), 1)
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
