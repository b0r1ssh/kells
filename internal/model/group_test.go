package model

import "testing"

func TestTurn(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ r, more, want int32 }{
		{0, 90 * 60000, 90 * 60000}, {300 * 60000, 90 * 60000, 30 * 60000}, {0, -90 * 60000, 270 * 60000}, {FullTurn - 1, 1, 0},
	} {
		if got := Turn(c.r, c.more); got != c.want {
			t.Errorf("Turn(%d, %d) = %d, want %d", c.r, c.more, got, c.want)
		}
	}
}

// A shape mirrored along one axis once turned is one that turns the other way.
func TestMirroredTurn(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		flipH, flipV bool
		want         int32
	}{{false, false, 30 * 60000}, {true, false, 330 * 60000}, {false, true, 330 * 60000}, {true, true, 30 * 60000}} {
		if got := MirroredTurn(30*60000, c.flipH, c.flipV); got != c.want || MirroredTurn(got, c.flipH, c.flipV) != 30*60000 {
			t.Errorf("mirrored %v, %v: %d, want %d", c.flipH, c.flipV, got, c.want)
		}
	}
}

// TestTurnShapes turns and mirrors the shapes of a group, a group of its
// own among them, about its center.
func TestTurnShapes(t *testing.T) {
	t.Parallel()

	inner := &Shape{Kind: DrawnShape, Frame: Rect{Width: 10, Height: 10}}
	nested := &Shape{Kind: GroupShape, Frame: Rect{X: 100, Width: 20, Height: 20}, Shapes: []*Shape{inner}}
	left := &Shape{Kind: DrawnShape, Frame: Rect{Width: 40, Height: 20}, Rotation: 10 * 60000}
	g := &Shape{Kind: GroupShape, Frame: Rect{Width: 120, Height: 40}, Shapes: []*Shape{left, nested}}
	TurnShapes(g, 0, true, false)
	// Mirrored across: the left shape to the right, its turn the other way.
	if left.Frame != (Rect{X: 80, Width: 40, Height: 20}) || !left.FlipH || left.Rotation != 350*60000 {
		t.Errorf("mirrored %+v", left)
	}
	if nested.Frame.X != 0 || nested.Rotation != 0 || nested.FlipH || inner.Frame.X != 10 || !inner.FlipH {
		t.Errorf("nested %+v, inner %+v", nested, inner)
	}
	TurnShapes(g, 180*60000, false, false)
	if left.Frame != (Rect{Y: 20, Width: 40, Height: 20}) || left.Rotation != 170*60000 {
		t.Errorf("turned %+v", left)
	}
	if inner.Rotation != 180*60000 || nested.Frame.X != 100 || nested.Frame.Y != 20 {
		t.Errorf("nested turned %+v, inner %+v", nested.Frame, inner)
	}
	before, turn := left.Frame, left.Rotation
	TurnShapes(g, FullTurn, false, false)
	if left.Frame != before || left.Rotation != turn {
		t.Errorf("a full turn moved %+v to %+v", before, left.Frame)
	}
}

func TestGroupOf(t *testing.T) {
	t.Parallel()

	a := &Shape{Frame: Rect{X: 10, Y: 20, Width: 5, Height: 5}}
	b := &Shape{Frame: Rect{X: 30, Y: 10, Width: 10, Height: 5}}
	g := GroupOf([]*Shape{a, b})
	if g.Kind != GroupShape || g.Frame != (Rect{X: 10, Y: 10, Width: 30, Height: 15}) || a.Frame.X != 0 || a.Frame.Y != 10 || b.Frame.X != 20 {
		t.Errorf("group %+v of %+v %+v", g.Frame, a.Frame, b.Frame)
	}
	if Bounds(nil) != (Rect{}) {
		t.Error("the bounds of no shape")
	}
}
