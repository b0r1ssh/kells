package geom

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

var errSVG = errors.New("geom: invalid SVG path")

// ParseSVGPath reads SVG path data ([SVG] 8.3), as the svg:d of ODF
// paths: its figures become one SubPath, in the coordinates of the data.
// Arcs and quadratic curves become cubic curves.
func ParseSVGPath(d string) (model.SubPath, error) {
	s := svgScanner{s: d}
	var b builder
	var cmd byte
	var ctrl model.PathPoint // the last control point, for S and T
	var last byte
	for n := 0; ; n++ {
		if n > maxPathTokens {
			return model.SubPath{}, errSVG
		}
		s.skip()
		if s.i >= len(s.s) {
			break
		}
		if c := s.s[s.i]; isSVGCommand(c) {
			cmd = c
			s.i++
		} else if cmd == 0 {
			return model.SubPath{}, errSVG
		}
		rel := cmd >= 'a'
		abs := func(p model.PathPoint) model.PathPoint {
			if rel {
				p.X += b.cur.X
				p.Y += b.cur.Y
			}
			return p
		}
		pt := func() (model.PathPoint, bool) {
			x, ok1 := s.number()
			y, ok2 := s.number()
			return abs(model.PathPoint{X: x, Y: y}), ok1 && ok2
		}
		up := cmd &^ 0x20
		var ok bool
		switch up {
		case 'Z':
			b.close()
			last = 'Z'
			continue
		case 'M':
			var p model.PathPoint
			if p, ok = pt(); ok {
				b.moveTo(p)
				// Further pairs are lines.
				if rel {
					cmd = 'l'
				} else {
					cmd = 'L'
				}
			}
		case 'L':
			var p model.PathPoint
			if p, ok = pt(); ok {
				b.lineTo(p)
			}
		case 'H', 'V':
			var v float64
			if v, ok = s.number(); ok {
				p := b.cur
				switch {
				case up == 'H' && rel:
					p.X += v
				case up == 'H':
					p.X = v
				case rel:
					p.Y += v
				default:
					p.Y = v
				}
				b.lineTo(p)
			}
		case 'C':
			c1, ok1 := pt()
			c2, ok2 := pt()
			p, ok3 := pt()
			if ok = ok1 && ok2 && ok3; ok {
				b.cubicTo(c1, c2, p)
				ctrl = c2
			}
		case 'S':
			c1 := b.cur
			if last == 'C' || last == 'S' {
				c1 = model.PathPoint{X: 2*b.cur.X - ctrl.X, Y: 2*b.cur.Y - ctrl.Y}
			}
			c2, ok1 := pt()
			p, ok2 := pt()
			if ok = ok1 && ok2; ok {
				b.cubicTo(c1, c2, p)
				ctrl = c2
			}
		case 'Q':
			q, ok1 := pt()
			p, ok2 := pt()
			if ok = ok1 && ok2; ok {
				b.quadTo(q, p)
				ctrl = q
			}
		case 'T':
			q := b.cur
			if last == 'Q' || last == 'T' {
				q = model.PathPoint{X: 2*b.cur.X - ctrl.X, Y: 2*b.cur.Y - ctrl.Y}
			}
			var p model.PathPoint
			if p, ok = pt(); ok {
				b.quadTo(q, p)
				ctrl = q
			}
		case 'A':
			rx, ok1 := s.number()
			ry, ok2 := s.number()
			rot, ok3 := s.number()
			large, ok4 := s.flag()
			sweep, ok5 := s.flag()
			p, ok6 := pt()
			if ok = ok1 && ok2 && ok3 && ok4 && ok5 && ok6; ok {
				b.svgArc(rx, ry, rot, large, sweep, p)
			}
		}
		if !ok {
			return model.SubPath{}, errSVG
		}
		last = up
	}
	return b.sp, nil
}

