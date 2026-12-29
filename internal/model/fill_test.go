package model

import (
	"math"
	"testing"
)

// A gradient runs on the page as the shape it fills turns and mirrors it, and back.
func TestTurnedGradient(t *testing.T) {
	t.Parallel()

	const degree = 60000
	for _, tt := range []struct {
		name         string
		rotation     int32
		flipH, flipV bool
		g, want      Gradient
	}{
		{"as it is", 0, false, false, Gradient{Angle: 45 * degree}, Gradient{Angle: 45 * degree}},
		{"turned", 30 * degree, false, false, Gradient{Angle: 45 * degree}, Gradient{Angle: 75 * degree}},
		{"mirrored across", 30 * degree, true, false, Gradient{Angle: 45 * degree}, Gradient{Angle: 165 * degree}},
		{"mirrored down", 30 * degree, false, true, Gradient{Angle: 45 * degree}, Gradient{Angle: 345 * degree}},
		{"mirrored twice", 0, true, true, Gradient{Angle: 45 * degree}, Gradient{Angle: 225 * degree}},
		{"circles mirrored", 0, true, false, Gradient{Kind: RadialGradient, FocusX: 0.2, FocusY: 0.3}, Gradient{Kind: RadialGradient, FocusX: 0.8, FocusY: 0.3}},
		{"circles turned", 90 * degree, false, false, Gradient{Kind: RadialGradient, FocusX: 0.2, FocusY: 0.3},
			Gradient{Kind: RadialGradient, Angle: 90 * degree, FocusX: 0.7, FocusY: 0.2}},
		{"rectangles turned from a corner", 180 * degree, false, true, Gradient{Kind: RectangularGradient, FocusX: 0, FocusY: 0},
			Gradient{Kind: RectangularGradient, Angle: 180 * degree, FocusX: 1, FocusY: 0}},
	} {
		sh := &Shape{Frame: Rect{Width: 400, Height: 200}, Rotation: tt.rotation, FlipH: tt.flipH, FlipV: tt.flipV}
		same := func(a, b *Gradient) bool {
			return a.Kind == b.Kind && a.Angle == b.Angle && math.Abs(a.FocusX-b.FocusX) < 1e-6 && math.Abs(a.FocusY-b.FocusY) < 1e-6
		}
		got := tt.g.Turned(sh)
		if !same(got, &tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
		if back := got.Unturned(sh); !same(back, &tt.g) {
			t.Errorf("%s: back as %+v, want %+v", tt.name, back, tt.g)
		}
	}
	var none *Gradient
	flat := &Shape{FlipH: true}
	if none.Turned(flat) != nil || none.Unturned(flat) != nil {
		t.Error("a gradient of none")
	}
	if g := (&Gradient{Kind: RadialGradient, FocusX: 0.2, FocusY: 0.3}).Turned(flat); g.FocusX != 0.5 || g.FocusY != 0.5 {
		t.Errorf("on a shape of no size: %+v", g)
	}
}
