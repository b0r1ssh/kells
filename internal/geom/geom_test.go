package geom

import (
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6*math.Max(1, math.Abs(b)) }

// ends returns the points the commands of p end at.
func ends(p model.Path) []model.PathPoint {
	var out []model.PathPoint
	for _, sp := range p.SubPaths {
		for _, c := range sp.Commands {
			switch c.Op {
			case model.MoveTo, model.LineTo:
				out = append(out, c.Pts[0])
			case model.CubicTo:
				out = append(out, c.Pts[2])
			}
		}
	}
	return out
}

// TestPresets draws every preset: each draws something finite, within
// reach of its frame, even a frame of no height.
func TestPresets(t *testing.T) {
	t.Parallel()

	names := Names()
	if len(names) != 187 {
		t.Fatalf("%d presets", len(names))
	}
	for _, name := range names {
		for _, size := range [][2]float64{{1000, 600}, {600, 1000}, {500, 0}} {
			pts := ends(Preset(name).Eval(size[0], size[1], nil))
			if len(pts) < 2 {
				t.Errorf("%s: %d points", name, len(pts))
			}
			for _, pt := range pts {
				if math.IsNaN(pt.X) || math.IsNaN(pt.Y) || math.Abs(pt.X) > 5000 || math.Abs(pt.Y) > 5000 {
					t.Errorf("%s %v: point %v", name, size, pt)
					break
				}
			}
		}
	}
	if Preset("nothing") != nil {
		t.Error("an unknown preset defined")
	}
}

func TestEllipse(t *testing.T) {
	t.Parallel()

	p := Outline(model.Geometry{Preset: "ellipse"}, 1000, 600)
	for _, pt := range ends(p) {
		x, y := (pt.X-500)/500, (pt.Y-300)/300
		if !near(x*x+y*y, 1) {
			t.Errorf("point %v off the ellipse", pt)
		}
	}
	// A quarter of a cubic curve is close to the ellipse at its middle.
	c := p.SubPaths[0].Commands[1]
	start := ends(p)[0]
	mid := model.PathPoint{X: (c.Pts[0].X*3 + c.Pts[1].X*3 + start.X + c.Pts[2].X) / 8, Y: (c.Pts[0].Y*3 + c.Pts[1].Y*3 + start.Y + c.Pts[2].Y) / 8}
	x, y := (mid.X-500)/500, (mid.Y-300)/300
	if math.Abs(math.Sqrt(x*x+y*y)-1) > 1e-3 {
		t.Errorf("the curve strays from the ellipse: %v", mid)
	}
	if p.TextArea == [4]float64{} {
		t.Error("an ellipse of no text area")
	}
	if r := Outline(model.Geometry{Preset: "nothing"}, 10, 10); len(ends(r)) != 4 {
		t.Errorf("an unknown preset drawn as %v", ends(r))
	}
}

// TestArcs checks that arcs end where the guides of their presets expect:
// the corners of a rounded rectangle, the end of a pie, the turns of
// a quadratic curve.
func TestArcs(t *testing.T) {
	t.Parallel()

	p := Outline(model.Geometry{Preset: "roundRect", Adjust: map[string]int64{"adj": 50000}}, 1000, 600)
	want := []model.PathPoint{{X: 0, Y: 300}, {X: 300, Y: 0}, {X: 700, Y: 0}, {X: 1000, Y: 300}, {X: 1000, Y: 300}, {X: 700, Y: 600}, {X: 300, Y: 600}, {X: 0, Y: 300}}
	got := ends(p)
	var corners []model.PathPoint
	for i, pt := range got {
		if i == 0 || p.SubPaths[0].Commands[i].Op != model.CubicTo || p.SubPaths[0].Commands[i+1].Op != model.CubicTo {
			corners = append(corners, pt)
		}
	}
	for i := range min(len(want), len(corners)) {
		if !near(corners[i].X, want[i].X) || !near(corners[i].Y, want[i].Y) {
			t.Errorf("roundRect point %d: %v, want %v (all %v)", i, corners[i], want[i], corners)
			break
		}
	}
	// A pie from 0 to 270 degrees, clockwise: the arc ends at the top.
	pts := ends(Outline(model.Geometry{Preset: "pie"}, 1000, 600))
	if top := pts[len(pts)-2]; !near(top.X, 500) || !near(top.Y, 0) {
		t.Errorf("the arc of the pie ends at %v", top)
	}
	if c := pts[len(pts)-1]; !near(c.X, 500) || !near(c.Y, 300) {
		t.Errorf("the center of the pie at %v", c)
	}
	// An arc of more than a turn is drawn once round.
	var b builder
	b.moveTo(model.PathPoint{X: 10, Y: 0})
	b.arcTo(10, 10, 0, 5*math.Pi, 1, 1)
	if n := len(b.sp.Commands); n != 5 {
		t.Errorf("%d commands for an arc of two turns and a half", n)
	}
	// A quadratic curve becomes the cubic curve it is.
	b = builder{}
	b.quadTo(model.PathPoint{X: 3, Y: 3}, model.PathPoint{X: 6, Y: 0})
	if c := b.sp.Commands[1]; c.Op != model.CubicTo || !near(c.Pts[0].X, 2) || !near(c.Pts[1].X, 4) {
		t.Errorf("quadratic curve as %+v", b.sp.Commands)
	}
}