func isSVGCommand(c byte) bool { return strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", c) >= 0 }

type svgScanner struct {
	s string
	i int
}

func (s *svgScanner) skip() {
	for s.i < len(s.s) && (s.s[s.i] == ' ' || s.s[s.i] == ',' || s.s[s.i] == '\t' || s.s[s.i] == '\n' || s.s[s.i] == '\r') {
		s.i++
	}
}

func (s *svgScanner) number() (float64, bool) {
	s.skip()
	start := s.i
	if s.i < len(s.s) && (s.s[s.i] == '-' || s.s[s.i] == '+') {
		s.i++
	}
	dot, exp := false, false
	for s.i < len(s.s) {
		c := s.s[s.i]
		switch {
		case c >= '0' && c <= '9':
		case c == '.' && !dot && !exp:
			dot = true
		case (c == 'e' || c == 'E') && !exp && s.i > start:
			exp = true
			if s.i+1 < len(s.s) && (s.s[s.i+1] == '-' || s.s[s.i+1] == '+') {
				s.i++
			}
		default:
			goto done
		}
		s.i++
	}
done:
	v, err := strconv.ParseFloat(s.s[start:s.i], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// flag reads an arc flag, which may touch the next number ("a1 1 0 01 5 5").
func (s *svgScanner) flag() (bool, bool) {
	s.skip()
	if s.i < len(s.s) && (s.s[s.i] == '0' || s.s[s.i] == '1') {
		s.i++
		return s.s[s.i-1] == '1', true
	}
	return false, false
}

// svgArc draws an SVG elliptical arc to p ([SVG] F.6.5).
func (b *builder) svgArc(rx, ry, rotDeg float64, large, sweep bool, p model.PathPoint) {
	p0 := b.cur
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || p0 == p {
		b.lineTo(p)
		return
	}
	phi := rotDeg * math.Pi / 180
	cos, sin := math.Cos(phi), math.Sin(phi)
	dx, dy := (p0.X-p.X)/2, (p0.Y-p.Y)/2
	x1 := cos*dx + sin*dy
	y1 := -sin*dx + cos*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	k := 0.0
	if den > 0 && num > 0 {
		k = math.Sqrt(num / den)
	}
	if large == sweep {
		k = -k
	}
	cx1, cy1 := k*rx*y1/ry, -k*ry*x1/rx
	cx := cos*cx1 - sin*cy1 + (p0.X+p.X)/2
	cy := sin*cx1 + cos*cy1 + (p0.Y+p.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 { return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy) }
	t1 := ang(1, 0, (x1-cx1)/rx, (y1-cy1)/ry)
	dt := ang((x1-cx1)/rx, (y1-cy1)/ry, (-x1-cx1)/rx, (-y1-cy1)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	// Draw on the unrotated ellipse, then rotate the points.
	var e builder
	e.cur = model.PathPoint{X: rx * math.Cos(t1), Y: ry * math.Sin(t1)}
	e.open = true
	e.ellipse(0, 0, rx, ry, t1, dt)
	tr := func(q model.PathPoint) model.PathPoint {
		return model.PathPoint{X: cos*q.X - sin*q.Y + cx, Y: sin*q.X + cos*q.Y + cy}
	}
	for _, c := range e.sp.Commands {
		if c.Op == model.CubicTo {
			b.cubicTo(tr(c.Pts[0]), tr(c.Pts[1]), tr(c.Pts[2]))
		}
	}
	b.cur = p
}

// ParsePoints reads the draw:points of an ODF polygon or polyline: pairs of
// numbers.
func ParsePoints(s string) ([]model.PathPoint, error) {
	sc := svgScanner{s: s}
	var out []model.PathPoint
	for {
		sc.skip()
		if sc.i >= len(sc.s) {
			return out, nil
		}
		if len(out) > maxPathTokens {
			return nil, errSVG
		}
		x, ok1 := sc.number()
		y, ok2 := sc.number()
		if !ok1 || !ok2 {
			return nil, errSVG
		}
		out = append(out, model.PathPoint{X: x, Y: y})
	}
}

// Polygon returns the figure through pts, closed or not.
func Polygon(pts []model.PathPoint, closed bool) model.SubPath {
	var b builder
	for i, p := range pts {
		if i == 0 {
			b.moveTo(p)
		} else {
			b.lineTo(p)
		}
	}
	if closed && len(pts) > 0 {
		b.close()
	}
	return b.sp
}
