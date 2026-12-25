package dml

import (
	"encoding/xml"
	"math"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// gradientPaths are the a:path of the gradients other than linear.
var gradientPaths = [...]string{model.RadialGradient: "circle", model.RectangularGradient: "rect", model.PathGradient: "shape"}

// ReadGradient reads the a:gradFill x is in: its stops, then the line of
// a:lin or the focus of a:path, at the middle of its a:fillToRect. A
// gradient of fewer than two stops, which fills with its color if it has
// one, is not one; one of none takes those of the style of the shape.
func (t *Theme) ReadGradient(x *xmlx.Reader) *model.Gradient {
	return t.readGradient(x).resolve(model.Opt[model.Color]{})
}

// gradientSpec is an a:gradFill read: its kind, line and focus, and its
// stops, whose colors may be that of the style that uses it.
type gradientSpec struct {
	g     model.Gradient // but its stops
	stops []stopSpec
}

// stopSpec is an a:gs read.
type stopSpec struct {
	at float64
	c  colorSpec
}

// readGradient reads the a:gradFill x is in.
func (t *Theme) readGradient(x *xmlx.Reader) gradientSpec {
	var s gradientSpec
	g := &s.g
	share := func(se xml.StartElement, local string) float64 { return float64(number(se, local)) / HundredPercent }
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("gsLst"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("gs") || len(s.stops) >= model.MaxGradientStops {
					return nil
				}
				at := share(se, "pos")
				return x.Children(func(se xml.StartElement) error {
					if c, ok := t.readColor(x, se); ok {
						s.stops = append(s.stops, stopSpec{at, c})
					}
					return nil
				})
			})
		case an("lin"):
			g.Kind, g.Angle = model.LinearGradient, int32(number(se, "ang")%model.FullTurn)
		case an("path"):
			g.Kind, g.FocusX, g.FocusY = model.RectangularGradient, 0.5, 0.5
			for k, name := range gradientPaths {
				if name != "" && name == attr(se, "path") {
					g.Kind = model.GradientKind(k)
				}
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name == an("fillToRect") {
					g.FocusX = (share(se, "l") + 1 - share(se, "r")) / 2
					g.FocusY = (share(se, "t") + 1 - share(se, "b")) / 2
				}
				return nil
			})
		}
		return nil
	})
	return s
}

// resolve returns the gradient of s, the color of the style style where
// it uses it, without the stops of that color when style is unset.
func (s gradientSpec) resolve(style model.Opt[model.Color]) *model.Gradient {
	g := s.g
	g.Stops = nil
	for _, st := range s.stops {
		if !st.c.style || style.Set {
			g.Stops = append(g.Stops, model.GradientStop{Position: st.at, Color: st.c.resolve(style.Value), Transparency: st.c.transparency()})
		}
	}
	model.SettleGradient(&g)
	return &g
}

// WriteGradient writes the a:gradFill of g. Its focus is a point, at the
// middle of a tile around it that covers the shape, as PowerPoint draws a
// gradient from a corner.
func WriteGradient(x *xmlx.Writer, g *model.Gradient) {
	pct := func(v float64) int64 { return int64(math.Round(v * HundredPercent)) }
	x.Start("a:gradFill")
	x.Attr("rotWithShape", "1")
	x.Start("a:gsLst")
	for _, s := range g.Stops {
		x.Start("a:gs")
		x.AttrInt("pos", pct(s.Position))
		writeColor(x, s.Color, s.Transparency)
		x.End()
	}
	x.End()
	if g.Kind == model.LinearGradient {
		x.Start("a:lin")
		x.AttrInt("ang", int64(g.Angle))
		x.Attr("scaled", "0")
		x.End()
		x.End()
		return
	}
	x.Start("a:path")
	x.Attr("path", gradientPaths[g.Kind])
	x.Start("a:fillToRect")
	for _, side := range []struct {
		name string
		v    float64
	}{{"l", g.FocusX}, {"t", g.FocusY}, {"r", 1 - g.FocusX}, {"b", 1 - g.FocusY}} {
		x.AttrInt(side.name, pct(side.v))
	}
	x.End()
	x.End()
	x.Start("a:tileRect")
	for _, side := range []struct {
		name string
		v    float64
	}{{"l", g.FocusX - max(g.FocusX, 1-g.FocusX)}, {"t", g.FocusY - max(g.FocusY, 1-g.FocusY)},
		{"r", 1 - g.FocusX - max(g.FocusX, 1-g.FocusX)}, {"b", 1 - g.FocusY - max(g.FocusY, 1-g.FocusY)}} {
		if v := pct(side.v); v != 0 {
			x.AttrInt(side.name, v)
		}
	}
	x.End()
	x.End()
}
