package odf

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// elementGeometry returns the outline of the shape element se, but a
// custom shape, on the frame f: a rectangle rounded by its corner radius,
// an ellipse, or a pie, a chord or an arc of it, the path of a polygon, a
// polyline or a path in its view box, a regular polygon or star, or a
// callout pointing at its caption point.
func elementGeometry(se xml.StartElement, f model.Rect) model.Geometry {
	w, h := float64(max(f.Width, 1)), float64(max(f.Height, 1))
	switch se.Name.Local {
	case "rect":
		if r, ok := ParseLength(attr(se, NSDraw, "corner-radius")); ok && r > 0 {
			return withAdjust("roundRect", math.Round(float64(r)/min(w, h)*1e5))
		}
	case "ellipse", "circle":
		return ellipseGeometry(se, w, h)
	case "polyline", "polygon":
		if pts, err := geom.ParsePoints(attr(se, NSDraw, "points")); err == nil && len(pts) >= 2 {
			return viewBoxed(se, geom.Polygon(pts, se.Name.Local == "polygon"))
		}
	case "path":
		if sp, err := geom.ParseSVGPath(attr(se, NSSVG, "d")); err == nil && len(sp.Commands) > 1 {
			return viewBoxed(se, sp)
		}
	case "regular-polygon":
		return regularPolygon(se)
	case "caption":
		x, _ := ParseLength(attr(se, NSDraw, "caption-point-x"))
		y, _ := ParseLength(attr(se, NSDraw, "caption-point-y"))
		return withAdjust("wedgeRectCallout", math.Round((float64(x)-w/2)/w*1e5), math.Round((float64(y)-h/2)/h*1e5))
	}
	return model.Geometry{}
}

// customGeometry returns the outline of the draw:enhanced-geometry se of a
// custom shape on the frame f, of the equations of its draw:equation: the
// preset of DrawingML or the shape of LibreOffice its draw:type names,
// with its draw:modifiers, or else the path it draws; a rectangle for a
// geometry that draws nothing.
func customGeometry(se xml.StartElement, equations map[string]string, f model.Rect) model.Geometry {
	typ := attr(se, NSDraw, "type")
	if typ == "circle" {
		return model.Geometry{Preset: "ellipse"}
	}
	modifiers := numbers(attr(se, NSDraw, "modifiers"))
	if g, ok := geom.ODFGeometry(typ, modifiers, float64(f.Width), float64(f.Height)); ok {
		return g
	}
	e := &geom.Enhanced{
		ViewBox: [4]float64{0, 0, 21600, 21600}, // unless it has another
		Path:    attr(se, NSDraw, "enhanced-path"), Equations: equations, Modifiers: modifiers,
		TextAreas: attr(se, NSDraw, "text-areas"),
		LogWidth:  float64(f.Width) / DrawUnit, LogHeight: float64(f.Height) / DrawUnit,
	}
	if vb := numbers(attr(se, NSSVG, "viewBox")); len(vb) == 4 {
		copy(e.ViewBox[:], vb)
	}
	p, err := e.Eval()
	if err != nil || len(p.SubPaths) == 0 {
		return model.Geometry{}
	}
	return model.Geometry{Path: &p}
}

// numbers returns the numbers of s, which spaces or commas separate, up to
// the first that is not one, and no more than geom.MaxGuides.
func numbers(s string) []float64 {
	var out []float64
	for f := range strings.FieldsFuncSeq(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r' }) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || len(out) == geom.MaxGuides {
			break
		}
		out = append(out, v)
	}
	return out
}

// withAdjust returns the preset name with the adjust values v, in the
// order of its definition, those that differ from its defaults.
func withAdjust(name string, v ...float64) model.Geometry {
	g := model.Geometry{Preset: name}
	names, defs := geom.Adjusts(name)
	for i, x := range v {
		if i < len(names) && int64(x) != defs[i] {
			if g.Adjust == nil {
				g.Adjust = map[string]int64{}
			}
			g.Adjust[names[i]] = int64(x)
		}
	}
	return g
}

