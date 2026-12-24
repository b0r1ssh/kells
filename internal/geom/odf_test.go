package geom

import (
	"math"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestEnhancedArrow(t *testing.T) {
	g := Enhanced{
		ViewBox:   [4]float64{0, 0, 21600, 21600},
		Path:      "M 0 ?f0 L ?f1 ?f0 ?f1 0 21600 10800 ?f1 21600 ?f1 ?f2 0 ?f2 Z N",
		Modifiers: []float64{16200, 5400},
		TextAreas: "0 ?f0 ?f5 ?f2",
		Equations: map[string]string{
			"f0": "$1 ", "f1": "$0 ", "f2": "21600-$1 ", "f3": "21600-?f1 ",
			"f4": "?f3 *?f0 /10800", "f5": "?f1 +?f4 ",
		},
	}
	p, err := g.Eval()
	if err != nil {
		t.Fatal(err)
	}
	want := []model.PathPoint{{X: 0, Y: 5400}, {X: 16200, Y: 5400}, {X: 16200, Y: 0}, {X: 21600, Y: 10800}, {X: 16200, Y: 21600}, {X: 16200, Y: 16200}, {X: 0, Y: 16200}}
	got := ends(p)
	if len(got) != len(want) {
		t.Fatalf("points %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("point %d: %v, want %v", i, got[i], want[i])
		}
	}
	if p.TextArea != [4]float64{0, 5400, 16200 + 5400*5400/10800, 16200} {
		t.Errorf("text area %v", p.TextArea)
	}
	if c := p.SubPaths[0].Commands; c[len(c)-1].Op != model.ClosePath {
		t.Error("not closed")
	}
}

func TestEnhancedEllipse(t *testing.T) {
	g := Enhanced{ViewBox: [4]float64{0, 0, 21600, 21600}, Path: "U 10800 10800 10800 10800 0 360 Z N"}
	p, _ := g.Eval()
	for _, pt := range ends(p) {
		x, y := (pt.X-10800)/10800, (pt.Y-10800)/10800
		if math.Abs(x*x+y*y-1) > 1e-9 {
			t.Errorf("point %v off the circle", pt)
		}
	}
	if n := len(p.SubPaths[0].Commands); n != 6 { // move, 4 quarters, close
		t.Errorf("%d commands", n)
	}
}

func TestFormula(t *testing.T) {
	e := &odfEval{g: &Enhanced{Modifiers: []float64{3}, Equations: map[string]string{
		"a": "2*(1+$0)-sqrt(16)/abs(-2)",
		"b": "if(?a-5, max(1, 7), min(1,7))+sin(0)+atan2(0,1)",
		"c": "?c+1", // a cycle reads as 0
		"d": "-?a*-1 + 1.5e1",
	}}, cache: map[string]float64{}, busy: map[string]bool{}}
	for name, want := range map[string]float64{"a": 6, "b": 7, "c": 1, "d": 21} {
		if got := e.equation(name); got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}

func FuzzEnhanced(f *testing.F) {
	f.Add("M 0 ?f0 L ?f1 ?f0 A 0 0 10 10 0 5 5 0 Z N", "$0*2+?f1", "if(1,2,3)")
	f.Fuzz(func(t *testing.T, path, f0, f1 string) {
		g := Enhanced{ViewBox: [4]float64{0, 0, 100, 100}, Path: path, TextAreas: path,
			Equations: map[string]string{"f0": f0, "f1": f1}, Modifiers: []float64{1, 2}}
		_, _ = g.Eval()
	})
}

// TestEnhancedTurns draws arcs whose angles, as equations can give them,
// run many turns or backwards: at most a full turn is drawn.
func TestEnhancedTurns(t *testing.T) {
	for path, quarters := range map[string]int{
		"U 10800 10800 10800 10800 0 3600000000 Z N":  4,
		"U 10800 10800 10800 10800 0 -3600000090 Z N": 3, // ends a quarter turn before its start
		"U 10800 10800 10800 10800 1e300 -1e300 Z N":  4,
		"U 10800 10800 10800 10800 90 450 Z N":        4,
	} {
		g := Enhanced{ViewBox: [4]float64{0, 0, 21600, 21600}, Path: path}
		p, err := g.Eval()
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if n := len(p.SubPaths[0].Commands); n != quarters+2 {
			t.Errorf("%s: %d commands, want %d", path, n, quarters+2)
		}
	}
}
