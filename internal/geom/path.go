package geom

import (
	"math"

	"github.com/b0r1ssh/kells/internal/model"
)

// builder builds a subpath, keeping track of the current point.
type builder struct {
	sp         model.SubPath
	cur, start model.PathPoint
	open       bool // a figure is started
}

func (b *builder) add(op model.PathOp, pts ...model.PathPoint) {
	c := model.PathCommand{Op: op}
	copy(c.Pts[:], pts)
	b.sp.Commands = append(b.sp.Commands, c)
}

func (b *builder) moveTo(p model.PathPoint) {
	b.add(model.MoveTo, p)
	b.cur, b.start, b.open = p, p, true
}

// begin starts a figure at the current point when none is started: a path
// may draw before it moves.
func (b *builder) begin() {
	if !b.open {
		b.moveTo(b.cur)
	}
}

func (b *builder) lineTo(p model.PathPoint) {
	b.begin()
	b.add(model.LineTo, p)
	b.cur = p
}

func (b *builder) cubicTo(c1, c2, p model.PathPoint) {
	b.begin()
	b.add(model.CubicTo, c1, c2, p)
	b.cur = p
}

// quadTo draws a quadratic curve as the cubic curve it is.
func (b *builder) quadTo(q, p model.PathPoint) {
	p0 := b.cur
	c1 := model.PathPoint{X: p0.X + 2.0/3*(q.X-p0.X), Y: p0.Y + 2.0/3*(q.Y-p0.Y)}
	c2 := model.PathPoint{X: p.X + 2.0/3*(q.X-p.X), Y: p.Y + 2.0/3*(q.Y-p.Y)}
	b.cubicTo(c1, c2, p)
}

func (b *builder) close() {
	if b.open {
		b.add(model.ClosePath)
		b.cur, b.open = b.start, false
	}
}

// arcTo draws the arc of DrawingML ([ECMA-376] 20.1.9.3): an arc of the
// ellipse of radii wR and hR, from the current point, which lies on it at
// angle stAng, sweeping swAng radians, clockwise when positive. The angles
// are those of rays from the center of the ellipse, not of its
// parametrization. The ellipse is then scaled by sx and sy.
func (b *builder) arcTo(wR, hR, stAng, swAng, sx, sy float64) {
	b.begin()
	if swAng == 0 {
		return
	}
	t1 := param(wR, hR, stAng)
	t2 := param(wR, hR, stAng+swAng)
	dt := t2 - t1
	turns := math.Floor(math.Abs(swAng) / (2 * math.Pi))
	if swAng > 0 {
		for dt <= 0 {
			dt += 2 * math.Pi
		}
		dt += 2 * math.Pi * turns
		if dt > 2*math.Pi*(turns+1)-1e-9 && turns > 0 {
			dt -= 2 * math.Pi
		}
	} else {
		for dt >= 0 {
			dt -= 2 * math.Pi
		}
		dt -= 2 * math.Pi * turns
		if dt < -2*math.Pi*(turns+1)+1e-9 && turns > 0 {
			dt += 2 * math.Pi
		}
	}
	// No more than a full turn is drawn.
	dt = math.Max(-2*math.Pi, math.Min(2*math.Pi, dt))
	rx, ry := wR*sx, hR*sy
	cx := b.cur.X - rx*math.Cos(t1)
	cy := b.cur.Y - ry*math.Sin(t1)
	b.ellipse(cx, cy, rx, ry, t1, dt)
}

// param returns the parametric angle of the point of the ellipse of radii
// rx and ry on the ray at angle a.
func param(rx, ry, a float64) float64 {
	if rx == 0 || ry == 0 {
		return a
	}
	return math.Atan2(rx*math.Sin(a), ry*math.Cos(a))
}

// ellipse draws an arc of the ellipse of center cx, cy and radii rx, ry,
// from parametric angle t sweeping dt radians, as cubic curves of at most
// a quarter turn each.
func (b *builder) ellipse(cx, cy, rx, ry, t, dt float64) {
	n := max(1, int(math.Ceil(math.Abs(dt)/(math.Pi/2)-1e-9)))
	step := dt / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	at := func(a float64) model.PathPoint {
		return model.PathPoint{X: cx + rx*math.Cos(a), Y: cy + ry*math.Sin(a)}
	}
	for i := range n {
		a0, a1 := t+float64(i)*step, t+float64(i+1)*step
		p0, p3 := at(a0), at(a1)
		c1 := model.PathPoint{X: p0.X - k*rx*math.Sin(a0), Y: p0.Y + k*ry*math.Cos(a0)}
		c2 := model.PathPoint{X: p3.X + k*rx*math.Sin(a1), Y: p3.Y - k*ry*math.Cos(a1)}
		b.cubicTo(c1, c2, p3)
	}
}