// angle returns the ODF angle s in radians: in degrees, or in the unit it
// gives, deg, grad or rad; def for none.
func angle(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	k := math.Pi / 180
	for _, u := range []struct {
		suffix string
		k      float64
	}{{"deg", math.Pi / 180}, {"grad", math.Pi / 200}, {"rad", 1}} {
		if v, ok := strings.CutSuffix(s, u.suffix); ok {
			s, k = v, u.k
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return def
	}
	return v * k
}

// ellipseGeometry returns the outline of a draw:ellipse or a draw:circle
// se on a frame of w × h: whole, or a pie, a chord or an arc of it, from
// its start angle counterclockwise to its end angle.
func ellipseGeometry(se xml.StartElement, w, h float64) model.Geometry {
	var preset string
	switch attr(se, NSDraw, "kind") {
	case "section":
		preset = "pie"
	case "cut":
		preset = "chord"
	case "arc":
		preset = "arc"
	default:
		return model.Geometry{Preset: "ellipse"}
	}
	s, e := angle(attr(se, NSDraw, "start-angle"), 0), angle(attr(se, NSDraw, "end-angle"), 2*math.Pi)
	// The arc from s counterclockwise to e runs clockwise from -e to -s;
	// DrawingML takes the angles of rays from the center, in 60,000ths of
	// a degree.
	ray := func(a float64) float64 {
		v := math.Atan2(h*math.Sin(a), w*math.Cos(a)) * 180 / math.Pi
		return math.Round(math.Mod(math.Mod(v, 360)+360, 360) * 60000)
	}
	return withAdjust(preset, ray(-e), ray(-s))
}

// viewBoxed returns the path of sp in the svg:viewBox of se, or in its own
// bounds when se has none. An open figure is not filled.
func viewBoxed(se xml.StartElement, sp model.SubPath) model.Geometry {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	closed := false
	for i := range sp.Commands {
		closed = closed || sp.Commands[i].Op == model.ClosePath
		for _, p := range sp.Commands[i].Points() {
			x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
		}
	}
	vb := numbers(attr(se, NSSVG, "viewBox"))
	if len(vb) != 4 || vb[2] <= 0 || vb[3] <= 0 {
		vb = []float64{x0, y0, x1 - x0, y1 - y0}
	}
	if !closed {
		sp.Fill = model.NoPathFill
	}
	for i := range sp.Commands {
		for k := range sp.Commands[i].Pts {
			sp.Commands[i].Pts[k].X -= vb[0]
			sp.Commands[i].Pts[k].Y -= vb[1]
		}
	}
	return model.Geometry{Path: &model.Path{Width: max(vb[2], 1), Height: max(vb[3], 1), SubPaths: []model.SubPath{sp}}}
}

// regularPolygon returns the outline of a draw:regular-polygon se: a
// polygon, or a star when concave, a corner at the top.
func regularPolygon(se xml.StartElement) model.Geometry {
	n, err := strconv.Atoi(attr(se, NSDraw, "corners"))
	if err != nil || n < 3 {
		n = 3
	}
	n = min(n, 1024)
	concave := attr(se, NSDraw, "concave") == "true"
	sharp, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(attr(se, NSDraw, "sharpness")), "%"), 64)
	inner := 1 - min(max(sharp/100, 0), 1)
	const s = 21600.0
	pts := make([]model.PathPoint, 0, 2*n)
	for i := range n {
		a := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
		pts = append(pts, model.PathPoint{X: s/2 + s/2*math.Cos(a), Y: s/2 + s/2*math.Sin(a)})
		if concave {
			b := a + math.Pi/float64(n)
			pts = append(pts, model.PathPoint{X: s/2 + s/2*inner*math.Cos(b), Y: s/2 + s/2*inner*math.Sin(b)})
		}
	}
	return model.Geometry{Path: &model.Path{Width: s, Height: s, SubPaths: []model.SubPath{geom.Polygon(pts, true)}}}
}
