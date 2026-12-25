package kells

import (
	"fmt"
	"math"

	"github.com/b0r1ssh/kells/internal/model"
)

// GradientKind is how a gradient runs.
type GradientKind int

// The kinds of gradients.
const (
	LinearGradient      GradientKind = iota // along a line, turned by its angle
	RadialGradient                          // out from its focus in circles
	RectangularGradient                     // out from its focus in rectangles
	PathGradient                            // out from its focus along the outline of the shape
)

// A Gradient fills a shape with colors that run into one another: from its
// first stop to its last, along a line or out from its focus to the edges.
type Gradient struct {
	Kind GradientKind
	// Angle turns a linear gradient clockwise from left to right, in
	// degrees: 90 runs from top to bottom.
	Angle float64
	// FocusX and FocusY place where a gradient other than linear starts,
	// from the left and the top of the shape, in proportion to its width
	// and its height: 0.5 and 0.5 is the middle.
	FocusX, FocusY float64
	// Stops are its colors, two at least.
	Stops []GradientStop
}

// A GradientStop is a color of a gradient, at its position from 0, the
// start, to 1, the end.
type GradientStop struct {
	Position float64
	Color    Color
}

// SetGradient fills the shape with the gradient g, its stops sorted by
// position. It fails for a gradient of fewer than 2 stops or more than
// 256, of a position or a focus out of the range 0 to 1, and for a line, a
// group or a table, which have no fill.
func (sh *Shape) SetGradient(g Gradient) error {
	switch sh.model.Kind {
	case model.LineShape, model.GroupShape, model.TableShape:
		return fmt.Errorf("kells: a gradient for a %v, which has no fill", sh.Kind())
	}
	if g.Kind < LinearGradient || g.Kind > PathGradient {
		return fmt.Errorf("kells: unknown gradient kind %d", g.Kind)
	}
	if len(g.Stops) < 2 || len(g.Stops) > model.MaxGradientStops {
		return fmt.Errorf("kells: a gradient of %d stops, out of the range 2 to %d", len(g.Stops), model.MaxGradientStops)
	}
	unit := func(v float64) bool { return v >= 0 && v <= 1 }
	if !unit(g.FocusX) || !unit(g.FocusY) {
		return fmt.Errorf("kells: gradient focus %g, %g out of the range 0 to 1", g.FocusX, g.FocusY)
	}
	if math.IsNaN(g.Angle) || math.IsInf(g.Angle, 0) {
		return fmt.Errorf("kells: gradient angle %g", g.Angle)
	}
	m := &model.Gradient{Kind: model.GradientKind(g.Kind), FocusX: g.FocusX, FocusY: g.FocusY,
		Angle: int32(math.Round(math.Mod(g.Angle, 360) * 60000))}
	for _, s := range g.Stops {
		if !unit(s.Position) {
			return fmt.Errorf("kells: gradient stop at %g, out of the range 0 to 1", s.Position)
		}
		m.Stops = append(m.Stops, model.GradientStop{Position: s.Position, Color: model.Color(s.Color.rgb())})
	}
	model.SettleGradient(m)
	sh.model.Gradient, sh.model.HasFill, sh.model.Fill = m, true, m.Stops[0].Color
	return nil
}

// Gradient returns the gradient the shape is filled with, and false when
// it has none.
func (sh *Shape) Gradient() (Gradient, bool) {
	m := sh.model.Gradient
	if m == nil || !sh.model.HasFill {
		return Gradient{}, false
	}
	g := Gradient{Kind: GradientKind(m.Kind), Angle: float64(m.Angle) / 60000, FocusX: m.FocusX, FocusY: m.FocusY,
		Stops: make([]GradientStop, len(m.Stops))}
	for i, s := range m.Stops {
		c, _ := color(model.Some(s.Color))
		g.Stops[i] = GradientStop{Position: s.Position, Color: c}
	}
	return g, true
}
