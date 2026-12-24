package geom

import (
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Def is a geometry defined by guides, as DrawingML defines its presets
// ([ECMA-376] 20.1.9).
type Def struct {
	Av    []Guide // adjust values, with their defaults
	Gd    []Guide // guides, evaluated in order
	Paths []PathDef
	// Rect is the text rectangle: left, top, right and bottom, as guide
	// names or numbers. Empty strings are the whole frame.
	Rect [4]string
	// Sites are the connection sites: the angle at which a connector
	// leaves each, then its x and y, as guide names or numbers.
	Sites [][3]string
}

// Guide is a named formula: an operator and its operands, which are guide
// names or numbers ("*/ w adj 100000" is Op "*/", Args ["w", "adj",
// "100000"]).
type Guide struct {
	Name string
	Op   string
	Args []string
}

// ParseGuide parses the formula fmla of the guide name.
func ParseGuide(name, fmla string) Guide {
	g := Guide{Name: name}
	if f := strings.Fields(fmla); len(f) > 0 {
		g.Op, g.Args = f[0], f[1:]
	}
	return g
}

// PathDef is a path of a Def.
type PathDef struct {
	// W and H are the space of the path; zero is that of the shape.
	W, H     float64
	Fill     model.PathFill
	NoStroke bool
	Cmds     []Cmd
}

// Cmd is a command of a PathDef: "moveTo", "lnTo", "quadBezTo" and
// "cubicBezTo" take the coordinates of their points in Args, x then y;
// "arcTo" takes wR, hR, stAng and swAng; "close" none.
type Cmd struct {
	Op   string
	Args []string
}

// MaxGuides and MaxCommands bound the guides and the commands of the paths
// of a Def read from a file: Eval draws nothing of one of more guides.
const (
	MaxGuides   = 4096
	MaxCommands = 1 << 16
)

// Eval draws d on a frame of w × h with the adjust values adj, which
// override the defaults of d: the path, and its text area, are in the
// space of the frame.
func (d *Def) Eval(w, h float64, adj map[string]int64) model.Path {
	if len(d.Av)+len(d.Gd) > MaxGuides {
		return model.Path{Width: w, Height: h}
	}
	e := d.guides(w, h, adj)
	p := model.Path{Width: w, Height: h}
	for _, pd := range d.Paths {
		p.SubPaths = append(p.SubPaths, e.path(pd))
	}
	if d.Rect != [4]string{} {
		for i, s := range d.Rect {
			p.TextArea[i] = e.value(s)
		}
	}
	return p
}

// guides returns the guides of d evaluated on a frame of w × h with the
// adjust values adj.
func (d *Def) guides(w, h float64, adj map[string]int64) *env {
	e := newEnv(w, h)
	for _, g := range d.Av {
		if v, ok := adj[g.Name]; ok {
			e.vars[g.Name] = float64(v)
			continue
		}
		e.vars[g.Name] = e.formula(g)
	}
	for _, g := range d.Gd {
		e.vars[g.Name] = e.formula(g)
	}
	return e
}

// Site is a connection site: where it is, and the angle at which a
// connector leaves it, in degrees clockwise from the right.
type Site struct {
	At    model.PathPoint
	Angle float64
}

// Sites returns the connection sites of the geometry g on a frame of
// w × h: those of its preset, in their order, or for a path or a preset of
// none the middles of the sides of the frame, from the top
// counterclockwise, as those of a rectangle.
func Sites(g model.Geometry, w, h float64) []Site {
	d := Preset(g.Preset)
	if g.Path != nil || d == nil || len(d.Sites) == 0 {
		d = Preset("rect")
	}
	e := d.guides(w, h, g.Adjust)
	out := make([]Site, len(d.Sites))
	for i, s := range d.Sites {
		out[i] = Site{At: model.PathPoint{X: e.value(s[1]), Y: e.value(s[2])}, Angle: e.value(s[0]) / 60000}
	}
	return out
}

// Adjusts returns the names of the adjust values of d, in order, and their
// defaults.
func (d *Def) Adjusts() (names []string, defaults []int64) {
	e := newEnv(100000, 100000)
	for _, g := range d.Av {
		names = append(names, g.Name)
		defaults = append(defaults, int64(math.Round(e.formula(g))))
	}
	return names, defaults
}

// env evaluates guides.
type env struct {
	w, h float64
	vars map[string]float64
}

// newEnv returns the guides every geometry has on a frame of w × h.
func newEnv(w, h float64) *env {
	ss, ls := math.Min(w, h), math.Max(w, h)
	vars := map[string]float64{
		"w": w, "h": h, "l": 0, "t": 0, "r": w, "b": h,
		"hc": w / 2, "vc": h / 2, "ss": ss, "ls": ls,
		"cd2": 10800000, "cd4": 5400000, "cd8": 2700000,
		"3cd4": 16200000, "3cd8": 8100000, "5cd8": 13500000, "7cd8": 18900000,
	}
	for _, n := range []int{2, 3, 4, 5, 6, 8, 10, 12, 16, 32} {
		s := strconv.Itoa(n)
		vars["wd"+s] = w / float64(n)
		vars["hd"+s] = h / float64(n)
		vars["ssd"+s] = ss / float64(n)
	}
	return &env{w: w, h: h, vars: vars}
}

// value returns the value of an operand: a guide or a number. An unknown
// name is 0.
func (e *env) value(s string) float64 {
	if v, ok := e.vars[s]; ok {
		return v
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// angle converts an angle in 60,000ths of a degree to radians.
func angle(v float64) float64 { return v / 60000 * math.Pi / 180 }

// formula evaluates a guide ([ECMA-376] 20.1.9.11).
func (e *env) formula(g Guide) float64 {
	a := func(i int) float64 {
		if i < len(g.Args) {
			return e.value(g.Args[i])
		}
		return 0
	}
	x, y, z := a(0), a(1), a(2)
	var v float64
	switch g.Op {
	case "*/":
		if z != 0 {
			v = x * y / z
		}
	case "+-":
		v = x + y - z
	case "+/":
		if z != 0 {
			v = (x + y) / z
		}
	case "?:":
		if x > 0 {
			v = y
		} else {
			v = z
		}
	case "abs":
		v = math.Abs(x)
	case "at2":
		v = math.Atan2(y, x) * 180 / math.Pi * 60000
	case "cat2":
		v = x * math.Cos(math.Atan2(z, y))
	case "cos":
		v = x * math.Cos(angle(y))
	case "max":
		v = math.Max(x, y)
	case "min":
		v = math.Min(x, y)
	case "mod":
		v = math.Sqrt(x*x + y*y + z*z)
	case "pin":
		switch {
		case y < x:
			v = x
		case y > z:
			v = z
		default:
			v = y
		}
	case "sat2":
		v = x * math.Sin(math.Atan2(z, y))
	case "sin":
		v = x * math.Sin(angle(y))
	case "sqrt":
		v = math.Sqrt(math.Max(x, 0))
	case "tan":
		v = x * math.Tan(angle(y))
	case "val":
		v = x
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// path draws a path of a definition in the space of the frame.
func (e *env) path(pd PathDef) model.SubPath {
	sx, sy := 1.0, 1.0
	if pd.W > 0 {
		sx = e.w / pd.W
	}
	if pd.H > 0 {
		sy = e.h / pd.H
	}
	b := builder{sp: model.SubPath{Fill: pd.Fill, NoStroke: pd.NoStroke}}
	pt := func(c Cmd, i int) model.PathPoint {
		var x, y float64
		if 2*i+1 < len(c.Args) {
			x, y = e.value(c.Args[2*i]), e.value(c.Args[2*i+1])
		}
		return model.PathPoint{X: x * sx, Y: y * sy}
	}
	for _, c := range pd.Cmds {
		switch c.Op {
		case "moveTo":
			b.moveTo(pt(c, 0))
		case "lnTo":
			b.lineTo(pt(c, 0))
		case "quadBezTo":
			b.quadTo(pt(c, 0), pt(c, 1))
		case "cubicBezTo":
			b.cubicTo(pt(c, 0), pt(c, 1), pt(c, 2))
		case "arcTo":
			var v [4]float64
			for i := range min(len(c.Args), 4) {
				v[i] = e.value(c.Args[i])
			}
			b.arcTo(v[0], v[1], angle(v[2]), angle(v[3]), sx, sy)
		case "close":
			b.close()
		}
	}
	return b.sp
}

// PlacedSites returns the connection sites of sh on the frame f, where they
// are about it, mirrored and turned as sh is, and the angles at which
// connectors leave them, those of a text box or a picture those of a
// rectangle.
func PlacedSites(sh *model.Shape, f model.Rect) []Site {
	w, h := float64(f.Width), float64(f.Height)
	g := sh.Geometry
	if sh.Kind != model.DrawnShape {
		g = model.Geometry{}
	}
	sites := Sites(g, w, h)
	sin, cos := math.Sincos(float64(sh.Rotation) / 60000 * math.Pi / 180)
	for i, s := range sites {
		x, y, a := s.At.X, s.At.Y, s.Angle
		if sh.FlipH {
			x, a = w-x, 180-a
		}
		if sh.FlipV {
			y, a = h-y, -a
		}
		dx, dy := x-w/2, y-h/2
		sites[i] = Site{
			At:    model.PathPoint{X: float64(f.X) + w/2 + dx*cos - dy*sin, Y: float64(f.Y) + h/2 + dx*sin + dy*cos},
			Angle: math.Mod(math.Mod(a+float64(sh.Rotation)/60000, 360)+360, 360),
		}
	}
	return sites
}

// NearestSite returns the index of the site of sites nearest p.
func NearestSite(sites []Site, p model.PathPoint) int {
	best, at := math.Inf(1), 0
	for i, s := range sites {
		if d := math.Hypot(s.At.X-p.X, s.At.Y-p.Y); d < best {
			best, at = d, i
		}
	}
	return at
}

// SideOf returns the side of the frame of sh that the site i of its
// geometry is nearest, from the top clockwise: 0 at the top, 1 at the
// right, 2 at the bottom, 3 at the left, as ODF numbers the glue points
// every shape has.
func SideOf(sh *model.Shape, i int) int {
	f := model.Rect{Width: max(sh.Frame.Width, 1), Height: max(sh.Frame.Height, 1)}
	sites := PlacedSites(&model.Shape{Kind: sh.Kind, Geometry: sh.Geometry}, f)
	if i < 0 || i >= len(sites) {
		return 0
	}
	w, h := float64(f.Width), float64(f.Height)
	return NearestSite(sides(w, h), sites[i].At)
}

// SiteAt returns the site of the geometry of sh nearest the middle of its
// side, from the top clockwise as SideOf numbers them.
func SiteAt(sh *model.Shape, side int) int {
	f := model.Rect{Width: max(sh.Frame.Width, 1), Height: max(sh.Frame.Height, 1)}
	s := sides(float64(f.Width), float64(f.Height))
	if side < 0 || side >= len(s) {
		side = 0
	}
	return NearestSite(PlacedSites(&model.Shape{Kind: sh.Kind, Geometry: sh.Geometry}, f), s[side].At)
}

// sides returns the middles of the sides of a frame of w × h, from the top
// clockwise.
func sides(w, h float64) []Site {
	return []Site{{At: model.PathPoint{X: w / 2}}, {At: model.PathPoint{X: w, Y: h / 2}}, {At: model.PathPoint{X: w / 2, Y: h}}, {At: model.PathPoint{Y: h / 2}}}
}