func TestAdjusts(t *testing.T) {
	t.Parallel()

	names, defs := Adjusts("rightArrow")
	if len(names) != 2 || names[0] != "adj1" || defs[0] != 50000 || defs[1] != 50000 {
		t.Errorf("rightArrow adjusts %v %v", names, defs)
	}
	names, defs = Adjusts("star5")
	if len(names) != 3 || names[2] != "vf" || defs[2] != 110557 {
		t.Errorf("star5 adjusts %v %v", names, defs)
	}
	if names, _ := Adjusts("nothing"); names != nil {
		t.Errorf("an unknown preset adjusts %v", names)
	}
	// Each guide operator evaluates; one dividing by zero gives 0.
	e := newEnv(100, 50)
	for _, c := range []struct {
		fmla string
		want float64
	}{
		{"*/ w 3 2", 150}, {"+- w h 10", 140}, {"+/ w h 3", 50}, {"?: 0 1 2", 2}, {"?: 1 1 2", 1},
		{"abs -4", 4}, {"at2 1 1", 2700000}, {"cat2 10 1 0", 10}, {"cos 10 0", 10}, {"max 3 4", 4},
		{"min 3 4", 3}, {"mod 3 4 0", 5}, {"pin 0 7 5", 5}, {"pin 0 -1 5", 0}, {"pin 0 2 5", 2},
		{"sat2 10 0 1", 10}, {"sin 10 5400000", 10}, {"sqrt 16", 4}, {"tan 10 2700000", 10},
		{"val ss", 50}, {"*/ w 1 0", 0}, {"+/ w 1 0", 0}, {"val nothing", 0}, {"sqrt -4", 0}, {"nothing 3", 0},
	} {
		if got := e.formula(ParseGuide("g", c.fmla)); !near(got, c.want) {
			t.Errorf("%s: %v, want %v", c.fmla, got, c.want)
		}
	}
}

func TestMSOGeometry(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		spt  int
		adj  map[int]int32
		w, h float64
		want model.Geometry
	}{
		{1, nil, 4, 3, model.Geometry{}},
		{3, nil, 4, 3, model.Geometry{Preset: "ellipse"}},
		// The defaults of the binary right arrow: a head of a quarter of
		// the width, which is 1.6 times the height.
		{13, nil, 4000, 2500, model.Geometry{Preset: "rightArrow", Adjust: map[string]int64{"adj2": 40000}}},
		{2, map[int]int32{0: 5400}, 4, 3, model.Geometry{Preset: "roundRect", Adjust: map[string]int64{"adj": 25000}}},
		// Angles are 16.16 fixed point; 270 is the top of the ellipse.
		{19, map[int]int32{0: 270 << 16, 1: 0}, 2, 2, model.Geometry{Preset: "arc"}},
		{19, map[int]int32{0: 180 << 16, 1: 0}, 2, 2, model.Geometry{Preset: "arc", Adjust: map[string]int64{"adj1": 10800000}}},
		{61, map[int]int32{0: 0, 1: 21600}, 4, 3, model.Geometry{Preset: "wedgeRectCallout", Adjust: map[string]int64{"adj1": -50000, "adj2": 50000}}},
		{47, nil, 4, 3, model.Geometry{Preset: "borderCallout1", Adjust: map[string]int64{"adj1": 18519, "adj3": 113426, "adj4": -38426}}},
		{110, nil, 4, 3, model.Geometry{Preset: "flowChartDecision"}},
		{187, nil, 4, 4, model.Geometry{Preset: "star4", Adjust: map[string]int64{"adj": 12440}}},
	} {
		g, ok := MSOGeometry(c.spt, c.adj, c.w, c.h)
		if !ok || g.Preset != c.want.Preset || !maps.Equal(g.Adjust, c.want.Adjust) {
			t.Errorf("type %d: %v %v, want %v", c.spt, g, ok, c.want)
		}
	}
	// The trapezoid, which no preset draws wide at the top, is a path.
	g, ok := MSOGeometry(8, nil, 21600, 21600)
	if !ok || g.Path == nil {
		t.Fatalf("trapezoid: %+v %v", g, ok)
	}
	if got := ends(*g.Path); got[1] != (model.PathPoint{X: 21600, Y: 0}) || got[2] != (model.PathPoint{X: 16200, Y: 21600}) {
		t.Errorf("trapezoid: %v", got)
	}
	if typ, mods := ODFType(g); typ != "non-primitive" || mods != nil {
		t.Errorf("the type of a path: %q %v", typ, mods)
	}
	if p := Outline(g, 100, 50); p.Width != 100 || ends(p)[2] != (model.PathPoint{X: 75, Y: 50}) || p.TextArea[2] != 87.5 {
		t.Errorf("the trapezoid stretched: %v %v", ends(p), p.TextArea)
	}
	// A freeform and lines.
	for _, spt := range []int{0, 20, 32, 34} {
		if _, ok := MSOGeometry(spt, nil, 1, 1); ok {
			t.Errorf("type %d has a preset geometry", spt)
		}
	}
}

