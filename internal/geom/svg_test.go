package geom

import (
	"math"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestParseSVGPath(t *testing.T) {
	pt := func(x, y float64) model.PathPoint { return model.PathPoint{X: x, Y: y} }
	abs, err := ParseSVGPath("M10 20 L30 40 H50 V60 Z")
	if err != nil {
		t.Fatal(err)
	}
	rel, err := ParseSVGPath("m10,20 l20,20 h20 v20 z")
	if err != nil {
		t.Fatal(err)
	}
	implicit, err := ParseSVGPath("M10 20 30 40 50 40 50 60z")
	if err != nil {
		t.Fatal(err)
	}
	want := []model.PathCommand{
		{Op: model.MoveTo, Pts: [3]model.PathPoint{pt(10, 20)}},
		{Op: model.LineTo, Pts: [3]model.PathPoint{pt(30, 40)}},
		{Op: model.LineTo, Pts: [3]model.PathPoint{pt(50, 40)}},
		{Op: model.LineTo, Pts: [3]model.PathPoint{pt(50, 60)}},
		{Op: model.ClosePath},
	}
	for name, sp := range map[string]model.SubPath{"absolute": abs, "relative": rel, "implicit lines": implicit} {
		if len(sp.Commands) != len(want) {
			t.Errorf("%s: %d commands, want %d", name, len(sp.Commands), len(want))
			continue
		}
		for i, c := range want {
			if sp.Commands[i] != c {
				t.Errorf("%s: command %d = %+v, want %+v", name, i, sp.Commands[i], c)
			}
		}
	}

	// S reflects the last control point; Q and T become cubic curves.
	sp, err := ParseSVGPath("M0 0 C0 10 10 10 10 0 S20 -10 20 0 Q25 10 30 0 T40 0")
	if err != nil {
		t.Fatal(err)
	}
	if len(sp.Commands) != 5 {
		t.Fatalf("%d commands, want 5", len(sp.Commands))
	}
	if c := sp.Commands[2]; c.Op != model.CubicTo || c.Pts[0] != pt(10, -10) || c.Pts[2] != pt(20, 0) {
		t.Errorf("S = %+v", c)
	}
	if c := sp.Commands[3]; c.Op != model.CubicTo || c.Pts[2] != pt(30, 0) || !nearPt(c.Pts[0], pt(20+2*5/3.0, 20/3.0)) {
		t.Errorf("Q = %+v", c)
	}
	// T reflects the control point of Q: (35, -10).
	if c := sp.Commands[4]; c.Op != model.CubicTo || c.Pts[2] != pt(40, 0) || !nearPt(c.Pts[0], pt(30+2*5/3.0, -20/3.0)) {
		t.Errorf("T = %+v", c)
	}

	// An arc of a circle: every point on it, through its top.
	sp, err = ParseSVGPath("M0 50 A50 50 0 0 1 100 50")
	if err != nil {
		t.Fatal(err)
	}
	top := false
	for _, c := range sp.Commands[1:] {
		if c.Op != model.CubicTo {
			t.Fatalf("arc command %+v", c)
		}
		p := c.Pts[2]
		if math.Abs(math.Hypot(p.X-50, p.Y-50)-50) > 1e-6 {
			t.Errorf("arc point %v off the circle", p)
		}
		top = top || p.Y < 1e-6 && math.Abs(p.X-50) < 1e-6
	}
	if last := sp.Commands[len(sp.Commands)-1].Pts[2]; !nearPt(last, pt(100, 50)) || !top {
		t.Errorf("arc ends at %v, through the top: %v", last, top)
	}
	// Flags may touch the next number.
	if sp, err := ParseSVGPath("M0 0a5 5 0 015 5"); err != nil || !nearPt(sp.Commands[len(sp.Commands)-1].Pts[2], pt(5, 5)) {
		t.Errorf("packed flags: %v %+v", err, sp)
	}

	for _, bad := range []string{"10 10", "M10", "M1 1 X", "M1 1 A1 1 0 2 0 3 3", "M1e999 1"} {
		if _, err := ParseSVGPath(bad); err == nil {
			t.Errorf("%q read", bad)
		}
	}
}

func nearPt(a, b model.PathPoint) bool { return math.Abs(a.X-b.X) < 1e-9 && math.Abs(a.Y-b.Y) < 1e-9 }

func TestParsePoints(t *testing.T) {
	pts, err := ParsePoints(" 0,0 10,5\n20 0 ")
	if err != nil || len(pts) != 3 || pts[1] != (model.PathPoint{X: 10, Y: 5}) {
		t.Errorf("points = %v %v", pts, err)
	}
	if _, err := ParsePoints("1 2 3"); err == nil {
		t.Error("odd count read")
	}
	open, closed := Polygon(pts, false), Polygon(pts, true)
	if len(open.Commands) != 3 || len(closed.Commands) != 4 || closed.Commands[3].Op != model.ClosePath {
		t.Errorf("polygon commands %d and %d", len(open.Commands), len(closed.Commands))
	}
}

// FuzzSVGPath reads paths and point lists as broken as can be: reading
// them may fail, never panic.
func FuzzSVGPath(f *testing.F) {
	f.Add("M10 20 L30 40 H50 V60 Z", "m0 0 c 1 2 3 4 5 6 s 1 1 2 2 q 1 1 2 2 t 3 3 a 5 5 30 1 0 10 10 z")
	f.Add("M0 0 A 1e308 1e-308 720 1 1 -1e308 1e308", "0,0 1e9,1 -3 .5e2")
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a)+len(b) > 4096 {
			return
		}
		_, _ = ParseSVGPath(a)
		_, _ = ParseSVGPath(b)
		if pts, err := ParsePoints(b); err == nil {
			Polygon(pts, true)
		}
	})
}
