package model

import "testing"

// A step of a path has the points that its operation takes, to change them.
func TestPathPoints(t *testing.T) {
	t.Parallel()

	for op, n := range map[PathOp]int{MoveTo: 1, LineTo: 1, CubicTo: 3, ClosePath: 0} {
		c := PathCommand{Op: op}
		if got := len(c.Points()); got != n {
			t.Errorf("operation %d has %d points", op, got)
		}
	}
	c := PathCommand{Op: CubicTo}
	c.Points()[2].X = 4
	if c.Pts[2].X != 4 {
		t.Errorf("the points are %+v", c.Pts)
	}
}
