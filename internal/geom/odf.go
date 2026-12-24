package geom

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Enhanced is the draw:enhanced-geometry of an ODF custom shape ([ODF]
// 19.145): a path in a view box, computed with equations from modifiers.
type Enhanced struct {
	ViewBox   [4]float64 // x, y, width, height
	Path      string     // draw:enhanced-path
	Equations map[string]string
	Modifiers []float64
	TextAreas string // draw:text-areas
	// LogWidth and LogHeight are the size of the shape in hundredths of a
	// millimeter, which a view box of zero size stands for.
	LogWidth, LogHeight float64
}

// maxEnhanced bounds the work spent on one geometry read from a file.
const (
	maxEquationDepth = 64
	maxPathTokens    = 1 << 16
)

var errEnhanced = errors.New("geom: invalid enhanced geometry")

// Eval draws the geometry in the coordinates of its view box.
func (g *Enhanced) Eval() (model.Path, error) {
	w, h := g.ViewBox[2], g.ViewBox[3]
	if w <= 0 || h <= 0 {
		w, h = g.LogWidth, g.LogHeight
	}
	ev := &odfEval{g: g, w: w, h: h, cache: map[string]float64{}, busy: map[string]bool{}}
	toks := strings.Fields(g.Path)
	if len(toks) > maxPathTokens {
		return model.Path{}, errEnhanced
	}
	p := model.Path{Width: w, Height: h}
	ox, oy := g.ViewBox[0], g.ViewBox[1]
	if g.ViewBox[2] <= 0 || g.ViewBox[3] <= 0 {
		ox, oy = 0, 0
	}
	b := &builder{}
	flush := func() {
		if len(b.sp.Commands) > 0 {
			p.SubPaths = append(p.SubPaths, b.sp)
		}
		*b = builder{cur: b.cur}
	}
	cmd := byte('M')
	i := 0
	num := func() (float64, bool) {
		if i >= len(toks) || isCommand(toks[i]) {
			return 0, false
		}
		v := ev.param(toks[i])
		i++
		return v, true
	}
	pt := func() (model.PathPoint, bool) {
		x, ok1 := num()
		y, ok2 := num()
		return model.PathPoint{X: x - ox, Y: y - oy}, ok1 && ok2
	}
	for i < len(toks) {
		if isCommand(toks[i]) {
			cmd = toks[i][0]
			i++
			switch cmd {
			case 'Z':
				b.close()
				continue
			case 'N':
				flush()
				continue
			case 'F':
				b.sp.Fill = model.NoPathFill
				continue
			case 'S':
				b.sp.NoStroke = true
				continue
			case 'H':
				b.sp.Fill = model.Darken
				continue
			case 'I':
				b.sp.Fill = model.DarkenLess
				continue
			case 'J':
				b.sp.Fill = model.Lighten
				continue
			case 'K':
				b.sp.Fill = model.LightenLess
				continue
			}
		}
		start := i
		switch cmd {
		case 'M':
			if p, ok := pt(); ok {
				b.moveTo(p)
				cmd = 'L' // further points are lines, as in SVG
			}
		case 'L':
			if p, ok := pt(); ok {
				b.lineTo(p)
			}
		case 'C':
			c1, ok1 := pt()
			c2, ok2 := pt()
			e, ok3 := pt()
			if ok1 && ok2 && ok3 {
				b.cubicTo(c1, c2, e)
			}
		case 'Q':
			c, ok1 := pt()
			e, ok2 := pt()
			if ok1 && ok2 {
				b.quadTo(c, e)
			}
		case 'A', 'B', 'V', 'W':
			p1, ok1 := pt()
			p2, ok2 := pt()
			p3, ok3 := pt()
			p4, ok4 := pt()
			if ok1 && ok2 && ok3 && ok4 {
				b.boxArc(p1, p2, p3, p4, cmd == 'V' || cmd == 'W', cmd == 'A' || cmd == 'W')
			}
		case 'T', 'U':
			c, ok1 := pt()
			rx, ok2 := num()
			ry, ok3 := num()
			t0, ok4 := num()
			t1, ok5 := num()
			if ok1 && ok2 && ok3 && ok4 && ok5 {
				b.angleEllipse(c, rx, ry, t0, t1, cmd == 'T')
			}
		case 'G':
			wr, ok1 := num()
			hr, ok2 := num()
			st, ok3 := num()
			sw, ok4 := num()
			if ok1 && ok2 && ok3 && ok4 {
				b.arcTo(wr, hr, st*math.Pi/180, sw*math.Pi/180, 1, 1)
			}
		case 'X', 'Y':
			if p, ok := pt(); ok {
				b.quadrant(p, cmd == 'X')
				// Further points alternate the direction of the tangent.
				if cmd == 'X' {
					cmd = 'Y'
				} else {
					cmd = 'X'
				}
			}
		}
		if i == start && i < len(toks) && !isCommand(toks[i]) { // a parameter where none is expected
			i++
		}
	}
	flush()
	if ta := strings.Fields(g.TextAreas); len(ta) >= 4 {
		for k := range 4 {
			v := ev.param(ta[k])
			if k%2 == 0 {
				v -= ox
			} else {
				v -= oy
			}
			p.TextArea[k] = v
		}
	}
	return p, nil
}

func isCommand(t string) bool {
	return len(t) == 1 && t[0] >= 'A' && t[0] <= 'Z'
}

// boxArc draws the arc of the ellipse inscribed in the box p1 p2, from the
// ray through p3 to the ray through p4: counterclockwise, or clockwise.
// With line set, a line joins the current point to the start of the arc;
// otherwise the arc starts a new figure.
func (b *builder) boxArc(p1, p2, p3, p4 model.PathPoint, clockwise, line bool) {
	cx, cy := (p1.X+p2.X)/2, (p1.Y+p2.Y)/2
	rx, ry := math.Abs(p2.X-p1.X)/2, math.Abs(p2.Y-p1.Y)/2
	a0 := param(rx, ry, math.Atan2(p3.Y-cy, p3.X-cx))
	a1 := param(rx, ry, math.Atan2(p4.Y-cy, p4.X-cx))
	start := model.PathPoint{X: cx + rx*math.Cos(a0), Y: cy + ry*math.Sin(a0)}
	if line && b.open {
		b.lineTo(start)
	} else {
		b.moveTo(start)
	}
	dt := a1 - a0
	if clockwise {
		for dt <= 0 {
			dt += 2 * math.Pi
		}
	} else {
		for dt >= 0 {
			dt -= 2 * math.Pi
		}
	}
	b.ellipse(cx, cy, rx, ry, a0, dt)
}

// angleEllipse draws the arc of the ellipse of center c and radii rx, ry
// from angle t0 to t1, in degrees counterclockwise, as LibreOffice reads
// the T and U commands.
func (b *builder) angleEllipse(c model.PathPoint, rx, ry, t0, t1 float64, line bool) {
	// The end comes after the start, at most a full turn after it: more
	// turns draw nothing more, and equations can give any angle.
	sweep := t1 - t0
	switch {
	case math.IsNaN(sweep) || math.IsInf(sweep, 0):
		sweep = 360
	case sweep <= 0:
		if sweep = math.Mod(sweep, 360); sweep <= 0 {
			sweep += 360
		}
	case sweep > 360:
		sweep = 360
	}
	a0 := -math.Mod(t0, 360) * math.Pi / 180
	dt := -sweep * math.Pi / 180
	start := model.PathPoint{X: c.X + rx*math.Cos(a0), Y: c.Y + ry*math.Sin(a0)}
	if line && b.open {
		b.lineTo(start)
	} else {
		b.moveTo(start)
	}
	b.ellipse(c.X, c.Y, rx, ry, a0, dt)
}

// quadrant draws a quarter of an ellipse from the current point to p,
// leaving horizontally (x) or vertically.
func (b *builder) quadrant(p model.PathPoint, x bool) {
	p0 := b.cur
	const k = 0.5522847498
	var c1, c2 model.PathPoint
	if x {
		c1 = model.PathPoint{X: p0.X + k*(p.X-p0.X), Y: p0.Y}
		c2 = model.PathPoint{X: p.X, Y: p.Y + k*(p0.Y-p.Y)}
	} else {
		c1 = model.PathPoint{X: p0.X, Y: p0.Y + k*(p.Y-p0.Y)}
		c2 = model.PathPoint{X: p.X + k*(p0.X-p.X), Y: p.Y}
	}
	b.cubicTo(c1, c2, p)
}

// odfEval evaluates the parameters and equations of an enhanced geometry.
type odfEval struct {
	g     *Enhanced
	w, h  float64
	cache map[string]float64
	busy  map[string]bool
	depth int
}

// param returns the value of a parameter of a path: a number, an equation
// (?f1), a modifier ($0) or a constant.
func (e *odfEval) param(t string) float64 {
	switch {
	case strings.HasPrefix(t, "?"):
		return e.equation(t[1:])
	case strings.HasPrefix(t, "$"):
		n, err := strconv.Atoi(t[1:])
		if err != nil || n < 0 || n >= len(e.g.Modifiers) {
			return 0
		}
		return e.g.Modifiers[n]
	}
	if v, ok := e.constant(t); ok {
		return v
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func (e *odfEval) constant(name string) (float64, bool) {
	vb := e.g.ViewBox
	switch name {
	case "pi":
		return math.Pi, true
	case "left":
		return vb[0], true
	case "top":
		return vb[1], true
	case "right":
		return vb[0] + e.w, true
	case "bottom":
		return vb[1] + e.h, true
	case "width":
		return e.w, true
	case "height":
		return e.h, true
	case "logwidth":
		return e.g.LogWidth, true
	case "logheight":
		return e.g.LogHeight, true
	case "hasstroke", "hasfill":
		return 1, true
	case "xstretch", "ystretch":
		return 0, true
	}
	return 0, false
}

func (e *odfEval) equation(name string) float64 {
	if v, ok := e.cache[name]; ok {
		return v
	}
	f, ok := e.g.Equations[name]
	if !ok || e.busy[name] || e.depth >= maxEquationDepth {
		return 0
	}
	e.busy[name] = true
	e.depth++
	p := &formulaParser{s: f, e: e}
	v := p.expr()
	e.depth--
	delete(e.busy, name)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	e.cache[name] = v
	return v
}

// formulaParser evaluates a draw:formula ([ODF] 19.171) as it parses it.
type formulaParser struct {
	s     string
	i     int
	e     *odfEval
	depth int
}

func (p *formulaParser) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *formulaParser) peek() byte {
	p.skip()
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *formulaParser) expr() float64 {
	v := p.term()
	for {
		switch p.peek() {
		case '+':
			p.i++
			v += p.term()
		case '-':
			p.i++
			v -= p.term()
		default:
			return v
		}
	}
}

func (p *formulaParser) term() float64 {
	v := p.factor()
	for {
		switch p.peek() {
		case '*':
			p.i++
			v *= p.factor()
		case '/':
			p.i++
			d := p.factor()
			if d == 0 {
				v = 0
			} else {
				v /= d
			}
		default:
			return v
		}
	}
}

func (p *formulaParser) factor() float64 {
	if p.depth > maxEquationDepth {
		p.i = len(p.s)
		return 0
	}
	p.depth++
	defer func() { p.depth-- }()
	switch c := p.peek(); {
	case c == '-':
		p.i++
		return -p.factor()
	case c == '+':
		p.i++
		return p.factor()
	case c == '(':
		p.i++
		v := p.expr()
		if p.peek() == ')' {
			p.i++
		}
		return v
	case c == '?' || c == '$':
		start := p.i
		p.i++
		for p.i < len(p.s) && isNameChar(p.s[p.i]) {
			p.i++
		}
		return p.e.param(p.s[start:p.i])
	case c >= '0' && c <= '9' || c == '.':
		start := p.i
		for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.' || p.s[p.i] == 'e' || p.s[p.i] == 'E' ||
			(p.s[p.i] == '-' || p.s[p.i] == '+') && p.i > start && (p.s[p.i-1] == 'e' || p.s[p.i-1] == 'E')) {
			p.i++
		}
		v, _ := strconv.ParseFloat(p.s[start:p.i], 64)
		return v
	case isNameChar(c):
		start := p.i
		for p.i < len(p.s) && isNameChar(p.s[p.i]) {
			p.i++
		}
		name := p.s[start:p.i]
		if p.peek() == '(' {
			p.i++
			var args []float64
			for p.peek() != ')' && p.i < len(p.s) {
				args = append(args, p.expr())
				if p.peek() == ',' {
					p.i++
				} else if p.peek() != ')' {
					break
				}
			}
			if p.peek() == ')' {
				p.i++
			}
			return call(name, args)
		}
		v, _ := p.e.constant(name)
		return v
	}
	p.i = len(p.s) // unexpected: stop
	return 0
}

func isNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func call(name string, a []float64) float64 {
	arg := func(i int) float64 {
		if i < len(a) {
			return a[i]
		}
		return 0
	}
	x, y, z := arg(0), arg(1), arg(2)
	switch name {
	case "abs":
		return math.Abs(x)
	case "sqrt":
		return math.Sqrt(math.Max(x, 0))
	case "sin":
		return math.Sin(x)
	case "cos":
		return math.Cos(x)
	case "tan":
		return math.Tan(x)
	case "atan":
		return math.Atan(x)
	case "atan2":
		return math.Atan2(x, y)
	case "min":
		return math.Min(x, y)
	case "max":
		return math.Max(x, y)
	case "if":
		if x > 0 {
			return y
		}
		return z
	}
	return 0
}