func TestODFGeometry(t *testing.T) {
	t.Parallel()

	g, ok := ODFGeometry("right-arrow", []float64{16200, 5400}, 4000, 2500)
	if !ok || g.Preset != "rightArrow" || g.Adjust["adj2"] != 40000 {
		t.Errorf("right-arrow: %v %v", g, ok)
	}
	if g, ok := ODFGeometry("mso-spt5", nil, 1, 1); !ok || g.Preset != "triangle" {
		t.Errorf("mso-spt5: %v %v", g, ok)
	}
	if g, ok := ODFGeometry("rectangle", nil, 1, 1); !ok || g.Preset != "" {
		t.Errorf("rectangle: %v %v", g, ok)
	}
	// A type whose adjust values kells cannot convert, lines, and types
	// it does not know.
	for _, typ := range []string{"mso-spt53", "mso-spt34", "ooxml-line", "cloud", "ooxml-nothing", "", "mso-sptx", "non-primitive"} {
		if _, ok := ODFGeometry(typ, nil, 1, 1); ok {
			t.Errorf("%q has a preset geometry", typ)
		}
	}

	// The presets kells writes come back.
	star := model.Geometry{Preset: "star5", Adjust: map[string]int64{"adj": 30000}}
	typ, mods := ODFType(star)
	if typ != "ooxml-star5" || len(mods) != 3 || mods[0] != 30000 || mods[1] != 105146 {
		t.Fatalf("ODFType: %s %v", typ, mods)
	}
	m := make([]float64, len(mods))
	for i, v := range mods {
		m[i] = float64(v)
	}
	if g, ok := ODFGeometry(typ, m, 1, 1); !ok || g.Preset != star.Preset || !maps.Equal(g.Adjust, star.Adjust) {
		t.Errorf("ODFGeometry(%s, %v) = %v", typ, m, g)
	}
}

func TestSites(t *testing.T) {
	t.Parallel()

	// A rectangle, a path and a preset of none: the middles of the sides,
	// from the top counterclockwise.
	want := []Site{{model.PathPoint{X: 50, Y: 0}, 270}, {model.PathPoint{X: 0, Y: 20}, 180}, {model.PathPoint{X: 50, Y: 40}, 90}, {model.PathPoint{X: 100, Y: 20}, 0}}
	for _, g := range []model.Geometry{{}, {Path: &model.Path{}}, {Preset: "nothing"}} {
		if got := Sites(g, 100, 40); !slices.Equal(got, want) {
			t.Errorf("%+v: sites %v", g, got)
		}
	}
	// A right arrow: its tip at the right, its head adjusted.
	got := Sites(model.Geometry{Preset: "rightArrow", Adjust: map[string]int64{"adj2": 25000}}, 100, 40)
	if len(got) != 4 || got[3].At != (model.PathPoint{X: 100, Y: 20}) || got[0].At.X != 90 {
		t.Errorf("right arrow sites %v", got)
	}
	if n := len(Sites(model.Geometry{Preset: "ellipse"}, 10, 10)); n != 8 {
		t.Errorf("%d sites on an ellipse", n)
	}
}
