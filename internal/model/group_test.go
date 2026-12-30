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

// TestSetFrame checks that a group sizes its shapes with it, those of its
// groups too, and that one of no size, or taking none, leaves them theirs.
func TestSetFrame(t *testing.T) {
	t.Parallel()

	const cm = Centimeter
	inner := &Shape{Kind: DrawnShape, Frame: Rect{X: 1 * cm, Y: 2 * cm, Width: 1 * cm, Height: 2 * cm}}
	nested := &Shape{Kind: GroupShape, Frame: Rect{X: 10 * cm, Y: 2 * cm, Width: 2 * cm, Height: 4 * cm}, Shapes: []*Shape{inner}}
	left := &Shape{Kind: PictureShape, Frame: Rect{Width: 4 * cm, Height: 2 * cm}}
	g := &Shape{Kind: GroupShape, Frame: Rect{X: 7, Y: 7, Width: 12 * cm, Height: 6 * cm}, Shapes: []*Shape{left, nested}}
	frames := func(g *Shape) [4]Rect {
		return [4]Rect{g.Frame, g.Shapes[0].Frame, g.Shapes[1].Frame, g.Shapes[1].Shapes[0].Frame}
	}
	before := frames(g)
	moved := Rect{X: 1, Y: 2, Width: 24 * cm, Height: 3 * cm}
	want := [4]Rect{moved, {Width: 8 * cm, Height: 1 * cm}, {X: 20 * cm, Y: 1 * cm, Width: 4 * cm, Height: 2 * cm}, {X: 2 * cm, Y: 1 * cm, Width: 2 * cm, Height: 1 * cm}}

	copies := map[*Shape]*Shape{}
	at := g.At(moved, func(from, to *Shape) { copies[from] = to })
	if frames(g) != before {
		t.Errorf("At changed the group to %v", frames(g))
	}
	if frames(at) != want {
		t.Errorf("the copy has %v, want %v", frames(at), want)
	}
	if len(copies) != 4 || copies[g] != at || copies[left] != at.Shapes[0] || copies[inner] != at.Shapes[1].Shapes[0] {
		t.Errorf("%d shapes copied", len(copies))
	}
	// Moved alone, it holds the same shapes.
	if at := g.At(Rect{Width: 12 * cm, Height: 6 * cm}, func(_, _ *Shape) {}); at.Shapes[0] != left || frames(g) != before {
		t.Errorf("moved alone, %v", frames(at))
	}

	g.SetFrame(moved)
	if frames(g) != want {
		t.Errorf("sized, %v, want %v", frames(g), want)
	}
	// Of no size, then of one again, and of one files round so.
	for _, f := range []Rect{{}, {X: 3}, moved, {Width: 24*cm + 360, Height: 3*cm - 360}} {
		g.SetFrame(f)
		if got := frames(g); got[0] != f || [3]Rect(got[1:]) != [3]Rect(want[1:]) {
			t.Errorf("at %v, %v", f, got)
		}
	}
	left.SetFrame(Rect{Width: 5})
	if left.Frame != (Rect{Width: 5}) {
		t.Errorf("a picture at %v", left.Frame)
	}
}

func TestLinkTo(t *testing.T) {
	t.Parallel()

	link := Action{Kind: LinkAction, Target: "a"}
	for _, tt := range []struct {
		has    Action
		target string
		want   Action
	}{{Action{}, "a", link}, {Action{}, "", Action{}}, {link, "b", link}, {Action{Kind: EndShowAction}, "a", Action{Kind: EndShowAction}}} {
		s := &Shape{Action: tt.has}
		if s.LinkTo(tt.target); s.Action != tt.want {
			t.Errorf("a shape of %+v linked to %q has %+v, want %+v", tt.has, tt.target, s.Action, tt.want)
		}
	}
}
