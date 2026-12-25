package odf

import (
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// gradientStyles are the draw:style of the gradients of each kind: ODF
// has none that runs along the outline of a shape, drawn rectangular.
var gradientStyles = [...]string{model.LinearGradient: "linear", model.RadialGradient: "radial",
	model.RectangularGradient: "rectangular", model.PathGradient: "rectangular"}

// gradientKey returns what tells g apart from other gradients.
func gradientKey(g *model.Gradient) string { return fmt.Sprint(*g) }

// odfStop is a color of an ODF gradient, at its offset from the start
// color.
type odfStop struct {
	off float64
	c   model.Color
}

// odfStops returns the stops of g in the order of ODF, which runs from its
// start color: the first stop of a linear gradient, the edge of the
// others.
func odfStops(g *model.Gradient) []odfStop {
	stops := make([]odfStop, len(g.Stops))
	for i, s := range g.Stops {
		if g.Kind == model.LinearGradient {
			stops[i] = odfStop{s.Position, s.Color}
		} else {
			stops[len(g.Stops)-1-i] = odfStop{1 - s.Position, s.Color}
		}
	}
	return stops
}

// bordered reports whether the stops of an ODF gradient are two, the last
// at the end, which its border draws: the part of the start color.
func bordered(stops []odfStop) bool { return len(stops) == 2 && stops[1].off == 1 }

// writeGradient writes the draw:gradient named name of g: its start and
// end colors, and the stops of LibreOffice 7.6 when its border cannot draw
// them.
func writeGradient(x *xmlx.Writer, name string, g *model.Gradient) {
	stops := odfStops(g)
	x.Start("draw:gradient")
	x.Attr("draw:name", name)
	x.Attr("draw:display-name", strings.ReplaceAll(name, "_20_", " "))
	x.Attr("draw:style", gradientStyles[g.Kind])
	if g.Kind != model.LinearGradient {
		x.Attr("draw:cx", number(g.FocusX*100)+"%")
		x.Attr("draw:cy", number(g.FocusY*100)+"%")
	}
	x.Attr("draw:start-color", Color(stops[0].c))
	x.Attr("draw:end-color", Color(stops[len(stops)-1].c))
	x.Attr("draw:start-intensity", "100%")
	x.Attr("draw:end-intensity", "100%")
	// ODF turns it counterclockwise from top to bottom.
	x.Attr("draw:angle", number(float64(model.Turn(model.FullTurn/4-g.Angle, 0))/60000)+"deg")
	border := 0.0
	if bordered(stops) {
		border = stops[0].off
	}
	x.Attr("draw:border", number(border*100)+"%")
	if !bordered(stops) {
		for _, s := range stops {
			x.Start("loext:gradient-stop")
			x.Attr("svg:offset", strconv.FormatFloat(math.Round(s.off*1e5)/1e5, 'f', -1, 64))
			x.Attr("loext:color-type", "rgb")
			x.Attr("loext:color-value", Color(s.c))
			x.End()
		}
	}
	x.End()
}

// readGradient reads the draw:gradient se: its start and end colors, at
// their intensities, or the stops of LibreOffice 7.6, drawn past its
// border; an axial gradient, which LibreOffice draws from its start color
// on its axis out to both edges, as a linear one that runs to its middle
// and back, an ellipsoid one as radial, a square one as rectangular.
func readGradient(x *xmlx.Reader, se xml.StartElement) *model.Gradient {
	intensity := func(c model.Color, local string) model.Color {
		k := 1.0
		if v, ok := strings.CutSuffix(strings.TrimSpace(attr(se, NSDraw, local)), "%"); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(f) {
				k = min(max(f/100, 0), 1)
			}
		}
		var out model.Color
		for shift := 16; shift >= 0; shift -= 8 {
			out |= model.Color(math.Round(float64(c>>shift&0xFF)*k)) << shift
		}
		return out
	}
	start, ok := ParseColor(attr(se, NSDraw, "start-color"))
	if !ok {
		start = 0
	}
	end, ok := ParseColor(attr(se, NSDraw, "end-color"))
	if !ok {
		end = 0xFFFFFF
	}
	stops := []odfStop{{0, intensity(start, "start-intensity")}, {1, intensity(end, "end-intensity")}}
	var more []odfStop
	_ = x.Children(func(se xml.StartElement) error {
		if se.Name.Space != NSLoext || se.Name.Local != "gradient-stop" || len(more) >= model.MaxGradientStops {
			return nil
		}
		off, err := strconv.ParseFloat(strings.TrimSpace(attr(se, NSSVG, "offset")), 64)
		if c, ok := ParseColor(attr(se, NSLoext, "color-value")); ok && err == nil && !math.IsNaN(off) {
			more = append(more, odfStop{min(max(off, 0), 1), c})
		}
		return nil
	})
	if len(more) >= 2 {
		stops = more
	}
	border := 0.0
	if v, ok := strings.CutSuffix(strings.TrimSpace(attr(se, NSDraw, "border")), "%"); ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(f) {
			border = min(max(f/100, 0), 1)
		}
	}
	g := &model.Gradient{}
	add := func(at float64, c model.Color) { g.Stops = append(g.Stops, model.GradientStop{Position: at, Color: c}) }
	turn := int32(math.Round(gradientAngle(attr(se, NSDraw, "angle")) * 60000))
	switch style := attr(se, NSDraw, "style"); style {
	case "", "linear", "axial":
		g.Angle = model.Turn(model.FullTurn/4, -turn)
		if style != "axial" {
			for _, s := range stops {
				add(border+s.off*(1-border), s.c)
			}
			break
		}
		out := func(off float64) float64 { return (border + off*(1-border)) / 2 } // from the axis
		for _, s := range slices.Backward(stops) {
			add(0.5-out(s.off), s.c)
		}
		for i, s := range stops {
			if at := 0.5 + out(s.off); at > 0.5 || i > 0 {
				add(at, s.c)
			}
		}
	default:
		g.Kind = model.RadialGradient
		if style == "square" || style == "rectangular" {
			g.Kind = model.RectangularGradient
		}
		g.FocusX, g.FocusY = percent(attr(se, NSDraw, "cx"), 0.5), percent(attr(se, NSDraw, "cy"), 0.5)
		for _, s := range slices.Backward(stops) {
			add((1-border)*(1-s.off), s.c)
		}
	}
	model.SettleGradient(g)
	return g
}

// gradientAngle returns the draw:angle s of a gradient in degrees: in
// tenths of a degree without a unit, as LibreOffice writes it, or in the
// unit it gives.
func gradientAngle(s string) float64 {
	s = strings.TrimSpace(s)
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v / 10
	}
	return angle(s, 0) * 180 / math.Pi
}

// percent returns the percentage s as a proportion, def for none.
func percent(s string, def float64) float64 {
	v, ok := strings.CutSuffix(strings.TrimSpace(s), "%")
	f, err := strconv.ParseFloat(v, 64)
	if !ok || err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f / 100
}
