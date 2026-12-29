package odf

import (
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// radians returns the rotation r of the model, clockwise, in radians.
func radians(r int32) float64 { return float64(r) / 60000 * math.Pi / 180 }

// turn returns the point dx, dy from the center of a frame turned
// clockwise by the angle of sin and cos, y going down.
func turn(dx, dy, sin, cos float64) (float64, float64) {
	return dx*cos - dy*sin, dx*sin + dy*cos
}

// WritePosition writes where the frame f of a shape turned by rotation
// is: svg:x and svg:y, or, turned, draw:transform, which turns the shape
// about its top left corner, counterclockwise, then moves it there.
func WritePosition(x *xmlx.Writer, f model.Rect, rotation int32) {
	if rotation == 0 {
		x.Attr("svg:x", Length(f.X))
		x.Attr("svg:y", Length(f.Y))
		return
	}
	sin, cos := math.Sincos(radians(rotation))
	w, h := float64(f.Width), float64(f.Height)
	dx, dy := turn(-w/2, -h/2, sin, cos)
	cx, cy := float64(f.X)+w/2, float64(f.Y)+h/2
	x.Attr("draw:transform", "rotate ("+strconv.FormatFloat(-radians(rotation), 'f', -1, 64)+") translate ("+
		Length(int64(math.Round(cx+dx)))+" "+Length(int64(math.Round(cy+dy)))+")")
}

// LinePoints returns the points of the line sh, its frame turned by its
// rotation about its center: the start and the end, flipped as it is.
func LinePoints(sh *model.Shape) (x1, y1, x2, y2 int64) {
	f := sh.Frame
	w, h := float64(f.Width), float64(f.Height)
	ax, ay, bx, by := -w/2, -h/2, w/2, h/2
	if sh.FlipH {
		ax, bx = bx, ax
	}
	if sh.FlipV {
		ay, by = by, ay
	}
	if sh.Rotation != 0 {
		sin, cos := math.Sincos(radians(sh.Rotation))
		ax, ay = turn(ax, ay, sin, cos)
		bx, by = turn(bx, by, sin, cos)
	}
	cx, cy := float64(f.X)+w/2, float64(f.Y)+h/2
	r := func(v float64) int64 { return int64(math.Round(v)) }
	return r(cx + ax), r(cy + ay), r(cx + bx), r(cy + by)
}

// affine is a map of the plane: x to a·x + c·y + e, and y to b·x + d·y + f, y going down.
type affine struct{ a, b, c, d, e, f float64 }

func (m affine) at(x, y float64) (float64, float64) { return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f }

// then returns the map of m, then n.
func (m affine) then(n affine) affine {
	e, f := n.at(m.e, m.f)
	return affine{n.a*m.a + n.c*m.b, n.b*m.a + n.d*m.b, n.a*m.c + n.c*m.d, n.b*m.c + n.d*m.d, e, f}
}

// parseTransform returns the map of draw:transform t, of its steps one after the other as
// LibreOffice takes them, ok false when it is none.
func parseTransform(t string) (m affine, ok bool) {
	m = affine{a: 1, d: 1}
	for t = strings.TrimSpace(t); t != ""; t = strings.TrimLeft(t, ", \t\r\n") {
		name, rest, _ := strings.Cut(t, "(")
		args, after, closed := strings.Cut(rest, ")")
		step, known := transformStep(strings.TrimSpace(name), strings.Fields(strings.ReplaceAll(args, ",", " ")))
		if !closed || !known {
			return affine{}, false
		}
		m, t, ok = m.then(step), after, true
	}
	return m, ok
}

// transformStep returns the map of a step of a draw:transform: its angles, in radians, turn
// and lean counterclockwise.
func transformStep(name string, args []string) (affine, bool) {
	if len(args) == 0 || len(args) > 6 {
		return affine{}, false
	}
	var v [6]float64
	for i, a := range args {
		if name == "translate" || i >= 4 {
			l, ok := ParseLength(a)
			if !ok {
				return affine{}, false
			}
			v[i] = float64(l)
			continue
		}
		n, err := strconv.ParseFloat(a, 64)
		if err != nil || math.IsNaN(n) || math.Abs(n) > 1e6 {
			return affine{}, false
		}
		v[i] = n
	}
	switch {
	case name == "rotate" && len(args) == 1:
		sin, cos := math.Sincos(-v[0])
		return affine{cos, sin, -sin, cos, 0, 0}, true
	case name == "skewX" && len(args) == 1:
		return affine{1, 0, -math.Tan(v[0]), 1, 0, 0}, true
	case name == "skewY" && len(args) == 1:
		return affine{1, -math.Tan(v[0]), 0, 1, 0, 0}, true
	case name == "scale" && len(args) == 1:
		return affine{v[0], 0, 0, v[0], 0, 0}, true
	case name == "scale" && len(args) == 2:
		return affine{v[0], 0, 0, v[1], 0, 0}, true
	case name == "translate" && len(args) <= 2:
		return affine{1, 0, 0, 1, v[0], v[1]}, true
	case name == "matrix" && len(args) == 6:
		return affine{v[0], v[1], v[2], v[3], v[4], v[5]}, true
	}
	return affine{}, false
}

// put puts sh where m does: its frame turned about its center, and mirrored down when m
// mirrors it. It returns how much further right its bottom is than its top when it leans,
// which frames do not.
func (m affine) put(sh *model.Shape) (lean float64) {
	f := &sh.Frame
	w, h := float64(f.Width), float64(f.Height)
	across := math.Hypot(m.a, m.b)
	sh.Rotation = model.Turn(int32(math.Round(math.Atan2(m.b, m.a)*180/math.Pi*60000)), 0)
	sin, cos := math.Sincos(math.Atan2(m.b, m.a))
	lean, down := (cos*m.c+sin*m.d)*h, cos*m.d-sin*m.c
	x, y := m.at(float64(f.X)+w/2, float64(f.Y)+h/2)
	w, h = min(w*across, maxLength), min(h*math.Abs(down), maxLength)
	*f = model.Rect{X: rounded(x - w/2), Y: rounded(y - h/2), Width: rounded(w), Height: rounded(h)}
	if down < 0 {
		sh.FlipV, lean = !sh.FlipV, -lean
	}
	return lean
}

func rounded(v float64) int64 { return int64(math.Round(min(max(v, -maxLength), maxLength))) }

// leanPath makes the outline of sh, a path, one the bottom of which is by further right than
// its top, in a frame wide enough for it.
func leanPath(sh *model.Shape, by float64) {
	p, f := sh.Geometry.Path, &sh.Frame
	if p == nil || f.Width <= 0 || p.Height <= 0 || math.Abs(by) < 1 || math.Abs(by) > maxLength {
		return
	}
	units := p.Width / float64(f.Width)
	for _, sp := range p.SubPaths {
		for i := range sp.Commands {
			pts := sp.Commands[i].Points()
			for k := range pts {
				pts[k].X += (max(-by, 0) + by*pts[k].Y/p.Height) * units
			}
		}
	}
	p.Width += math.Abs(by) * units
	f.X -= rounded(math.Abs(by) / 2)
	f.Width += rounded(math.Abs(by))
}
